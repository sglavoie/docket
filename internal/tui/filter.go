package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// term is one word of a filter. Every term must hold for a row to match; a
// leading minus turns a term into its opposite. A word may offer several
// readings with a bar between them, and holds when any one does.
type term struct {
	neg    bool
	above  bool // tested on the row's ancestors
	below  bool // tested on the rows under it
	parent bool // tested on the row's parent only
	child  bool // tested on the rows directly under it
	any    []cond
}

// query is a filter as read: its terms in the order written, and how they
// combine. With no group every term must hold, which is the plain filter.
type query struct {
	terms []term
	expr  *group
}

// group is a part of a filter set off by brackets or split by a bar standing
// alone: alternatives, each a run of parts that must all hold. A group with
// no alternatives is one term.
type group struct {
	neg  bool
	leaf int
	alts [][]group
}

// holds reads a group, asking leaf for each term it names.
func (g *group) holds(leaf func(int) bool) bool {
	if g.alts == nil {
		return leaf(g.leaf)
	}
	for _, run := range g.alts {
		all := true
		for i := range run {
			if !run[i].holds(leaf) {
				all = false
				break
			}
		}
		if all {
			return !g.neg
		}
	}
	return g.neg
}

// cond is one reading of a term.
type cond struct {
	kind  byte // t text, ! flag, # tag, c context, l g tag value range, $ state, S any state, n next action, f first sibling, R ready, A unlocked, T in Today, M missed, U unchecked, D dodged, K keystone, L in a loop, F fits a length of time, O borrowed deadline, N near delivery, B blocked, P project, @ deadline, < > deadline range, s start, * repeat, ~ changed, e edited, & link
	value string
	arg   string          // the value a tag range compares with
	rows  map[string]bool // the rows a link term asks for, read by terms
	loose bool            // text that starts like a sigil the filter cannot read
	line  bool            // text looked for on the row's line only, its body left out
}

// sigilStarts are the characters a filter word's sigil begins with.
const sigilStarts = "!#$@*~&"

// query reads a filter for this outline: parseFilter, and then for each link
// term the rows it names, since only the tree knows them. here is the row
// &. stands for.
func (m *Model) query(q string, here string, today time.Time) query {
	out := parseFilter(q, today)
	for _, t := range out.terms {
		for i, c := range t.any {
			if c.kind != '&' || c.value == "" {
				continue
			}
			rows := map[string]bool{}
			if c.value == "." {
				rows[here] = true
			} else {
				var walk func(id string)
				walk = func(id string) {
					for _, kid := range m.tree.Children(id) {
						if strings.Contains(strings.ToLower(m.tree.Row(kid).Text()), c.value) {
							rows[kid] = true
						}
						walk(kid)
					}
				}
				walk("")
			}
			t.any[i].rows = rows
		}
	}
	return out
}

// parseQuery reads the terms of a filter, in the order written.
func parseQuery(q string, today time.Time) []term { return parseFilter(q, today).terms }

// filterParts splits on blanks, or on alternative bars, outside phrases.
// Quotes open only at a term's start (after its optional prefixes), so an
// inch mark in 5" stays literal. An unfinished phrase runs to the end.
func filterParts(s string, bars bool) []string {
	var parts []string
	start, side := 0, 0
	quoted := false
	for i, r := range s {
		if r == '"' {
			if quoted {
				quoted = false
			} else {
				prefix := strings.TrimSuffix(strings.TrimPrefix(s[side:i], "-"), "=")
				if prefix == "" || prefix == "^" || prefix == "_" || prefix == "<" || prefix == ">" {
					quoted = true
				}
			}
		}
		if quoted {
			continue
		}
		if (bars && r == '|') || (!bars && unicode.IsSpace(r)) {
			if bars || i > start {
				parts = append(parts, s[start:i])
			}
			start = i + len(string(r))
			side = start
		} else if r == '|' {
			side = i + 1
		}
	}
	if bars || start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

// parseFilter reads a filter in the grammar rows are written in. Terms side
// by side must all hold. A bar standing alone splits what is around it into
// alternatives, and brackets standing alone set a part off as one term, with
// -( for its opposite. A part left empty or open while typing is passed over.
func parseFilter(q string, today time.Time) query {
	var out query
	words := filterParts(q, false)
	i := 0
	var read func(depth int) [][]group
	read = func(depth int) [][]group {
		runs := [][]group{nil}
		for i < len(words) {
			w := words[i]
			i++
			switch w {
			case ")":
				if depth > 0 {
					return runs
				}
			case "|":
				runs = append(runs, nil)
			case "(", "-(":
				inner := slices.DeleteFunc(read(depth+1), func(run []group) bool { return len(run) == 0 })
				if len(inner) > 0 {
					runs[len(runs)-1] = append(runs[len(runs)-1], group{neg: w == "-(", alts: inner})
				}
			default:
				// fit and the length after it are one term.
				if i < len(words) && fitWord(w) && fitSpan(words[i]) {
					w += " " + words[i]
					i++
				}
				if t, ok := parseTerm(w, today); ok {
					out.terms = append(out.terms, t)
					runs[len(runs)-1] = append(runs[len(runs)-1], group{leaf: len(out.terms) - 1})
				}
			}
		}
		return runs
	}
	runs := slices.DeleteFunc(read(0), func(run []group) bool { return len(run) == 0 })
	plain := len(runs) == 1 && !slices.ContainsFunc(runs[0], func(g group) bool { return g.alts != nil })
	if len(runs) > 0 && !plain {
		out.expr = &group{alts: runs}
	}
	return out
}

// parseTerm reads one word of a filter. A word that is not a readable sigil
// matches the row's text; a mark still being typed is no term yet.
func parseTerm(w string, today time.Time) (term, bool) {
	var t term
	if len(w) > 1 && w[0] == '-' {
		t.neg, w = true, w[1:]
	}
	switch w {
	case "^", "_", "<", ">":
		return t, false // still being typed
	}
	for _, twice := range []string{"^^", "__", "<<", ">>"} {
		if strings.HasPrefix(w, twice) {
			t.any = []cond{parseCond(w, today)}
			return t, true
		}
	}
	switch w[0] {
	case '^':
		t.above, w = true, w[1:]
	case '_':
		t.below, w = true, w[1:]
	case '<':
		t.parent, w = true, w[1:]
	case '>':
		t.child, w = true, w[1:]
	}
	// = holds a word to the row's own line; == starts literal text.
	line := false
	switch {
	case w == "=":
		return t, false // still being typed
	case strings.HasPrefix(w, "=="):
		t.any = []cond{parseCond(w, today)}
		return t, true
	case strings.HasPrefix(w, "="):
		line, w = true, w[1:]
	}

	// A side without its own sigil inherits the first side's:
	// $open|doing reads as $open or $doing, but #home|! keeps both sigils.
	sig := w[:len(w)-len(strings.TrimLeft(w, sigilStarts))]
	if parts := filterParts(w, true); len(parts) > 1 && !slices.Contains(parts, "") {
		for _, part := range parts {
			if !strings.ContainsRune(sigilStarts, rune(part[0])) {
				part = sig + part
			}
			c := parseCond(part, today)
			if strings.ContainsRune(sigilStarts, rune(part[0])) && c.kind == 't' {
				t.any = nil // one alternative cannot be read: the word is text
				break
			}
			t.any = append(t.any, c)
		}
	}
	if t.any == nil {
		t.any = []cond{parseCond(w, today)}
	}
	// A bare quote or an empty phrase is still waiting for text, including
	// in alternatives. It must not match everything (or exclude everything).
	t.any = slices.DeleteFunc(t.any, func(c cond) bool { return c.kind == 't' && c.value == "" })
	for i := range t.any {
		t.any[i].line = line && t.any[i].kind == 't'
	}
	return t, len(t.any) > 0
}

// parseCond reads one word, without its minus, as a sigil or else as text.
func parseCond(w string, today time.Time) cond {
	var c cond
	if span, ok := strings.CutPrefix(strings.ToLower(w), "fit "); ok && fitSpan(span) {
		c.kind, c.value = 'F', span
		return c
	}
	switch w[0] {
	case '"':
		c.kind, c.value = 't', strings.ToLower(strings.TrimSuffix(w[1:], "\""))
	case '!':
		if w == "!" {
			c.kind = '!'
		}
	case '#':
		if rest, ctx := strings.CutPrefix(w, "##"); ctx {
			if name, ok := sigil.ParseContext(rest); ok || rest == "" {
				c.kind, c.value = 'c', name
			}
			break
		}
		if tag, ok := sigil.ParseTag(w[1:]); ok || w == "#" {
			c.kind, c.value = '#', tag
		} else if i := strings.IndexAny(w, "<>"); i > 1 && i < len(w)-1 {
			// A range over a tag's value: at most, or at least.
			if name, ok := sigil.ParseTag(w[1:i]); ok && !strings.Contains(name, "=") {
				c.kind, c.value, c.arg = 'l', name, w[i+1:]
				if w[i] == '>' {
					c.kind = 'g'
				}
			}
		}
	case '$':
		// These computed filter words are read before the states.
		if w == "$" {
			c.kind = 'S'
		} else if strings.ToLower(w) == "$next" {
			c.kind = 'n'
		} else if strings.ToLower(w) == "$first" {
			c.kind = 'f'
		} else if strings.ToLower(w) == "$ready" {
			c.kind = 'R'
		} else if strings.ToLower(w) == "$today" {
			c.kind = 'T'
		} else if strings.ToLower(w) == "$project" {
			c.kind = 'P'
		} else if strings.ToLower(w) == "$missed" {
			c.kind = 'M'
		} else if strings.ToLower(w) == "$pinned" {
			c.kind = '^'
		} else if strings.ToLower(w) == "$blocked" {
			c.kind = 'B'
		} else if strings.ToLower(w) == "$unlocked" {
			c.kind = 'A'
		} else if strings.ToLower(w) == "$unchecked" {
			c.kind = 'U'
		} else if strings.ToLower(w) == "$dodged" {
			c.kind = 'D'
		} else if strings.ToLower(w) == "$keystone" {
			c.kind = 'K'
		} else if strings.ToLower(w) == "$loop" {
			c.kind = 'L'
		} else if strings.ToLower(w) == "$borrowed" {
			c.kind = 'O'
		} else if strings.ToLower(w) == "$near" {
			c.kind = 'N'
		} else if state, ok := sigil.ParseState(w[1:]); ok {
			c.kind, c.value = '$', state
		}
	case '*':
		if every, ok := sigil.ParseRepeat(w[1:]); ok || w == "*" {
			c.kind, c.value = '*', every
		}
	case '~':
		// ~~ reads when the row was last edited, ~ when its state changed.
		// Alone, either holds for any row and only orders the list.
		if rest, edit := strings.CutPrefix(w, "~~"); edit {
			if day, ok := sinceDay(strings.ToLower(rest), today); ok || rest == "" {
				c.kind, c.value = 'e', day
			}
		} else if day, ok := sinceDay(strings.ToLower(w[1:]), today); ok || w == "~" {
			c.kind, c.value = '~', day
		}
	case '&':
		// A link: any, to the cursor's row (&.), or to a row holding the text.
		c.kind, c.value = '&', strings.ToLower(w[1:])
	case '@':
		if rest, start := strings.CutPrefix(strings.ToLower(w), "@@"); start {
			if day, ok := sigil.ParseDate(rest, today); ok || rest == "" {
				c.kind, c.value = 's', day
			} else if rest == "later" {
				c.kind, c.value = 's', rest
			}
			break
		}
		switch name := strings.ToLower(w[1:]); {
		case name == "" || name == "overdue" || name == "week":
			c.kind, c.value = '@', name
		case name[0] == '<' || name[0] == '>':
			// A range: due on or before, or on or after, the day.
			if day, ok := sigil.ParseDate(name[1:], today); ok {
				c.kind, c.value = name[0], day
			}
		default:
			if day, ok := sigil.ParseDate(name, today); ok {
				c.kind, c.value = '@', day
			}
		}
	}
	if c.kind == 0 {
		c.kind, c.value = 't', strings.ToLower(w)
		c.loose = len(w) > 1 && strings.ContainsRune(sigilStarts, rune(w[0]))
	}
	return c
}

// fitWord reports whether a filter word is fit, with any prefix a term takes.
func fitWord(w string) bool {
	w = strings.TrimPrefix(w, "-")
	if len(w) > 1 && strings.ContainsRune("^_<>", rune(w[0])) {
		w = w[1:]
	}
	return strings.EqualFold(w, "fit")
}

// fitSpan reports whether a word is a length of time as #est reads one,
// written with its unit, so fit 3 stays a search for the text.
func fitSpan(w string) bool {
	w = strings.ToLower(w)
	if w == "" || !strings.ContainsRune("mhd", rune(w[len(w)-1])) {
		return false
	}
	_, ok := estimateMinutes(w)
	return ok
}

// sinceDay reads how far back a ~ term looks, as the first day it takes in:
// today, or a count of days, weeks, months or years before today.
func sinceDay(s string, today time.Time) (string, bool) {
	if s == "today" {
		return today.Format("2006-01-02"), true
	}
	if len(s) < 2 {
		return "", false
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 0 || n > 9999 {
		return "", false
	}
	var from time.Time
	switch s[len(s)-1] {
	case 'd':
		from = today.AddDate(0, 0, -n)
	case 'w':
		from = today.AddDate(0, 0, -7*n)
	case 'm':
		from = today.AddDate(0, -n, 0)
	case 'y':
		from = today.AddDate(-n, 0, 0)
	default:
		return "", false
	}
	return from.Format("2006-01-02"), true
}

// matches reads one row against a query. above and under are the answers
// to its ancestor and descendant terms, worked out by the caller's walk.
func (m *Model) matches(r *outline.Row, q query, today time.Time, above []int, under map[string]uint64) bool {
	l := sigil.FromFields(r.Fields)
	leaf := func(i int) bool {
		t := q.terms[i]
		var ok bool
		switch {
		case t.above:
			ok = above[i] != 0
		case t.below:
			ok = under[r.ID]&(1<<min(i, 63)) != 0
		case t.parent:
			if p := m.tree.Row(r.Parent); p != nil {
				ok = m.holdsAny(p, sigil.FromFields(p.Fields), t, today)
			}
		case t.child:
			for _, kid := range m.tree.Children(r.ID) {
				if k := m.tree.Row(kid); m.holdsAny(k, sigil.FromFields(k.Fields), t, today) {
					ok = true
					break
				}
			}
		default:
			ok = m.holdsAny(r, l, t, today)
		}
		return ok != t.neg
	}
	if q.expr != nil {
		return q.expr.holds(leaf)
	}
	for i := range q.terms {
		if !leaf(i) {
			return false
		}
	}
	return true
}

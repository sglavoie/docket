package tui

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sglavoie/docket/internal/sigil"
)

// Déjà vu: a task typed or captured that is already written elsewhere, still
// to do, is said once when it is kept, so one piece of work is not carried
// in two places. Nothing is asked and nothing is changed (rule 1): the row
// stands, and f finds the other.

// commonWords say nothing of what a task is, so two titles are compared
// without them.
var commonWords = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "of": true, "for": true,
	"and": true, "or": true, "on": true, "in": true, "at": true, "by": true,
	"with": true, "from": true, "my": true,
}

// wordsOf is a title as the comparison reads it: its words lowercased, sorted
// and held once, without punctuation or common words, and with a plural's
// trailing s dropped, so "Renew the passports" reads as "passport renew".
func wordsOf(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if commonWords[w] {
			continue
		}
		if utf8.RuneCountInString(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out = append(out, w)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// titleWords is a row's title and the words wordsOf reads in it, kept
// between keeps so only a title changed since is read again.
type titleWords struct {
	title string
	words []string
}

// wordsOfRow is wordsOf for a picker entry's row, read from the cache while
// its title is unchanged.
func (m *Model) wordsOfRow(e entry) []string {
	if c, ok := m.titleWords[e.id]; ok && c.title == e.label {
		return c.words
	}
	if m.titleWords == nil {
		m.titleWords = map[string]titleWords{}
	}
	words := wordsOf(e.label)
	m.titleWords[e.id] = titleWords{e.label, words}
	return words
}

// alike scores two titles' words: 2 when they are the same, 1 when the
// shorter has two words or more and the longer adds one, else 0.
func alike(a, b []string) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	switch {
	case len(a) == 0 || len(b)-len(a) > 1:
		return 0
	case len(a) == len(b):
		if slices.Equal(a, b) {
			return 2
		}
		return 0
	case len(a) < 2:
		return 0
	}
	for _, w := range a {
		if _, found := slices.BinarySearch(b, w); !found {
			return 0
		}
	}
	return 1
}

// twinsOf lists the other rows still to do, parked ones included, whose
// titles read as the row's, the same words first, each in outline order.
// The row must be a task still to do; a row above it is not its twin, since
// a step may repeat what it serves. It walks the outline, so it is asked
// only when a row is kept, never while typing (rule 5).
func (m *Model) twinsOf(id string) []entry {
	r := m.tree.Row(id)
	if r == nil || !todo(sigil.FromFields(r.Fields)) {
		return nil
	}
	mine := wordsOf(r.Text())
	if len(mine) == 0 {
		return nil
	}
	var same, near []entry
	for _, e := range m.rowNames {
		if e.id == id || m.tree.Contains(e.id, id) {
			continue
		}
		score := alike(mine, m.wordsOfRow(e))
		if score == 0 {
			continue
		}
		if l := sigil.FromFields(m.tree.Row(e.id).Fields); !todo(l) && l.State != sigil.Parked {
			continue
		}
		if score == 2 {
			same = append(same, e)
		} else {
			near = append(near, e)
		}
	}
	return append(same, near...)
}

// twinSaid names a row's first twin and where it lives, and counts the rest,
// as `already in Admin: Renew passport, and 2 more`; "" when it has none.
func (m *Model) twinSaid(id string) (string, int) {
	found := m.twinsOf(id)
	if len(found) == 0 {
		return "", 0
	}
	said := "already in " + found[0].hint + ": " + m.named(found[0].id)
	if len(found) > 1 {
		said += ", and " + strconv.Itoa(len(found)-1) + " more"
	}
	return said, len(found)
}

// sayTwin follows whatever the key said with the twin of the row it typed or
// captured, if it has one, and the pace its words have been done at, if
// they keep one (see Rhythm).
func (m *Model) sayTwin() {
	id := m.typedRow
	m.typedRow = ""
	if id == "" || failing(m.msg) || !m.live(id) {
		return
	}
	said, n := m.twinSaid(id)
	switch n {
	case 0:
	case 1:
		said += keysIn(" · `f` finds it")
	default:
		said += keysIn(" · `f` finds them")
	}
	if pace := m.rhythmSaid(id); pace != "" && said != "" {
		said += " · " + pace
	} else if pace != "" {
		said = pace
	}
	if said == "" {
		return
	}
	if m.msg != "" {
		said = m.msg + " · " + said
	}
	m.msg = said
}

package tui

import (
	"fmt"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// fieldWords names each stored field as the status line speaks of it.
// A field not named here is bookkeeping and is not mentioned.
var fieldWords = map[string]string{
	sigil.FieldText:              "text",
	fieldBody:                    "body",
	sigil.FieldState:             "state",
	sigil.FieldFlag:              "flag",
	sigil.FieldPin:               "pin",
	sigil.FieldDue:               "deadline",
	sigil.FieldStart:             "start day",
	sigil.FieldTags:              "tags",
	sigil.FieldContext:           "context",
	sigil.FieldRepeat:            "repeat",
	sigil.FieldToday:             "Today pick",
	fieldTodayPos:                "Today order",
	fieldWeek:                    "week focus",
	fieldMonth:                   "month focus",
	fieldLink:                    "link",
	fieldQuery:                   "saved filter",
	fieldResume:                  "left-off note",
	fieldCheck:                   "check",
	outline.FieldUnlockAckPrefix: "acknowledgement",
}

// fieldOrder is the order fields are named in, most telling first.
var fieldOrder = []string{
	sigil.FieldText, fieldBody, sigil.FieldState, sigil.FieldFlag, sigil.FieldPin, sigil.FieldDue,
	sigil.FieldStart, sigil.FieldTags, sigil.FieldContext, sigil.FieldRepeat, sigil.FieldToday,
	fieldTodayPos, fieldWeek, fieldMonth, fieldLink, fieldResume, fieldCheck, outline.FieldUnlockAckPrefix, fieldQuery,
}

func rowCount(n int) string {
	if n == 1 {
		return "1 row"
	}
	return fmt.Sprintf("%d rows", n)
}

// matchCount says how many rows a filter holds, as a sentence would.
func matchCount(n int) string {
	switch n {
	case 0:
		return "no match"
	case 1:
		return "1 match"
	}
	return fmt.Sprintf("%d matches", n)
}

// failing reports a message saying that something was not written: a save,
// a backup or a sync pass. The status line draws it in the alert colour.
func failing(msg string) bool {
	for _, start := range []string{"not saved", "no backup", "sync failed", "sync stuck"} {
		if strings.HasPrefix(msg, start) {
			return true
		}
	}
	return false
}

// describeReplay names a single changed row, or counts the rows that came
// back, went, moved, or changed fields. A restored or removed row takes
// the rows under it along and is counted only once.
func (m *Model) describeReplay(verb string, group []outline.Op, priorState string) string {
	restored, removed := map[string]bool{}, map[string]bool{}
	moved := map[string]bool{}
	changed := map[string]map[string]bool{}
	one := group[0].Row
	for _, op := range group {
		if op.Row != one {
			one = ""
		}
		switch {
		case op.Kind == outline.Insert:
			restored[op.Row] = true
		case op.Kind == outline.Move:
			moved[op.Row] = true
		case op.Field == outline.FieldDeleted && op.Value == "":
			restored[op.Row] = true
		case op.Field == outline.FieldDeleted:
			removed[op.Row] = true
		default:
			field := op.Field
			if strings.HasPrefix(field, outline.FieldUnlockAckPrefix) {
				field = outline.FieldUnlockAckPrefix
			}
			if changed[field] == nil {
				changed[field] = map[string]bool{}
			}
			changed[field][op.Row] = true
		}
	}
	for _, set := range []map[string]bool{restored, removed} {
		for _, id := range slices.Collect(maps.Keys(set)) {
			for _, kid := range m.under(id) {
				set[kid] = true
			}
		}
	}
	gone := func(id string) bool { return restored[id] || removed[id] }
	var parts []string
	if n := len(restored); n > 0 {
		parts = append(parts, rowCount(n)+" back")
	}
	if n := len(removed); n > 0 {
		parts = append(parts, rowCount(n)+" gone")
	}
	n := 0
	for id := range moved {
		if !gone(id) {
			n++
		}
	}
	if n > 0 {
		parts = append(parts, rowCount(n)+" moved")
	}
	// Fields changed on the same rows are named together: "text and tags
	// changed on 2 rows" reads better than two counts of the same rows.
	var names []string
	rows := map[string]bool{}
	for _, f := range fieldOrder {
		got := false
		for id := range changed[f] {
			if !gone(id) {
				rows[id], got = true, true
			}
		}
		if got {
			names = append(names, fieldWords[f])
		}
	}
	fields := strings.Join(names, "")
	if len(names) > 1 {
		fields = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	if title := m.named(one); one != "" && title != "" && len(restored)+len(removed) <= 1 {
		prefix := strings.ToUpper(verb[:1]) + verb[1:] + " · " + title
		switch {
		case restored[one]:
			return prefix + " restored"
		case removed[one]:
			return prefix + " removed"
		case n > 0 && fields == "":
			return prefix + " moved"
		case n > 0:
			return prefix + " · moved, " + fields + " changed"
		case fields == "state":
			return prefix + replayState(priorState, m.tree.Row(one).Fields[sigil.FieldState])
		case fields != "":
			return prefix + " · " + fields + " changed"
		}
	}
	if fields != "" {
		parts = append(parts, fields+" changed on "+rowCount(len(rows)))
	}
	if len(parts) == 0 {
		return verb + ": a change to the view"
	}
	return verb + ": " + strings.Join(parts, ", ")
}

func replayState(before, after string) string {
	switch {
	case after == sigil.Done:
		return " finished"
	case after == sigil.Canceled:
		return " canceled"
	case after == sigil.Parked:
		return " parked"
	case after == "":
		return " is a note"
	case before == sigil.Done || before == sigil.Canceled:
		return " reopened"
	default:
		return " is " + after
	}
}

// marks are the conditions a match is drawn with: the words and phrases a
// query looks for in a row's own text, and the tags and context it asks the
// row for.
// A term that excludes, or that reads other rows than the match, marks
// nothing, nor does one inside a part that must not hold.
func (q query) marks() []cond {
	use := make([]bool, len(q.terms))
	if q.expr == nil {
		for i := range use {
			use[i] = true
		}
	} else {
		var walk func(g *group, neg bool)
		walk = func(g *group, neg bool) {
			neg = neg != g.neg
			if g.alts == nil {
				use[g.leaf] = !neg
				return
			}
			for _, run := range g.alts {
				for i := range run {
					walk(&run[i], neg)
				}
			}
		}
		walk(q.expr, false)
	}
	var out []cond
	for i, t := range q.terms {
		if !use[i] || t.neg || t.above || t.below || t.parent || t.child {
			continue
		}
		for _, c := range t.any {
			if (c.kind == 't' || c.kind == '#' || c.kind == 'c') && c.value != "" {
				out = append(out, c)
			}
		}
	}
	return out
}

// markWords says which of a row's text words a match is drawn on: every
// word a looked-for word or phrase overlaps, ignoring case.
func markWords(text string, marks []cond) map[int]bool {
	lower := strings.ToLower(text)
	type span struct{ from, to int }
	var spans []span
	for _, c := range marks {
		if c.kind != 't' {
			continue
		}
		for at := 0; at < len(lower); {
			i := strings.Index(lower[at:], c.value)
			if i < 0 {
				break
			}
			spans = append(spans, span{at + i, at + i + len(c.value)})
			at += i + max(len(c.value), 1)
		}
	}
	if len(spans) == 0 {
		return nil
	}
	out := map[int]bool{}
	n, start := 0, -1
	end := func(i int) {
		for _, s := range spans {
			if s.from < i && s.to > start {
				out[n] = true
			}
		}
		n++
		start = -1
	}
	for i, r := range lower {
		blank := unicode.IsSpace(r)
		switch {
		case blank && start >= 0:
			end(i)
		case !blank && start < 0:
			start = i
		}
	}
	if start >= 0 {
		end(len(lower))
	}
	return out
}

// markBody reports a looked-for word or phrase in a body.
func markBody(body string, marks []cond) bool {
	lower := strings.ToLower(body)
	for _, c := range marks {
		if c.kind == 't' && !c.line && strings.Contains(lower, c.value) {
			return true
		}
	}
	return false
}

// markTag reports a tag the query asks the row for.
func markTag(tag string, marks []cond) bool {
	for _, c := range marks {
		if c.kind == '#' && (tag == c.value || sigil.TagName(tag) == c.value) {
			return true
		}
	}
	return false
}

// markContext reports a context the query asks the row for.
func markContext(ctx string, marks []cond) bool {
	for _, c := range marks {
		if c.kind == 'c' && c.value == ctx {
			return true
		}
	}
	return false
}

// nextKeys says what may follow the outline keys waiting on the status
// line, so a prefix or an operator teaches its own grammar.
func (m *Model) nextKeys() string {
	if m.help || m.ask != nil || m.edit != nil || m.sideFocus {
		return ""
	}
	op := m.operator
	switch {
	case op == "c" && len(m.picked) > 0:
		return "cc retypes one row, not a selection"
	case op == "c":
		return "cc retypes the text, keeping its fields"
	case op != "" && len(m.picked) > 0:
		// Doubled, the key takes the selection; anything else is refused, so
		// the line does not offer it.
		rows := "the selected row"
		if n := len(m.picked); n > 1 {
			rows = fmt.Sprintf("the %d selected rows", n)
		}
		return op + op + " " + rows + " · no motion or object while rows are selected"
	case op != "" && m.prefix == "g":
		return op + "gg takes through the first row"
	case op != "" && m.prefix == "z":
		return op + "zj " + op + "zk take through the next, previous row with rows under it"
	case op != "" && m.prefix == "i":
		return op + "ic the rows under it · " + op + "is the row and its siblings"
	case op != "":
		return op + op + " the row · " + op + "j } ) H ] n G… through a motion · " + op + "ic " + op + "is objects"
	case m.prefix == "g":
		return "gg top · gf project · gl gx gL gy follow link, open address, go back, copy link · gs gS start here, next · gn gN into the match · gp gP put the copy · gw gm focus this week, this month · g; g, last changes · gv the last selection · gi type where typing ended"
	case m.prefix == "z":
		return "zc zo shut, open the branch · zm zr shut, open a level · zM zR shut, open all · zj zk next, previous parent · zt zz zb draw at top, middle, bottom"
	}
	return ""
}

// commandUses are the commands as they are written, each with what it does,
// in the order the command line names them.
var commandUses = []struct{ use, does string }{
	{"q", "quit"},
	{"help", "the keys, in eight sections"},
	{"tutor", "a fresh Welcome tutorial"},
	{"closed", "hide or show done and canceled rows"},
	{"numbers", "show or hide each row's count from the cursor, and the cursor's place"},
	{"all", "select every row shown"},
	{"s/old/new", "change text in the row or the selection"},
	{"sort [keys]", "order siblings once: @ deadline, ! flag, $ state, ~ changed, ~~ edited, #tag value, else text"},
	{"archive", "move closed rows under Archive:"},
	{"ack", "acknowledge unlocked work on the row or selection"},
	{"review", "active projects, longest untouched first"},
	{"context [name]", "where you are until the day turns: only its rows shown; alone, clear it"},
	{"e", "read the list or filter again where the cursor stands"},
	{"save name", "keep this filter as /name"},
	{"forget name", "drop a saved filter"},
	{"export [file]", "write the outline as text"},
	{"import file", "read rows from a file"},
	{"sync [folder|off]", "share through a folder, or stop"},
	{"backup [folder|off]", "copy the database to a folder now, or stop the hourly copies"},
}

// commandHint describes the command on the line or the keys that walk the list.
func (m *Model) commandHint(a *prompt, listed bool) string {
	if len(a.menu) > 0 && a.choice > 0 {
		if a.menuArg {
			return "[" + a.menu[a.choice-1] + "] · " + rowCount(m.contextUse[a.menu[a.choice-1]]) + " · Enter sets it"
		}
		return commandDoes(a.menu[a.choice-1])
	}
	line := string(a.ed.buf)
	uses, does := commandMatches(line)
	switch len(uses) {
	case 0:
		if hint, ok := strayCommands[strings.ToLower(strings.TrimSpace(line))]; ok {
			// A hint is read, dim, beside the line being typed.
			return plainKeys(hint)
		}
		return "no such command"
	case 1:
		if listed {
			return does
		}
		return uses[0] + ": " + does
	default:
		return "Tab next · Shift+Tab back"
	}
}

// commandMatches are the commands, as written, that the line could become,
// with what the last of them does.
func commandMatches(line string) (uses []string, does string) {
	line = strings.TrimLeft(line, " ")
	name := commandName(line)
	whole := len(line) > len(name) // the name is finished: only it answers
	for _, c := range commandUses {
		is := commandName(c.use)
		if is == "q" && name != "" && strings.HasPrefix("quit", name) || is == "help" && name == "h" {
			is = name
		}
		if is == name || !whole && strings.HasPrefix(is, name) {
			uses, does = append(uses, c.use), c.does
		}
	}
	return uses, does
}

// commandDoes is what the command written as use does.
func commandDoes(use string) string {
	for _, c := range commandUses {
		if c.use == use {
			return c.does
		}
	}
	return ""
}

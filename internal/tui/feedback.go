package tui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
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
	fieldTodayPos, fieldLink, fieldResume, fieldCheck, outline.FieldUnlockAckPrefix, fieldQuery,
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
		return "gg top · gf project · gl gx gL follow link, open address, go back · gn gN into the match · gp gP put the copy · g; g, last changes · gv the last selection · gi type where typing ended"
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

// commandName is the run of letters a command line starts with, read in
// small letters, so a name typed with Shift or Caps Lock held is still the
// command.
func commandName(s string) string {
	for i, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return strings.ToLower(s[:i])
		}
	}
	return strings.ToLower(s)
}

// sigilHint reports what a sigil reads as when it has no completion list.
func (m *Model) sigilHint(e *editor, surface string) string {
	if day := m.dateOffer(e, surface); day != "" {
		return day
	}
	mark, from, names := m.sigilValues(e, surface)
	switch mark {
	case "#", "##":
		typed := strings.ToLower(string(e.buf[from:]))
		if strings.ContainsAny(typed, "=<>#") {
			return ""
		}
		kind, count := "tag", m.tagCount(typed)
		if mark == "##" {
			kind, count = "context", m.contextUse[typed]
		}
		if count == 0 {
			return "a new " + kind
		}
		if surface != askFilter {
			return fmt.Sprintf("%s%s %d", mark, typed, count)
		}
	case "~":
		if surface == askFilter || len(names) > 0 {
			return ""
		}
		if from < len(e.buf) && e.buf[from] == '#' {
			return "a hex colour, as ~#3fa7c4"
		}
		return colourForm
	}
	return ""
}

// starters are the filters a new outline is given, so the views worth
// keeping are in the f picker from the first day: what could be done
// next, what is due this week, and what was finished this week.
var starters = []savedFilter{
	{Name: "next", Query: "$next", Flat: true},
	{Name: "week", Query: "@week", Flat: true},
	{Name: "done", Query: "$done ~7d", Flat: true},
}

// starterFilters saves the starter filters as part of the undo step that
// made the tutorial, when no filter has been saved yet.
func (m *Model) starterFilters() {
	if slices.ContainsFunc(m.filters, func(f savedFilter) bool { return !f.Builtin }) || len(m.undo) == 0 {
		return
	}
	var ops, inv []outline.Op
	for _, f := range starters {
		id := m.newID()
		flat := ""
		if f.Flat {
			flat = "1"
		}
		group := []outline.Op{
			{Kind: outline.Insert, Row: id, Parent: filtersID, Pos: m.tree.PosLast(filtersID, false)},
			{Kind: outline.Set, Row: id, Field: sigil.FieldText, Value: f.Name},
			{Kind: outline.Set, Row: id, Field: fieldQuery, Value: f.Query},
			{Kind: outline.Set, Row: id, Field: fieldFlat, Value: flat},
		}
		undo, err := m.apply(group)
		if err != nil {
			break
		}
		ops, inv = append(ops, group...), append(undo, inv...)
	}
	if len(ops) == 0 || !m.save(ops, inv) {
		return
	}
	last := len(m.undo) - 1
	m.undo[last] = append(inv, m.undo[last]...)
	m.keepHistory()
	m.rebuild()
}

// strayKeys are keys a Vim hand reaches for that the outline does not
// bind. Each names the outline's way to do what was meant; none acts, so
// none is a second route (rule 3).
var strayKeys = map[string]string{
	"i": keysIn("`I` types at the start, `A` at the end; `w` steps into the text"),
	"s": keysIn("`cc` retypes the row, keeping its fields; `w` steps into the text"),
	"S": keysIn("`cc` retypes the row, keeping its fields"),
	"r": keysIn("`w` steps into the text, where `r` replaces a character"),
	"X": keysIn("`dd` deletes the row; `x` marks it done"),
	"D": keysIn("`dd` deletes the row with what is under it"),
	"Y": keysIn("`yy` copies the row with what is under it"),
	"U": keysIn("`u` undoes and `Ctrl+R` redoes, a step at a time"),
	"q": keysIn("`:q` quits; `.` repeats the last change, so there are no macros"),
	// And the keys other programs taught: help, save and quit, marks, a tick.
	"?":     keysIn("`:help` lists every key; `/` filters"),
	"Z":     saved,
	"'":     noMarks,
	"`":     noMarks,
	"space": keysIn("`x` closes the row, `v` selects it, `t` picks it for Today"),
}

var (
	saved    = keysIn("every change is saved as it is made; `:q` quits")
	foldKeys = keysIn("`zR` opens every fold here, `zM` folds them all")
	noMarks  = keysIn("`Ctrl+O` goes back along jumps and `g;` to the last change, so there are no marks")
)

// strayCommands are the commands the same hand types to save. Nothing is
// ever unsaved, so each says so and none acts.
var strayCommands = map[string]string{"w": saved, "write": saved, "wq": saved, "x": saved, "fold": foldKeys, "unfold": foldKeys}

// sideSays spells out the marks on the sidebar's selected entry, which are
// too short to explain themselves: it is said where the eye already is,
// while the entry is the one being chosen.
func (m *Model) sideSays() string {
	var says []string
	for _, e := range m.side {
		if !e.same(m.sel) {
			continue
		}
		switch {
		case e.kind == kindStale:
			says = append(says, fmt.Sprintf("open and doing rows untouched for %d days", int(staleAfter.Hours()/24)))
		case e.kind == kindUnlocked:
			says = append(says, "ready after a prerequisite finished · :ack clears the cue")
		case e.kind == kindToday && e.done && e.count == 0:
			says = append(says, "✓ every pick is closed")
		case e.kind == kindProject:
			switch e.due {
			case 2:
				says = append(says, "@ a deadline is overdue")
			case 1:
				says = append(says, "@ a deadline within a week")
			}
			if e.idle {
				says = append(says, "∅ nothing left to do")
			} else if e.age > 0 {
				says = append(says, strconv.Itoa(e.age)+"d since anything changed")
			}
		}
	}
	return strings.Join(says, " · ")
}

// changeCap is how many changed rows g; and g, can walk back through.
const changeCap = 100

// noteChange keeps the row a change was made on, for g; and g,. A run of
// changes to one row is one place to come back to; a saved filter is none.
func (m *Model) noteChange(ops []outline.Op) {
	if len(ops) == 0 {
		return
	}
	id := ops[len(ops)-1].Row
	for top := id; top != ""; {
		r := m.tree.Row(top)
		if r == nil {
			return
		}
		if r.Parent == "" && top == filtersID {
			return
		}
		top = r.Parent
	}
	if n := len(m.changes); n == 0 || m.changes[n-1] != id {
		m.changes = append(m.changes, id)
		if len(m.changes) > changeCap {
			m.changes = m.changes[len(m.changes)-changeCap:]
		}
	}
	m.changeAt = len(m.changes)
}

// walkChanges goes count changes back (g;) or on (g,) through the rows
// changed this session. A row since deleted stands for its nearest live
// ancestor. On screen, the cursor moves to it; elsewhere it is opened
// where it lives, as a jump, so Ctrl+O comes back.
func (m *Model) walkChanges(older bool, count int) {
	if len(m.changes) == 0 {
		m.msg = "no change made yet this session"
		return
	}
	step := 1
	if older {
		step = -1
	}
	cur := m.current()
	at, target, found := m.changeAt, "", m.changeAt
	for left := max(count, 1); left > 0; {
		next := at + step
		if next < 0 || next >= len(m.changes) {
			break
		}
		at = next
		id := m.changes[at]
		for id != "" && !m.live(id) {
			if r := m.tree.Row(id); r != nil {
				id = r.Parent
			} else {
				id = ""
			}
		}
		// A change on the row the cursor is on is no place to go.
		if id == "" || (target == "" && id == cur) {
			continue
		}
		target, found = id, at
		left--
	}
	if target == "" {
		if older {
			m.msg = "at the oldest change"
		} else {
			m.msg = "at the newest change"
		}
		return
	}
	m.changeAt = found
	m.msg = fmt.Sprintf("change %d of %d", found+1, len(m.changes))
	for i, v := range m.vis {
		if v.id == target {
			m.cursor = i
			m.land()
			return
		}
	}
	m.jump(entry{kind: kindRow, id: target})
	m.msg = fmt.Sprintf("change %d of %d", found+1, len(m.changes))
}

// unreadStamp says why the stamp line stopped at a word, and what a word of
// its kind reads as, so the line is put right without leaving it.
func unreadStamp(w string) string {
	body := strings.TrimPrefix(w, "-")
	way := "the line reads #tag, ##context, @date, $state, *interval, ~colour and !"
	switch {
	case w != body && strings.HasPrefix(body, "$"):
		way = "a state is set, not taken off, as $open or $note"
	case w != body && (strings.HasPrefix(body, "@") || strings.HasPrefix(body, "*") || strings.HasPrefix(body, "~")):
		way = "-@, -@@, -* and -~ take the whole field off"
	case strings.HasPrefix(body, "~"):
		// On the stamp line ~ is a colour, not the filter's time.
		way = colourForm
	case sigilForm(body) != "":
		way = sigilForm(body)
	}
	return "cannot read " + w + ": " + way
}

// sigilForm says what a word of a sigil's kind reads as, for a word that
// starts like one and could not be read.
func sigilForm(w string) string {
	switch {
	case strings.HasPrefix(w, "@"):
		return "a day reads as @fri, @+3d, @dec4 or @2026-12-04"
	case strings.HasPrefix(w, "$"):
		return "a state is $open, $doing, $waiting, $done, $canceled, $parked or $note"
	case strings.HasPrefix(w, "*"):
		return "an interval reads as *3d, *2w or *monthly"
	case strings.HasPrefix(w, "##"):
		return "a context is a word starting with a letter, as ##home"
	case strings.HasPrefix(w, "#"):
		return "a tag starts with a letter"
	case strings.HasPrefix(w, "~"):
		return "a time reads as ~today, ~7d, ~2w, ~1m or ~1y, and ~~7d for an edit"
	case strings.HasPrefix(w, "!"):
		return "the flag is ! alone"
	}
	return ""
}

// dateOffer names, while a day is typed at the end of a row, the capture or
// the stamp line, the day it reads as, so @+10d or @dec4 is checked before
// it is kept: `@+10d is Sat Nov 28 · in 10 days`, and how many deliveries
// are due that day already, as `· 3 due then`. The filter reads its days
// back in words already, so it says nothing here.
func (m *Model) dateOffer(e *editor, surface string) string {
	w, day, _ := m.dateTyped(e, surface)
	if day == "" {
		return ""
	}
	said := w + " is " + dayName(day, m.today())
	if n := m.dueThen(day); n > 0 {
		said += " · " + strconv.Itoa(n) + " due then"
	}
	return said
}

// dateTyped is the day word being typed at the end of e, the day it reads
// as, and the rune it starts at; the day is "" when none is being typed.
func (m *Model) dateTyped(e *editor, surface string) (string, string, int) {
	if surface == askFilter || e.caret != len(e.buf) || len(e.buf) == 0 {
		return "", "", 0
	}
	line := string(e.buf)
	w := line[strings.LastIndexAny(line, " \t")+1:]
	rest, ok := strings.CutPrefix(w, "@")
	if !ok {
		return "", "", 0
	}
	rest = strings.TrimPrefix(rest, "@")
	day, ok := sigil.ParseDate(rest, m.today())
	if !ok {
		return "", "", 0
	}
	return w, day, len(e.buf) - len([]rune(w))
}

// dueThen is how many deliveries are due on day, leaving out the row being
// typed, whose own deadline is what the day is being chosen for.
func (m *Model) dueThen(day string) int {
	m.scan()
	n := m.dueOn[day]
	if e := m.edit; e != nil && !e.side && !e.body && m.tree.Row(e.row) != nil {
		if l := sigil.FromFields(m.tree.Row(e.row).Fields); delivery(l) && l.Due == day {
			n--
		}
	}
	return n
}

// calendarWeeks is how many weeks the calendar shows while a day is typed.
const calendarWeeks = 2

// dateCalendar draws, while a day is typed, the weeks around it from the
// Monday of its week: the day reversed, today underlined, days gone dim, and
// each day to come by the deliveries due on it, in the warning colour for one or
// two and the alert colour, bold, for three or more, so a full day is seen
// before the deadline is kept. It is nil while no day is typed.
func (m *Model) dateCalendar(e *editor, surface string) ([]string, int) {
	_, day, from := m.dateTyped(e, surface)
	if day == "" {
		return nil, 0
	}
	at, err := time.Parse("2006-01-02", day)
	if err != nil {
		return nil, 0
	}
	c := m.colors()
	// The list cell resets nothing inside it, so every change of style
	// is undone by its own code and the cell keeps its background.
	const plain = "\x1b[22;24;27m"
	today := m.today().Format("2006-01-02")
	start := at.AddDate(0, 0, -((int(at.Weekday()) + 6) % 7))
	lines := []string{c.dim + "Mo Tu We Th Fr Sa Su " + at.Format("Jan 2006")}
	for wk := range calendarWeeks {
		var b strings.Builder
		for d := range 7 {
			t := start.AddDate(0, 0, wk*7+d)
			key := t.Format("2006-01-02")
			// A day gone is no choice, whatever was due on it.
			style := c.text
			switch n := m.dueThen(key); {
			case key < today:
				style = c.dim
			case n >= 3:
				style = c.alert + sgrBold
			case n > 0:
				style = c.warn
			}
			if key == today {
				style += sgrUnderline
			}
			if key == day {
				style += sgrReverse + sgrBold
			}
			if d > 0 {
				b.WriteString(" ")
			}
			b.WriteString(style + fmt.Sprintf("%2d", t.Day()) + plain + c.text)
		}
		lines = append(lines, b.String())
	}
	return lines, from
}

// dayName is a day written out in full, with how far away it is.
func dayName(day string, today time.Time) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	name := t.Format("Mon Jan 2")
	_, days := sigil.DueLabel(day, today)
	if t.Year() != today.Year() {
		name += " " + strconv.Itoa(t.Year())
	}
	switch {
	case days == 0:
		return name + " · today"
	case days == 1:
		return name + " · tomorrow"
	case days == -1:
		return name + " · yesterday"
	case days < 0:
		return name + " · " + strconv.Itoa(-days) + " days ago"
	}
	return name + " · in " + strconv.Itoa(days) + " days"
}

// colourForm says what a colour reads as.
const colourForm = "a colour is a name, as ~teal or ~orange, or a hex value, as ~#3fa7c4"

package tui

import (
	"fmt"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strconv"
	"strings"
	"time"
)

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

package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
)

// editor is the one row being typed into. Its operations are already applied
// to the tree and are stored only when the edit ends, so one edit is one
// transaction and one undo step.
type editor struct {
	row        string
	buf        []rune
	caret, off int
	top        int // first drawn line of a tall editing row
	column     int // preferred column during consecutive vertical moves
	vertical   bool
	normal     bool   // the caret is on a character: keys are a grammar, not text
	inside     bool   // typing opened inside the row: Esc goes back to the caret
	sel        bool   // inside the row: a selection is being swept
	anchor     int    // inside the row: where that selection began
	lines      bool   // inside the row: V made the selection, so it takes whole lines
	pend       string // inside the row: a pending operator, and what it waits for
	count      int    // inside the row: a pending count
	opCount    int    // inside the row: the count before the operator
	past       []snapshot
	ahead      []snapshot
	cmd        []tea.KeyPressMsg // inside the row: the keys of the change being made
	how        string            // the key that opened the typing, while . can repeat it
	start      []rune            // the line as the typing found it
	at         int               // where in it the typing began
	fresh      bool              // the row was created by this edit
	merge      bool              // continue the undo step recorded by a split
	notes      bool              // the default the line was rendered against
	back       string            // where the cursor returns if a fresh row is abandoned
	body       bool              // the body of the row the pane opens, edited by lines
	side       bool              // a project's name typed in its sidebar entry: the line stays in its row
	sideC      bool              // opened by c in the sidebar: the typing it opens ends at Esc
	flash      [2]int            // the span y last took from the line, lit while it flashes
	// A walk through the colours a ~word could become: which is written,
	// zero being the word as typed, which walkDraft holds meanwhile.
	walk      int
	walkDraft string
	ops, inv  []outline.Op
}

// typedSpot is the row typing last ended in and where its caret stood.
type typedSpot struct {
	row   string
	caret int
}

// mark notes how typing began, so that what it adds can be repeated.
func (e *editor) mark(how string) {
	e.how, e.start, e.at = how, slices.Clone(e.buf), e.caret
}

// inserted is what the typing added where it began, and whether adding
// there is all it did.
func (e *editor) inserted() (string, bool) {
	tail := len(e.start) - e.at
	if e.how == "" || len(e.buf) < len(e.start) || !slices.Equal(e.buf[:e.at], e.start[:e.at]) ||
		!slices.Equal(e.buf[len(e.buf)-tail:], e.start[e.at:]) {
		return "", false
	}
	return string(e.buf[e.at : len(e.buf)-tail]), true
}

// typeAgain opens typing where it last ended, in the row it was in, as
// Vim's gi.
func (m *Model) typeAgain() {
	at := m.typedAt
	switch {
	case at.row == "":
		m.msg = keysIn("nothing typed yet: `A` types at the end of a row")
		return
	case !m.live(at.row):
		m.msg = keysIn("the row last typed in is gone: `u` brings it back")
		return
	}
	m.seek(at.row)
	if m.current() != at.row {
		m.msg = keysIn("the row last typed in is not shown here: `g;` goes to the last change")
		return
	}
	m.editRow(at.row)
	m.edit.caret = max(0, min(at.caret, len(m.edit.buf)))
	m.edit.mark("")
}

// defaultsToNotes reports whether children of parent default to notes: only
// top-level rows do, so a row opened under a task is a task.
func (m *Model) defaultsToNotes(parent string) bool {
	return parent == ""
}

func (m *Model) editRow(id string) {
	row := m.tree.Row(id)
	line := sigil.FromFields(row.Fields)
	notes := m.defaultsToNotes(row.Parent)
	buf := []rune(sigil.Format(line, notes, m.today()))
	m.edit = &editor{row: id, buf: buf, caret: len(buf), notes: notes}
}

func (m *Model) retypeRow(id string) {
	m.editRow(id)
	line := sigil.FromFields(m.tree.Row(id).Fields)
	line.Text = ""
	text := sigil.Format(line, m.edit.notes, m.today())
	// Spell even an implicit state: the replacement text may gain or lose
	// a trailing colon, but cc keeps the row's fields in either direction.
	lead := ""
	switch {
	case line.State == "":
		// A note is spelled where it leads the line, and typing starts after it.
		line.State = sigil.DefaultState(m.edit.notes, "")
		text, lead = sigil.Format(line, m.edit.notes, m.today()), sigil.NoteMark+" "
	case line.State == sigil.DefaultState(m.edit.notes, ""):
		text = strings.TrimSpace(text + " $" + line.State)
	}
	m.edit.buf, m.edit.caret = []rune(lead+" "+text), len([]rune(lead))
}

// textStart is where typing at the start of a line goes: after the mark that
// makes it a note, so the mark keeps leading the line.
func textStart(buf []rune) int {
	if s := string(buf); s == sigil.NoteMark || strings.HasPrefix(s, sigil.NoteMark+" ") {
		return min(len(buf), len(sigil.NoteMark)+1)
	}
	return 0
}

// setFields returns the operations that bring a row to want, skipping the
// fields that already agree. A change of state also restarts its clock.
func (m *Model) setFields(id string, want map[string]string) []outline.Op {
	have := m.tree.Row(id).Fields
	var ops []outline.Op
	field := func(name string) string {
		if v, ok := want[name]; ok {
			return v
		}
		return have[name]
	}
	for _, name := range []string{sigil.FieldText, fieldBody, sigil.FieldState, sigil.FieldFlag, sigil.FieldPin, sigil.FieldDue, sigil.FieldStart, sigil.FieldRepeat, sigil.FieldTags, sigil.FieldContext, sigil.FieldColor} {
		value, ok := want[name]
		if !ok || value == have[name] {
			continue
		}
		// A follow-up is waited on, not repeated: once closed, what it waited
		// for has come, so it closes for good.
		followUp := have[sigil.FieldState] == sigil.Waiting && field(sigil.FieldStart) != "" && field(sigil.FieldDue) == ""
		if every := field(sigil.FieldRepeat); name == sigil.FieldState && value == sigil.Done && every != "" && !followUp {
			// A repeating row is never done: closing it moves it on to its
			// next day and leaves it open. With a deadline, that is the
			// next deadline; without one, the day it comes back.
			moves := sigil.FieldStart
			if field(sigil.FieldDue) != "" {
				moves = sigil.FieldDue
			}
			next := sigil.NextDate(field(moves), every, m.today())
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: moves, Value: next})
			// The day the work was done is its own field, so undo, redo and
			// sync each act on this completion alone; a second close the
			// same day is the same day done.
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldDonePrefix + m.today().Format("2006-01-02"), Value: "1"})
			if moves == sigil.FieldDue && field(sigil.FieldStart) != "" {
				ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: sigil.FieldStart,
					Value: sigil.NextDate(field(sigil.FieldStart), every, m.today())})
			}
			if have[sigil.FieldState] != sigil.Open {
				ops = append(ops,
					outline.Op{Kind: outline.Set, Row: id, Field: sigil.FieldState, Value: sigil.Open},
					outline.Op{Kind: outline.Set, Row: id, Field: sigil.FieldChanged, Value: strconv.FormatInt(m.now(), 10)})
			}
			// Reset the checklist at every depth in this same undo step,
			// preserving each row's dates and every state other than done.
			changed := strconv.FormatInt(m.now(), 10)
			var reopen func(string)
			reopen = func(parent string) {
				for _, child := range m.tree.Children(parent) {
					if m.tree.Row(child).Fields[sigil.FieldState] == sigil.Done {
						ops = append(ops,
							outline.Op{Kind: outline.Set, Row: child, Field: sigil.FieldState, Value: sigil.Open},
							outline.Op{Kind: outline.Set, Row: child, Field: sigil.FieldChanged, Value: changed})
					}
					reopen(child)
				}
			}
			reopen(id)
			label, _ := sigil.DueLabel(next, m.today())
			m.msg = "repeats: next " + strings.TrimPrefix(label, "@")
			continue
		}
		ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: name, Value: value})
		if name == sigil.FieldState {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: sigil.FieldChanged, Value: strconv.FormatInt(m.now(), 10)})
			if value == sigil.Done {
				ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldCompletion, Value: store.NewID()})
			}
		}
	}
	return ops
}

// finishEdit ends the open edit and reports whether its row was kept. There
// is no cancel: the line stands, undo takes it back, and only a fresh row
// left blank disappears.
func (m *Model) finishEdit() bool {
	e := m.edit
	m.edit = nil
	if !e.normal && !e.body && !e.side {
		m.typedAt = typedSpot{e.row, e.caret}
	}
	if e.body {
		return m.finishBody(e)
	}
	if e.side {
		// A project typed out of the sidebar's list, by $parked or $done,
		// gives the selection to the entry now in its place.
		at := m.sideAt()
		defer func() {
			msg := m.msg
			m.sideKeep(at)
			m.msg = msg
		}()
	}
	typed := strings.TrimSpace(string(e.buf))
	if e.fresh && typed == "" {
		m.tree.Forget(e.row)
		m.rebuild()
		m.seek(e.back)
		return false
	}
	// A fresh row takes its default from where it ended up; an existing one
	// keeps the default its line was rendered against, so indenting it while
	// typing never changes a state nobody touched.
	notes := e.notes
	if e.fresh {
		notes = m.defaultsToNotes(m.tree.Row(e.row).Parent)
	}
	want := sigil.Parse(typed, notes, m.today()).Fields()
	if e.fresh && m.pinned(e.row) {
		// A fresh row was pinned by where it was opened, not by its line.
		want[sigil.FieldPin] = "1"
	}
	ops := m.setFields(e.row, want)
	if inv, err := m.apply(ops); err == nil {
		e.ops = append(e.ops, ops...)
		e.inv = append(inv, e.inv...)
	}
	if len(e.ops) > 0 {
		var saved bool
		if e.merge {
			saved = m.save(e.ops, e.inv)
			if saved {
				m.noteChange(e.ops)
				last := len(m.undo) - 1
				m.undo[last] = append(e.inv, m.undo[last]...)
				m.keepHistory()
			}
		} else {
			saved = m.record(e.ops, e.inv)
		}
		if !saved {
			if e.fresh {
				m.tree.Forget(e.row)
			}
			m.rebuild()
			m.seek(e.back)
			return false
		}
		e.merge = true
	}
	// A title typed anew is checked for its twin once the key is done; one
	// typed again by . was checked when it was first typed.
	if !m.replaying && slices.ContainsFunc(ops, func(op outline.Op) bool {
		return op.Kind == outline.Set && op.Field == sigil.FieldText
	}) {
		m.typedRow = e.row
	}
	switch typed, only := e.inserted(); {
	case !only || m.replaying:
	case e.how == "text":
		// Typing opened inside the row completes the change made there.
		m.textRepeat = textAct{keys: e.cmd, typed: typed}
	case strings.TrimSpace(typed) != "":
		m.repeat = repeatAct{how: e.how, typed: typed}
	}
	m.rebuild()
	m.seek(e.row)
	return true
}

// retype types the remembered text again: into a new row for o and O, else
// into each row given where the key would have put the caret. It is one
// undo step.
func (m *Model) retype(act repeatAct, rows []string) {
	m.replaying = true
	defer func() { m.replaying = false }()
	if act.how == "o" || act.how == "O" {
		if !m.single() {
			return
		}
		if m.newRowAt(act.how == "O", m.current()); m.edit != nil {
			m.edit.insert([]rune(act.typed))
			m.finishEdit()
		}
		return
	}
	cur := m.current()
	m.undoGroup = []outline.Op{}
	for _, id := range rows {
		if !m.live(id) {
			continue
		}
		if act.how == "cc" {
			m.retypeRow(id)
		} else if m.editRow(id); act.how == "I" {
			m.edit.caret = textStart(m.edit.buf)
		}
		m.edit.insert([]rune(act.typed))
		if !m.finishEdit() {
			break
		}
	}
	if len(m.undoGroup) > 0 {
		m.undo = append(m.undo, m.undoGroup)
		m.keepHistory()
	}
	m.undoGroup = nil
	m.seek(cur)
}

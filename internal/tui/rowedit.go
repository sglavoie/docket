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

// complete extends the sigil with the first matching value on Right.
func (m *Model) complete(e *editor, surface string, k string) bool {
	if k != "right" {
		return false
	}
	rest := m.completionSuffix(e, surface)
	if rest == "" {
		return false
	}
	e.insert([]rune(rest))
	return true
}

func (m *Model) editKey(msg tea.KeyPressMsg) {
	e := m.edit
	if e.normal {
		m.textKey(msg)
		if e.sideC && m.edit == e && !e.normal {
			e.inside = false
		}
		return
	}
	if e.body {
		m.bodyType(msg)
		return
	}
	if msg.String() != "up" && msg.String() != "down" {
		e.vertical = false
	}
	if m.walkValues(e, surfaceRow, msg.String()) {
		return
	}
	if m.complete(e, surfaceRow, msg.String()) {
		return
	}
	if e.side {
		// A project's name is one row: nothing splits it, joins it, indents
		// it or carries the typing on into another.
		switch msg.String() {
		case "enter", "esc":
			if msg.String() == "esc" && e.inside {
				m.textBack(e)
			} else {
				m.finishEdit()
			}
		case "up":
			m.editVertical(-1)
		case "down":
			m.editVertical(1)
		case "tab", "shift+tab":
		case "backspace":
			if e.caret > 0 {
				e.key(msg)
			}
		default:
			e.key(msg)
		}
		return
	}
	switch msg.String() {
	case "enter":
		if e.caret > 0 && e.caret < len(e.buf) && m.at.list == "" && m.at.query == "" {
			tail := append([]rune(nil), e.buf[e.caret:]...)
			e.buf, e.how = e.buf[:e.caret], ""
			if m.finishEdit() {
				m.newRowAt(false, e.row)
				if m.edit != nil {
					m.edit.buf = tail
					m.edit.merge = e.merge
					m.edit.mark("") // a split is not text to type again
				}
			}
			return
		}
		// A fresh row chains into the next one, so a list is typed without
		// leaving the keyboard's home row.
		if m.finishEdit() && e.fresh {
			m.newRow(false)
		}
	case "esc":
		// Typing ends where it was opened: inside the row, or in the outline.
		if e.inside {
			m.textBack(e)
		} else {
			m.finishEdit()
		}
	case "up":
		m.editVertical(-1)
	case "down":
		m.editVertical(1)
	case "tab":
		m.shift(e.row, true)
	case "shift+tab":
		m.shift(e.row, false)
	case "backspace":
		if len(e.buf) == 0 && e.fresh {
			m.finishEdit()
		} else if e.caret == 0 {
			m.joinEdit()
		} else {
			e.key(msg)
		}
	default:
		e.key(msg)
	}
}

// editNext keeps the row being typed and goes on typing in the row drawn
// above or below it, the caret in the same column. Each row is its own undo
// step. At either end the line stays as it is.
func (m *Model) editNext(by int) {
	e := m.edit
	next := m.cursor + by
	if e.side || next < 0 || next >= len(m.vis) {
		return
	}
	target := m.vis[next].id
	blank := e.fresh && strings.TrimSpace(string(e.buf)) == ""
	if !m.finishEdit() && !blank {
		return // the row could not be saved, and the status line says so
	}
	m.seek(target)
	if m.current() != target {
		return
	}
	m.editRow(target)
	m.edit.caret = min(e.caret, len(m.edit.buf))
}

// joinEdit keeps typing in the displayed predecessor, carrying the removal
// and any pending moves into that edit's undo step.
func (m *Model) joinEdit() {
	e := m.edit
	if m.at.list != "" || m.at.query != "" || m.cursor == 0 || len(m.tree.Children(e.row)) > 0 {
		return
	}
	previous := m.vis[m.cursor-1].id
	if e.fresh {
		m.tree.Forget(e.row)
		e.ops, e.inv = nil, nil
	} else {
		op := outline.Op{Kind: outline.Set, Row: e.row, Field: outline.FieldDeleted, Value: "1"}
		inv, err := m.apply([]outline.Op{op})
		if err != nil {
			m.msg = err.Error()
			return
		}
		e.ops = append(e.ops, op)
		e.inv = append(inv, e.inv...)
	}
	m.editRow(previous)
	m.edit.buf = append(append(m.edit.buf, ' '), e.buf...)
	m.edit.ops, m.edit.inv = e.ops, e.inv
	m.edit.merge = e.merge
	m.rebuild()
	m.seek(previous)
}

// key applies a text-editing key to the buffer.
func (e *editor) key(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "backspace":
		if e.caret > 0 {
			e.buf = append(e.buf[:e.caret-1], e.buf[e.caret:]...)
			e.caret--
		}
	case "delete":
		if e.caret < len(e.buf) {
			e.buf = append(e.buf[:e.caret], e.buf[e.caret+1:]...)
		}
	case "left":
		e.caret = max(e.caret-1, 0)
	case "right":
		e.caret = min(e.caret+1, len(e.buf))
	case "alt+left", "ctrl+left", "alt+b":
		e.caret = e.wordStart()
	case "alt+right", "ctrl+right", "alt+f":
		for e.caret < len(e.buf) && isBlank(e.buf[e.caret]) {
			e.caret++
		}
		for e.caret < len(e.buf) && !isBlank(e.buf[e.caret]) {
			e.caret++
		}
	case "home", "ctrl+a":
		e.caret = 0
	case "end", "ctrl+e":
		e.caret = len(e.buf)
	case "ctrl+u":
		e.buf = e.buf[e.caret:]
		e.caret = 0
	case "ctrl+k":
		e.buf = e.buf[:e.caret]
	case "ctrl+w", "alt+backspace":
		i := e.wordStart()
		e.buf = append(e.buf[:i], e.buf[e.caret:]...)
		e.caret = i
	default:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			e.insert([]rune(msg.Text))
		}
	}
}

// wordStart is where the word at or before the caret begins.
func (e *editor) wordStart() int {
	i := e.caret
	for i > 0 && isBlank(e.buf[i-1]) {
		i--
	}
	for i > 0 && !isBlank(e.buf[i-1]) {
		i--
	}
	return i
}

func (e *editor) insert(text []rune) {
	e.walk, e.walkDraft = 0, ""
	buf := make([]rune, 0, len(e.buf)+len(text))
	buf = append(buf, e.buf[:e.caret]...)
	buf = append(buf, text...)
	e.buf = append(buf, e.buf[e.caret:]...)
	e.caret += len(text)
}

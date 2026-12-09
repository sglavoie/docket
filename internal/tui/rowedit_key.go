package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/outline"
)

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

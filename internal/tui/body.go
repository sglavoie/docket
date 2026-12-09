package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
)

// A row's body is the text that does not fit on its line. It is one field of
// plain text, read and written at the head of the pane that opens the row,
// where the in-row grammar edits it by lines as well as characters. Nothing
// in it is read as a sigil.

const fieldBody = "body"

// bodyRow is the row whose body heads the pane, or nothing: the pane shows
// the rows under one row, unfiltered.
func (m *Model) bodyRow() string {
	if m.at.list != "" || m.at.query != "" || m.at.root == "" || !m.live(m.at.root) {
		return ""
	}
	return m.at.root
}

// enterBody steps into the body of the row the pane opens, on its last line.
func (m *Model) enterBody() {
	id := m.bodyRow()
	buf := []rune(m.tree.Row(id).Fields[fieldBody])
	e := &editor{row: id, buf: buf, normal: true, body: true}
	e.caret = lineStart(buf, len(buf))
	e.rest()
	m.edit = e
}

// finishBody keeps what was written in the body, as one undo step. Blanks at
// its end are dropped, so a body of blanks is no body.
func (m *Model) finishBody(e *editor) bool {
	text := strings.TrimRight(string(e.buf), " \t\n")
	if !m.live(e.row) {
		return false
	}
	if text == m.tree.Row(e.row).Fields[fieldBody] {
		return true
	}
	if !m.do(outline.Op{Kind: outline.Set, Row: e.row, Field: fieldBody, Value: text}) {
		return false
	}
	m.rebuild()
	return true
}

// bodyType is a key while typing in the body: Enter is a new line, Tab a
// tab, and Up and Down stay in the body.
func (m *Model) bodyType(msg tea.KeyPressMsg) {
	e := m.edit
	if msg.String() != "up" && msg.String() != "down" {
		e.vertical = false
	}
	switch msg.String() {
	case "enter":
		e.insert([]rune{'\n'})
	case "tab":
		e.insert([]rune{'\t'})
	case "shift+tab":
	case "esc":
		m.textBack(e)
	case "home", "ctrl+a":
		// A body has lines, so the keys of a line keep to the caret's.
		e.caret = lineStart(e.buf, e.caret)
	case "end", "ctrl+e":
		e.caret = lineEnd(e.buf, e.caret)
	case "ctrl+u":
		at := lineStart(e.buf, e.caret)
		e.buf = append(e.buf[:at], e.buf[e.caret:]...)
		e.caret = at
	case "ctrl+k":
		end := lineEnd(e.buf, e.caret)
		e.buf = append(e.buf[:e.caret], e.buf[end:]...)
	case "pgdown", "pgup":
		m.bodyPage(e, msg.String(), 1)
	case "up", "down":
		by := 1
		if msg.String() == "up" {
			by = -1
		}
		l := e.wrapped(m.editWidth(), nil)
		p := l.pos[e.caret]
		if !e.vertical {
			e.column = p.x
		}
		e.vertical = true
		if line := p.y + by; line >= 0 && line < len(l.lines) {
			e.caret = l.at(line, e.column)
		}
	default:
		e.key(msg)
	}
}

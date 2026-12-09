package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// bodyCache keeps the last body drawn, wrapped, so moving among the rows
// does not wrap it again.
type bodyCache struct {
	text  string
	width int
	lines []string
}

func (m *Model) bodyWrapped(text string, width int) []string {
	if c := m.bodyDrawn; c.text == text && c.width == width && c.lines != nil {
		return c.lines
	}
	lines := (&editor{buf: []rune(text)}).wrapped(width, nil).lines
	m.bodyDrawn = bodyCache{text, width, lines}
	return lines
}

// bodyWidth is the room a body has: the pane's width after the columns
// before a top-level row's text.
func (m *Model) bodyWidth(paneW int) int {
	return max(paneW-m.numberCols()-4, 1)
}

// linesUp is a place on the line n lines above the one holding at.
func linesUp(buf []rune, at, n int) int {
	at = lineStart(buf, at)
	for range n {
		if at == 0 {
			break
		}
		at = lineStart(buf, at-1)
	}
	return at
}

// bodyMotion reads the motions that differ in a body: they keep to the
// caret's line, or move by paragraph, sentence or to either end.
func bodyMotion(e *editor, k string, n int) (target int, inclusive, done bool) {
	at, buf := e.caret, e.buf
	start, end := lineStart(buf, at), lineEnd(buf, at)
	switch k {
	case "h", "left", "backspace":
		return max(at-n, start), false, true
	case "l", "right", "space":
		return min(at+n, end), false, true
	case "0", "home":
		return start, false, true
	case "^":
		return firstChar(buf, at), false, true
	case "$", "end":
		if end == start {
			return start, false, true
		}
		return end - 1, true, true
	case "}", "{":
		return paragraphMove(buf, at, k == "}", n), false, true
	case ")", "(":
		return sentenceMove(buf, at, k == ")", n), false, true
	case "gg":
		return firstChar(buf, 0), false, true
	case "G":
		return firstChar(buf, len(buf)), false, true
	}
	return at, false, false
}

// bodyStep is a key that does in a body what it cannot do in a row, or does
// by lines what a row does to its end.
func (m *Model) bodyStep(e *editor, k string, n int) (int, bool) {
	switch k {
	case "g":
		e.pend += "g"
		return textPending, true
	case "z":
		e.pend = "z"
		return textPending, true
	case "j", "down", "k", "up":
		// By drawn line, staying in the body; past its last line the caret
		// goes back to the rows.
		by := 1
		if k == "k" || k == "up" {
			by = -1
		}
		l := e.wrapped(m.editWidth(), nil)
		for range n {
			p := l.pos[e.caret]
			line := p.y + by
			if line < 0 {
				break
			}
			if line >= len(l.lines) {
				if e.sel || len(m.vis) == 0 {
					break
				}
				m.finishEdit()
				return textLeft, true
			}
			e.caret = l.at(line, p.x)
			e.rest()
		}
		return textMoved, true
	case "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup":
		m.bodyPage(e, k, n)
		return textMoved, true
	case "ctrl+e", "ctrl+y":
		by := n
		if k == "ctrl+y" {
			by = -n
		}
		m.bodyScroll(e, by)
		return textMoved, true
	case "o", "O":
		e.keep()
		at := lineStart(e.buf, e.caret)
		if k == "o" {
			at = lineEnd(e.buf, e.caret)
		}
		e.caret = at
		e.insert([]rune{'\n'})
		if k == "O" {
			return e.typeAt(at), true
		}
		return e.typeAt(at + 1), true
	case "J":
		for range max(n-1, 1) {
			if !e.bodyJoin() {
				break
			}
		}
		return textChanged, true
	case "x", "delete":
		return m.textOperate(e, "d", e.caret, min(e.caret+n, lineEnd(e.buf, e.caret))), true
	case "X":
		return m.textOperate(e, "d", max(e.caret-n, lineStart(e.buf, e.caret)), e.caret), true
	case "D":
		return m.textOperate(e, "d", e.caret, lineEnd(e.buf, e.caret)), true
	case "C":
		return m.textOperate(e, "c", e.caret, lineEnd(e.buf, e.caret)), true
	case "I":
		e.keep()
		return e.typeAt(firstChar(e.buf, e.caret)), true
	case "A":
		e.keep()
		return e.typeAt(lineEnd(e.buf, e.caret)), true
	case "p", "P":
		if !strings.HasSuffix(m.textRegister, "\n") {
			return 0, false
		}
		e.keep()
		for range n {
			e.bodyPut(m.textRegister, k == "p")
		}
		e.caret = firstChar(e.buf, e.caret)
		return textChanged, true
	case "*":
		m.msg = keysIn("a body filters nothing: `Esc`, then `/` filters the rows")
		return textMoved, true
	}
	return 0, false
}

// bodyOpenKey is where this machine keeps that a row's body stays open above
// its rows, beside the folds. A body is folded unless it was opened.
func bodyOpenKey(id string) string { return id + "\x1fbody" }

func (m *Model) bodyOpen(id string) bool { return m.folded[bodyOpenKey(id)] }

// bodyFolded is a body folded to one line: its first line with text, and how
// many lines more it holds.
func (m *Model) bodyFolded(text string, width int) string {
	lines := strings.Split(text, "\n")
	first := ""
	for _, l := range lines {
		if first = strings.TrimSpace(strings.ReplaceAll(l, "\t", " ")); first != "" {
			break
		}
	}
	more := ""
	if n := len(lines) - 1; n > 0 {
		more = " +" + strconv.Itoa(n)
	}
	room := max(width-ansi.StringWidth(more), 1)
	return ansi.Truncate(first, room, "…") + m.colors().dim + more + sgrReset
}

// bodyRoom is the lines the body has while the caret is in it: the pane's
// height after its header.
func (m *Model) bodyRoom() int {
	_, h := m.paneSize()
	return max(h-1, 1)
}

// bodyPage moves the caret half the body's room with Ctrl+D and Ctrl+U, all
// of it with Ctrl+F and Ctrl+B, by drawn line and staying in the body. The
// lines drawn scroll as far, so the caret keeps its place on the pane.
func (m *Model) bodyPage(e *editor, k string, n int) {
	caret, by := m.bodyPaged(e, k, n)
	l := e.wrapped(m.editWidth(), nil)
	e.top = max(0, min(e.top+by, len(l.lines)-m.bodyRoom()))
	e.caret = caret
	e.rest()
}

// bodyPaged is where a paging key takes the caret, and by how many drawn
// lines, without moving it.
func (m *Model) bodyPaged(e *editor, k string, n int) (int, int) {
	step := m.bodyRoom()
	if k == "ctrl+d" || k == "ctrl+u" {
		step = max(step/2, 1)
	}
	l := e.wrapped(m.editWidth(), nil)
	step *= min(max(n, 1), len(l.lines)/step+1)
	if k == "ctrl+u" || k == "ctrl+b" || k == "pgup" {
		step = -step
	}
	p := l.pos[min(e.caret, len(l.pos)-1)]
	line := max(0, min(p.y+step, len(l.lines)-1))
	return l.at(line, p.x), line - p.y
}

// bodyScroll scrolls the body's lines by, down for more, the caret staying
// on its line until it would leave the pane, as Ctrl+E and Ctrl+Y do.
func (m *Model) bodyScroll(e *editor, by int) {
	room := m.bodyRoom()
	l := e.wrapped(m.editWidth(), nil)
	e.top = max(0, min(e.top+by, len(l.lines)-room))
	p := l.pos[min(e.caret, len(l.pos)-1)]
	if line := max(e.top, min(p.y, e.top+room-1)); line != p.y {
		e.caret = l.at(line, p.x)
		e.rest()
	}
}

// bodyPlace draws the caret's line at the top, middle or bottom of the body,
// as zt, zz and zb do among the rows.
func (m *Model) bodyPlace(e *editor, where string) {
	room := m.bodyRoom()
	l := e.wrapped(m.editWidth(), nil)
	y := l.pos[min(e.caret, len(l.pos)-1)].y
	switch where {
	case "t":
		e.top = y
	case "z":
		e.top = y - room/2
	default:
		e.top = y - room + 1
	}
	e.top = max(0, min(e.top, len(l.lines)-room))
}

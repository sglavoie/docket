package tui

import (
	tea "charm.land/bubbletea/v2"
	"slices"
	"strconv"
	"strings"
)

// textGo completes a motion: it moves the caret, or hands the pending
// operator the text from the caret to where the motion goes.
func (m *Model) textGo(e *editor, k string, arg rune) int {
	op := e.pend[:min(len(e.pend), 1)]
	if !strings.Contains("dcyuU~", op) {
		op = ""
	}
	// Changing a word leaves the blank after it, as ce does.
	if op == "c" && (k == "w" || k == "W") && e.caret < len(e.buf) && !isBlank(e.buf[e.caret]) {
		k = map[string]string{"w": "e", "W": "E"}[k]
	}
	if e.body && op != "" {
		// Up and down, and to either end, an operator takes whole lines.
		n := max(e.textCount(), 1)
		switch k {
		case "j", "down":
			return m.bodyLines(e, op, e.caret, linesDown(e.buf, e.caret, n+1))
		case "k", "up":
			return m.bodyLines(e, op, e.caret, linesUp(e.buf, e.caret, n))
		case "gg":
			return m.bodyLines(e, op, e.caret, 0)
		case "G":
			return m.bodyLines(e, op, e.caret, len(e.buf))
		case "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup":
			to, _ := m.bodyPaged(e, k, n)
			return m.bodyLines(e, op, e.caret, to)
		}
	}
	target, inclusive, ok := m.textMotion(e, k, arg, e.textCount())
	if !ok {
		return textMoved
	}
	if op == "" {
		e.caret = target
		e.rest()
		return textMoved
	}
	from, to := e.caret, target
	if from > to {
		from, to = to, from
	}
	if inclusive {
		// A motion that takes the character it lands on takes the caret's
		// too when it goes back, as ge and % can.
		to++
	}
	return m.textOperate(e, op, from, min(to, len(e.buf)))
}

// textOperate applies an operator to a span of the line. What it takes goes
// to the text register, and a copy to the system clipboard as well.
func (m *Model) textOperate(e *editor, op string, from, to int) int {
	if from >= to && op != "c" {
		return textMoved
	}
	if isCaseOp(op) {
		e.keep()
		e.recase(op, from, to)
		e.caret = from
		return textChanged
	}
	if op == "y" {
		m.textRegister = string(e.buf[from:to])
		e.flash = [2]int{from, to}
		m.pendingCmd = tea.Batch(tea.SetClipboard(m.textRegister), m.startFlash())
		e.caret = from
		e.rest()
		return textMoved
	}
	e.keep()
	if op == "c" && e.body && to > from && e.buf[to-1] == '\n' {
		to-- // a changed paragraph keeps the line it is typed on
	}
	if from < to {
		m.textRegister = e.cut(from, to)
	}
	if op == "c" {
		return e.typeAt(from)
	}
	return textChanged
}

// caseLine changes the case of the whole line, or in a body of the caret's
// lines, as gUU, guu and g~~ do.
func (m *Model) caseLine(e *editor) int {
	op := e.pend
	if !e.body {
		return m.textOperate(e, op, 0, len(e.buf))
	}
	return m.bodyLines(e, op, e.caret, linesDown(e.buf, e.caret, max(e.textCount(), 1)))
}

// selSpan is what a selection takes: from where it began to the caret, both
// included, or with V the whole lines they stand on, which in a row is all of
// it.
func (e *editor) selSpan() (from, to int) {
	if !e.lines {
		return min(e.anchor, e.caret), min(max(e.anchor, e.caret)+1, len(e.buf))
	}
	if !e.body {
		return 0, len(e.buf)
	}
	return lineStart(e.buf, min(e.anchor, e.caret)), lineEnd(e.buf, max(e.anchor, e.caret))
}

// caseSelection changes the case of what is selected, as u and U do on a
// Vim selection. It is remembered as so many characters from the caret.
func (m *Model) caseSelection(e *editor, op string) int {
	from, to := e.selSpan()
	e.sel = false
	if e.lines && e.body {
		return m.bodyLines(e, op, e.anchor, e.caret)
	}
	e.caret = from
	if !e.body {
		e.cmd = textKeys("g" + op + strconv.Itoa(to-from) + "l")
	}
	return m.textOperate(e, op, from, to)
}

// textAgain makes the last change inside a row again, at the caret. When
// that change typed something, it is typed again and the caret stays in the
// row.
func (m *Model) textAgain(e *editor) int {
	act := m.textRepeat
	if len(act.keys) == 0 {
		m.msg = "nothing to repeat inside a row yet"
		return textMoved
	}
	// One step back for u, however many the keys take.
	e.pend, e.count, e.opCount = "", 0, 0
	base, before := len(e.past), snapshot{slices.Clone(e.buf), e.caret}
	for _, key := range act.keys {
		switch m.textStep(e, key) {
		case textLeft:
			return textLeft
		case textTyping:
			e.insert([]rune(act.typed))
			e.normal, e.inside, e.how = true, false, ""
			e.caret--
		case textChanged, textMoved:
			e.pend, e.count, e.opCount = "", 0, 0
		}
	}
	e.rest()
	e.past, e.ahead = append(e.past[:base], before), nil
	return textMoved
}

// textStatus is the status line while the caret is inside a row.
func (e *editor) textStatus() string {
	if e.body && !e.sel && e.pend == "" {
		return "in the body: j k { } move · i a o c d change · zo zc fold · Esc done"
	}
	if e.sel && e.lines {
		if e.body {
			return "selecting lines: motions extend · o the other end · d c y ~ act · > < shift · V or Esc ends"
		}
		return "selecting the line: d c y ~ act · V or Esc ends"
	}
	if e.sel {
		if e.body {
			return "selecting: motions extend · o the other end · d c y x ~ act · > < shift · v or Esc ends"
		}
		return "selecting: motions extend · o the other end · d c y x ~ act · v or Esc ends"
	}
	if e.pend == "g" {
		says := "ge gE back to a word's end · gu gU g~ lower, upper, switch case"
		if e.body {
			says = "gg the first line · " + says
		}
		return says
	}
	if isCaseOp(e.pend) {
		op := "g" + e.pend
		return op + "w " + op + "e " + op + "$ through a motion · " + op + "iw " + op + "i\" objects · " + op + e.pend + " the line"
	}
	if op := e.pend[:min(len(e.pend), 1)]; op == "d" || op == "c" || op == "y" {
		// A waiting operator says what may follow it, as one does on the
		// outline.
		if len(e.pend) == 2 && strings.Contains("ia", e.pend[1:]) {
			says := e.pend + "w a word · " + e.pend + "\" quotes · " + e.pend + "( [ { < brackets"
			if !e.body {
				says += " · " + e.pend + "@ # $ ~ * a field"
			}
			return says
		}
		if len(e.pend) == 1 {
			return op + "w " + op + "e " + op + "$ " + op + "t, " + op + "n through a motion · " + op + "iw " + op + "i\" " + op + "i( " + op + "i@ objects"
		}
	}
	return "in the row: w b e f n move · i a c d x change · v select · Esc done"
}

// rowStep is a key that moves among the rows while the caret is in one: the
// caret goes on into the row the key lands on, as j and k carry it past the
// row's first or last line. A selection keeps to its row.
func (m *Model) rowStep(e *editor, k string) (int, bool) {
	switch k {
	case "z":
		e.pend = "z"
		return textPending, true
	case "G", "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup":
		if e.sel && k == "G" {
			return 0, false // a selection reaches the end of its row
		}
		target, _ := m.motionTarget(k, e.textCount())
		return m.textRowGo(e, target), true
	case "ctrl+e", "ctrl+y":
		// The pane scrolls under the row; the caret goes on into another
		// only when its own would leave the pane.
		by := max(e.textCount(), 1)
		if k == "ctrl+y" {
			by = -by
		}
		cur := m.cursor
		m.nudge = by
		m.paneLines(m.paneSize())
		target := m.cursor
		m.cursor = cur
		return m.textRowGo(e, target), true
	}
	return 0, false
}

// rowPlace takes the key after a z in a row: zt, zz and zb draw the row at
// the top, middle or bottom of the pane, as they do on the outline.
func (m *Model) rowPlace(e *editor, k string) int {
	e.pend = ""
	if k == "t" || k == "z" || k == "b" {
		m.scroll = k[0]
	}
	return textMoved
}

// textRowGo keeps the row the caret is in and puts the caret in the shown
// row at target, on its first line in the caret's column.
func (m *Model) textRowGo(e *editor, target int) int {
	if e.sel || target == m.cursor || target < 0 || target >= len(m.vis) {
		return textMoved
	}
	x := e.wrapped(m.editWidth(), nil).pos[e.caret].x
	if m.textMove(m.vis[target].id) {
		l := m.edit.wrapped(m.editWidth(), nil)
		m.edit.caret = l.at(0, x)
		m.edit.rest()
	}
	if m.edit != e {
		return textLeft
	}
	return textMoved
}

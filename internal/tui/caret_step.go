package tui

import (
	tea "charm.land/bubbletea/v2"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

func (m *Model) textStep(e *editor, msg tea.KeyPressMsg) int {
	k := msg.String()
	if k == "esc" {
		// Esc drops what is pending, else leaves the row, keeping it.
		if e.pend != "" || e.count > 0 || e.opCount > 0 {
			return textMoved
		}
		if e.sel {
			e.sel = false
			return textMoved
		}
		m.finishEdit()
		return textLeft
	}

	// A key that waits for one character takes this one whole.
	if last := e.pend[max(len(e.pend)-1, 0):]; last != "" && strings.Contains("fFtTr", last) {
		return m.textArg(e, last, msg)
	}

	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' && (k != "0" || e.count > 0) && len(e.pend) < 2 {
		e.count = min(e.count*10+int(k[0]-'0'), 1<<20)
		return textPending
	}

	// A g waits for its second key, alone or after an operator: gg in a
	// body, ge and gE back to a word's end, and gu gU g~ the case operators.
	if strings.HasSuffix(e.pend, "g") {
		return m.textAfterG(e, k)
	}

	// In a body z folds it: zc to its first line, zo open above the rows,
	// za the other way, as it shows once the caret leaves it.
	if e.body && e.pend == "z" {
		return m.bodyFold(e, k)
	}
	if e.pend == "z" {
		return m.rowPlace(e, k)
	}

	// An operator is waiting for a motion or a text object.
	if e.pend != "" {
		return m.textAfterOperator(e, k)
	}

	if e.sel {
		var r int
		if r, k = m.textSelected(e, k); k == "" {
			return r
		}
	}

	n := max(e.textCount(), 1)
	if e.body {
		if r, ok := m.bodyStep(e, k, n); ok {
			return r
		}
	} else if !e.side {
		if r, ok := m.rowStep(e, k); ok {
			return r
		}
	}
	switch k {
	case "v", "V":
		if len(e.buf) > 0 {
			e.sel, e.anchor, e.lines = true, e.caret, k == "V"
		}
		return textMoved
	case "*":
		return m.textFilter(e)
	case "d", "c", "y":
		e.pend, e.opCount, e.count = k, e.count, 0
		return textPending
	case "f", "F", "t", "T", "r":
		e.pend = k
		return textPending
	case "g":
		e.pend = k
		return textPending
	case "ctrl+a", "ctrl+x":
		by := n
		if k == "ctrl+x" {
			by = -n
		}
		if !e.bump(by) {
			m.msg = "no number at or after the caret"
			return textMoved
		}
		return textChanged
	case "j", "down", "k", "up":
		return m.textLine(e, k, n)
	case "n", "N":
		return m.textSeek(e, k == "n", n)
	case "x", "delete":
		return m.textOperate(e, "d", e.caret, min(e.caret+n, len(e.buf)))
	case "X":
		return m.textOperate(e, "d", max(e.caret-n, 0), e.caret)
	case "D":
		return m.textOperate(e, "d", e.caret, len(e.buf))
	case "C":
		return m.textOperate(e, "c", e.caret, len(e.buf))
	case "s":
		return m.textOperate(e, "c", e.caret, min(e.caret+n, len(e.buf)))
	case "~":
		return e.switchCase(n)
	case "i":
		e.keep()
		return e.typeAt(e.caret)
	case "a":
		e.keep()
		return e.typeAt(e.caret + 1)
	case "I":
		e.keep()
		return e.typeAt(textStart(e.buf))
	case "A":
		e.keep()
		return e.typeAt(len(e.buf))
	case "p", "P":
		return m.textPut(e, k, n)
	case "u":
		return m.textUndo(e)
	case "ctrl+r":
		return m.textRedo(e)
	case ".":
		return m.textAgain(e)
	}
	return m.textGo(e, k, 0)
}

// textArg takes the character a key was waiting for.
func (m *Model) textArg(e *editor, last string, msg tea.KeyPressMsg) int {
	arg := []rune(msg.Text)
	if len(arg) != 1 {
		return textMoved
	}
	if last == "r" {
		n := max(e.textCount(), 1)
		if e.caret+n > len(e.buf) {
			return textMoved
		}
		e.keep()
		for i := range n {
			e.buf[e.caret+i] = arg[0]
		}
		e.caret += n - 1
		return textChanged
	}
	return m.textGo(e, last, arg[0])
}

// textAfterG takes the key after a g.
func (m *Model) textAfterG(e *editor, k string) int {
	e.pend = strings.TrimSuffix(e.pend, "g")
	switch {
	case k == "g" && e.body:
		return m.textGo(e, "gg", 0)
	case k == "g" && e.pend == "" && !e.side:
		// In a row, as G, it goes on to the first row, or the one counted.
		target, _ := m.motionTarget("gg", e.textCount())
		return m.textRowGo(e, target)
	case k == "e" || k == "E":
		return m.textGo(e, "g"+k, 0)
	case isCaseOp(e.pend) && k == e.pend:
		// gUgU, as gUU, takes the whole line.
		return m.caseLine(e)
	case e.pend == "" && isCaseOp(k) && e.sel:
		return m.caseSelection(e, k)
	case e.pend == "" && isCaseOp(k):
		e.pend, e.opCount, e.count = k, e.count, 0
		return textPending
	}
	return textMoved
}

// bodyFold takes the key after a z in a body.
func (m *Model) bodyFold(e *editor, k string) int {
	e.pend = ""
	open := m.bodyOpen(e.row)
	switch k {
	case "o":
		open = true
	case "c":
		open = false
	case "a":
		open = !open
	case "t", "z", "b":
		m.bodyPlace(e, k)
		return textMoved
	default:
		return textMoved
	}
	m.setFold(bodyOpenKey(e.row), open)
	m.msg = "the body folds to its first line above the rows"
	if open {
		m.msg = "the body stays open above the rows"
	}
	return textMoved
}

// textAfterOperator takes what an operator was waiting for: a motion or a
// text object.
func (m *Model) textAfterOperator(e *editor, k string) int {
	if e.body && len(e.pend) == 1 && strings.Contains("dcy", e.pend) {
		// Doubled, an operator takes whole lines, since a body has no
		// rows to give it to.
		if k == e.pend {
			return m.bodyLines(e, k, e.caret, linesDown(e.buf, e.caret, max(e.textCount(), 1)))
		}
	}
	if len(e.pend) == 1 && strings.Contains("dcyuU~", e.pend) && k == "g" {
		e.pend += k
		return textPending
	}
	if isCaseOp(e.pend) && k == e.pend {
		return m.caseLine(e)
	}
	if len(e.pend) == 2 {
		from, to, ok := textObject(e, k, e.pend[1] == 'i')
		if fieldSigils[k] != "" && !e.body {
			if from, to, ok = m.fieldObject(e, k, e.pend[1] == 'i'); !ok {
				m.msg = "no " + fieldSigils[k] + " in this row: " + keyName(k) + " on the stamp line sets one"
			}
		}
		if !ok {
			return textMoved
		}
		if e.pend[0] == 'v' {
			// A text object named while selecting is what is selected.
			e.anchor, e.caret = from, max(to-1, from)
			return textMoved
		}
		return m.textOperate(e, e.pend[:1], from, to)
	}
	switch k {
	case "i", "a":
		e.pend += k
		return textPending
	case "f", "F", "t", "T":
		e.pend += k
		return textPending
	}
	return m.textGo(e, k, 0)
}

// textSelected takes a key while text is selected. It returns the key still
// to be taken, or none when it is spent.
func (m *Model) textSelected(e *editor, k string) (int, string) {
	// A selection runs from where v was pressed to the caret, both
	// included. The key that acts on it ends it.
	from, to := e.selSpan()
	lines := e.lines && e.body
	switch k {
	case "v", "V":
		// The other key turns the selection into its kind, as in Vim;
		// its own key ends it.
		if e.lines == (k == "V") {
			e.sel = false
		}
		e.lines = k == "V"
		return textMoved, ""
	case ">", "<":
		if e.body {
			m.shiftLines(e, max(e.textCount(), 1), k == ">")
		}
		return textMoved, ""
	case "o":
		// The caret goes to the other end, so that end can be moved,
		// as o does while sweeping rows.
		e.anchor, e.caret = e.caret, e.anchor
		return textMoved, ""
	case "i", "a":
		e.pend = "v" + k
		return textPending, ""
	case "y":
		e.sel = false
		if lines {
			return m.bodyLines(e, "y", e.anchor, e.caret), ""
		}
		return m.textOperate(e, "y", from, to), ""
	case "u", "U":
		return m.caseSelection(e, k), ""
	case "d", "x", "c", "s", "~":
		if lines {
			// Whole lines go as dd and cc take them, so p puts them back
			// as lines.
			e.sel = false
			return m.bodyLines(e, map[string]string{"d": "d", "x": "d", "c": "c", "s": "c", "~": "~"}[k], e.anchor, e.caret), ""
		}
		if e.body && k != "~" {
			// A body's selection may run over lines, which a count of
			// characters on one line cannot say again.
			e.sel = false
			return m.textOperate(e, map[string]string{"d": "d", "x": "d", "c": "c", "s": "c"}[k], from, to), ""
		}
		// Remembered as so many characters from the caret, which is what
		// the dot key makes again.
		if k == "d" {
			k = "x"
		} else if k == "c" {
			k = "s"
		}
		e.sel, e.caret, e.count, e.opCount = false, from, to-from, 0
		e.cmd = textKeys(strconv.Itoa(to-from) + k)
	case "D", "C", "X", "r", "I", "A", "p", "P", "ctrl+r", ".", "*", "delete", "ctrl+a", "ctrl+x":
		return textMoved, ""
	}
	return 0, k
}

// textLine moves the caret by drawn line.
func (m *Model) textLine(e *editor, k string, n int) int {
	// By drawn line. Past the row's first or last line the caret goes on
	// into the row drawn above or below, keeping this one, as Up and
	// Down do while typing. A selection stays in its row.
	by := 1
	if k == "k" || k == "up" {
		by = -1
	}
	for range n {
		cur := m.edit
		l := cur.wrapped(m.editWidth(), nil)
		p := l.pos[cur.caret]
		if line := p.y + by; line >= 0 && line < len(l.lines) {
			cur.caret = l.at(line, p.x)
			cur.rest()
			continue
		}
		next := m.cursor + by
		if cur.sel || cur.side || next < 0 || next >= len(m.vis) || !m.textMove(m.vis[next].id) {
			break
		}
		l = m.edit.wrapped(m.editWidth(), nil)
		line := 0
		if by < 0 {
			line = len(l.lines) - 1
		}
		m.edit.caret = l.at(line, p.x)
		m.edit.rest()
	}
	if m.edit != e {
		return textLeft
	}
	return textMoved
}

// textPut puts the text register after or before the caret.
func (m *Model) textPut(e *editor, k string, n int) int {
	if m.textRegister == "" {
		m.msg = keysIn("nothing to put: `y`, `d`, `c` and `x` inside a row fill the text register")
		return textMoved
	}
	e.keep()
	at := e.caret
	if k == "p" && len(e.buf) > 0 {
		at++
	}
	e.caret = at
	// Lines taken from a body join into one when put in a row.
	put := m.textRegister
	if strings.ContainsAny(put, "\n\t") {
		put = strings.Join(strings.Fields(put), " ")
	}
	e.insert([]rune(strings.Repeat(put, n)))
	e.caret--
	return textChanged
}

// textUndo takes back the last change made in this row.
func (m *Model) textUndo(e *editor) int {
	if len(e.past) == 0 {
		m.msg = keysIn("nothing to undo inside this row: `Esc`, then `u`")
		return textMoved
	}
	last := e.past[len(e.past)-1]
	e.past = e.past[:len(e.past)-1]
	e.ahead = append(e.ahead, snapshot{slices.Clone(e.buf), e.caret})
	e.buf, e.caret = last.buf, last.caret
	return textMoved
}

// textRedo makes again the last change taken back in this row.
func (m *Model) textRedo(e *editor) int {
	if len(e.ahead) == 0 {
		m.msg = "nothing to redo inside this row"
		return textMoved
	}
	next := e.ahead[len(e.ahead)-1]
	e.ahead = e.ahead[:len(e.ahead)-1]
	e.past = append(e.past, snapshot{slices.Clone(e.buf), e.caret})
	e.buf, e.caret = next.buf, next.caret
	return textMoved
}

// switchCase switches the case of n characters from the caret.
func (e *editor) switchCase(n int) int {
	if len(e.buf) == 0 {
		return textMoved
	}
	e.keep()
	for range min(n, len(e.buf)-e.caret) {
		r := e.buf[e.caret]
		if unicode.IsUpper(r) {
			e.buf[e.caret] = unicode.ToLower(r)
		} else {
			e.buf[e.caret] = unicode.ToUpper(r)
		}
		e.caret++
	}
	return textChanged
}

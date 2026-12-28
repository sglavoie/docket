package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// operate completes an operator: doubled it takes rows, with a motion the
// rows from the cursor to where the motion goes. A change is what the dot
// key repeats next.
func (m *Model) operate(op, k string, count int) {
	tree, gen := m.tree, m.tree.Gen()
	if k == op {
		if count > 0 && len(m.picked) > 0 {
			m.msg = keysIn("a count cannot act on a selection: act without one, or `Esc` clears the selection")
			return
		}
		m.takeRows(op, m.countedRows(count))
	} else if target, ok := m.motionTarget(k, count); ok {
		if len(m.picked) > 0 {
			m.msg = "a motion cannot act on a selection: double the key instead, as in " + keyName(op+op)
			return
		}
		m.takeRows(op, m.shownRange(m.cursor, target))
	} else if k == "ic" || k == "is" {
		m.takeRows(op, m.rowObject(k))
	}
	if m.tree == tree && m.tree.Gen() != gen {
		m.repeat = repeatAct{key: op, motion: k, count: count}
	}
}

// rowObject is the rows an operator takes by the tree and not by a motion:
// ic the rows under the cursor's row, is that row with all its siblings.
// Each goes with everything under it, shown or folded.
func (m *Model) rowObject(k string) []string {
	cur := m.current()
	switch {
	case cur == "":
		return nil
	case len(m.picked) > 0:
		m.msg = keysIn("a row object cannot act on a selection: press `Esc` to clear it")
		return nil
	case m.at.list != "" || m.at.query != "":
		m.msg = keysIn("a list or a filter does not show a row's branch: open the row first (`h`)")
		return nil
	}
	parent := cur
	if k == "is" {
		parent = m.tree.Row(cur).Parent
	}
	var ids []string
	for _, id := range m.tree.Children(parent) {
		if !hiddenTop(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		m.msg = "no rows under this one"
	}
	return ids
}

// under lists the rows beneath a row that go and come back with it.
func (m *Model) under(id string) []string {
	var out []string
	for _, kid := range m.tree.Children(id) {
		if r := m.tree.Row(kid); r != nil && !r.Deleted() {
			out = append(append(out, kid), m.under(kid)...)
		}
	}
	return out
}

// Capture live subtrees before deletion, using the same format as export.
func (m *Model) takeRows(op string, ids []string) {
	if len(ids) == 0 {
		return
	}
	if op == ">" || op == "<" {
		m.moveBlock(ids, op)
		return
	}
	text, n := m.writeRows(m.selectedRoots(ids))
	m.register = text
	m.pendingCmd = tea.SetClipboard(text)
	if op == "y" {
		m.copied = text
		m.msg = "copied " + rowCount(n)
		// What went is lit for a moment, its rows beneath included, so the
		// copy can be checked against the screen.
		lit := map[string]bool{}
		for _, id := range ids {
			lit[id] = true
			for _, kid := range m.under(id) {
				lit[kid] = true
			}
		}
		m.flashed = lit
		m.pendingCmd = tea.Batch(m.pendingCmd, m.startFlash())
		return
	}
	var ops []outline.Op
	for _, id := range ids {
		ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: outline.FieldDeleted, Value: "1"})
	}
	if m.do(ops...) {
		m.rebuild()
		// Delete asks nothing, so it says what went: a folded row takes
		// rows with it that were never on screen.
		m.msg = "deleted " + rowCount(n)
	}
}

// normalAct dispatches a completed key, with an optional row or motion count.
func (m *Model) normalAct(k string, count int) {
	if target, ok := m.motionTarget(k, count); ok {
		m.cursor = target
		if k == "n" || k == "N" {
			m.land()
		}
		switch k {
		case "gg", "G", "home", "end", "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup":
			m.startGlide()
		}
		return
	}
	cur := m.current()
	if m.placeAct(k, cur, count) || cur == "" {
		return
	}
	m.rowAct(k, cur, count)
}

// placeAct does an act that needs no row under the cursor, and reports
// whether the key is spent.
func (m *Model) placeAct(k, cur string, count int) bool {
	switch k {
	case "o":
		if m.single() {
			m.newRow(false)
		}
	case "O":
		if m.single() {
			m.newRow(true)
		}
	case "/":
		// A fresh filter reads &. as the row the cursor is on now.
		if m.at.query == "" {
			m.at.here = cur
		}
		buf := []rune(m.at.query)
		m.ask = &prompt{kind: askFilter, ed: editor{buf: buf, caret: len(buf)}}
	case ":":
		m.ask = &prompt{kind: askCommand}
	case ".":
		m.repeatLast(count)
		return true
	case "u":
		m.replay(&m.undo, &m.redo, "undo")
	case "ctrl+r":
		m.replay(&m.redo, &m.undo, "redo")
	case "tab":
		m.sideFrom = m.departure()
		m.sideFocus = true
	case "p", "P":
		m.put(m.register, k == "P")
	case "gp", "gP":
		// The last copy, whatever has been deleted since.
		if m.copied == "" && !m.sideFocus {
			m.msg = keysIn("nothing copied to put: `y` copies")
		} else {
			m.put(m.copied, k == "gP")
		}
	case "f":
		m.ask = &prompt{kind: askJump}
	case "F":
		m.ask = &prompt{kind: askFilters}
	case "gs":
		m.goStart()
	case "gS":
		m.nextStart(max(count, 1))
	case "g;", "g,":
		m.walkChanges(k == "g;", count)
		return true
	case "ctrl+o", "ctrl+i":
		// Back along the trail of jumps, and forward again.
		for range max(count, 1) {
			if !m.travel(k == "ctrl+o") {
				break
			}
		}
		return true
	case "a":
		m.ask = &prompt{kind: askCapture}
	case "zt", "zz", "zb":
		// The cursor's row is drawn at the top, middle or bottom of the pane.
		m.scroll = k[1]
		return true
	case "ctrl+e", "ctrl+y":
		// The pane scrolls a row, or the count, under a cursor that stays on
		// its row until it would leave the pane, as in Vim.
		m.nudge = max(count, 1)
		if k == "ctrl+y" {
			m.nudge = -m.nudge
		}
		m.paneLines(m.paneSize())
		if m.sweep != "" {
			m.updateSweep()
		}
		return true
	case "zm", "zr":
		m.foldStep(k == "zm", count)
		return true
	case "gv":
		m.reselect()
		return true
	case "gi":
		if m.single() {
			m.typeAgain()
		}
		return true
	case "esc":
		m.widen(cur)
	}
	return false
}

// rowAct does an act on the cursor's row, a count of rows or the selection.
func (m *Model) rowAct(k, cur string, count int) {
	if k == "ctrl+a" || k == "ctrl+x" {
		// As in Vim the count is how much: days, not rows.
		m.bumpDays(m.acting(), k == "ctrl+a", count)
		return
	}
	ids := m.countedRows(count)
	switch k {
	case "A", "I", "cc":
		if m.single() {
			if k == "cc" {
				m.retypeRow(cur)
			} else {
				m.editRow(cur)
				if k == "I" {
					m.edit.caret = textStart(m.edit.buf)
				}
			}
			m.edit.mark(k)
		}
	case "w", "b", "e", "W", "B", "E":
		// A word motion steps into the row's text.
		if m.single() {
			m.enterText(cur, k, count)
		}
	case "enter":
		if m.single() {
			m.leave()
			m.zoom = append(m.zoom, m.at)
			m.at, m.cursor = place{root: cur}, 0
			m.arrive()
		}
	case "v":
		if m.picked[cur] {
			delete(m.picked, cur)
		} else {
			m.picked[cur] = true
		}
		m.cursor = min(m.cursor+1, len(m.vis)-1)
	case "#", "@", "$", "-", "*", "~":
		// A sigil typed on the rows opens the stamp line already holding it.
		m.ask = &prompt{kind: askStamp, ed: editor{buf: []rune(k), caret: 1}, rows: ids}
	case "h", "left":
		m.foldOrParent(cur)
	case "l", "right":
		m.unfoldOrChild(cur)
	case "x":
		m.toggleDone(ids)
	case "!":
		m.toggle(ids, sigil.FieldFlag, "1")
	case "^":
		// A pin is an order the user asks for: the row is drawn first among
		// its siblings, and the cursor goes with it.
		m.toggle(ids, sigil.FieldPin, "1")
		m.rebuild()
		m.seek(cur)
	case "t":
		// Today is a pick that lapses by itself: the field holds the day it
		// was made, and tomorrow that is no longer today.
		m.pick(ids, kindToday)
	case "gw":
		m.pick(ids, kindWeek)
	case "gm":
		m.pick(ids, kindMonth)
	case "m":
		m.ask = &prompt{kind: askMove, rows: ids}
	case "L":
		m.ask = &prompt{kind: askLink, rows: ids}
	case "R":
		// Where the row's work was left off, read back when it is taken up.
		if m.single() {
			note := []rune(m.tree.Row(cur).Fields[fieldResume])
			m.ask = &prompt{kind: askResume, ed: editor{buf: note, caret: len(note)}, rows: []string{cur}}
		}
	case "C":
		// What to verify before the row is delivered, read back as its
		// deadline nears and when it is taken up.
		if m.single() {
			note := []rune(m.tree.Row(cur).Fields[fieldCheck])
			m.ask = &prompt{kind: askCheck, ed: editor{buf: note, caret: len(note)}, rows: []string{cur}}
		}
	case "gl":
		if m.single() {
			m.follow()
		}
	case "gx":
		if m.single() {
			m.openAddress()
		}
	case "gL":
		if m.single() {
			m.goBack()
		}
	case "gy":
		if m.single() {
			m.copyLink(cur)
		}
	case "gf":
		if m.single() {
			m.goProject(cur)
		}
	case "gn", "gN":
		if m.single() {
			m.enterMatch(k == "gn")
		}
	case "zc", "zo":
		m.foldBranches(ids, k == "zc")
	case "zM", "zR":
		// Every fold under the pane's root, as Vim's zM and zR; the count
		// and the selection play no part.
		m.foldOutline(k == "zM")
	case "J", "K":
		if m.at.list == kindToday {
			if m.single() {
				m.reorderToday(cur, k == "J")
			}
		} else if len(m.picked) > 0 {
			m.moveBlock(ids, k)
		} else {
			m.reorder(cur, k == "J")
		}
	default:
		if hint, ok := strayKeys[k]; ok {
			m.msg = hint
		}
	}
}

// repeatLast makes the last change to rows again.
func (m *Model) repeatLast(count int) {
	// A count given now replaces the one the act was made with; rows
	// selected now are what it lands on.
	act, n := m.repeat, count
	if n == 0 && (len(m.picked) == 0 || act.key == "ctrl+a" || act.key == "ctrl+x") {
		// Ctrl+A and Ctrl+X count days, which a selection does not replace.
		n = act.count
	}
	switch {
	case act.line != "":
		m.applyStamp(m.countedRows(count), act.line)
	case act.to.kind != "":
		m.moveTo(m.countedRows(count), act.to)
	case act.link.kind != "":
		m.linkTo(m.countedRows(count), act.link)
	case act.old != "":
		m.swapText(m.countedRows(count), act.old, act.new)
	case act.motion != "":
		m.operate(act.key, act.motion, n)
	case act.key != "":
		m.act(act.key, n)
	case act.how != "":
		m.retype(act, m.countedRows(count))
	default:
		m.msg = "nothing to repeat"
	}
}

// widen undoes the most recent narrowing: the selection, then the filter,
// then the zoom.
func (m *Model) widen(cur string) {
	if len(m.picked) > 0 {
		m.clearSelection()
	} else if m.at.query != "" {
		m.find, m.findHere, m.at.query = m.at.query, m.at.here, ""
		m.refilter()
		m.vis = nil
		m.rebuild()
		m.seek(cur)
		m.land()
	} else if n := len(m.zoom); n > 0 {
		was := m.at.root
		if m.at.returnRow != "" {
			was = m.at.returnRow
		}
		m.leave()
		m.at, m.zoom = m.zoom[n-1], m.zoom[:n-1]
		m.rebuild()
		m.seek(was)
		m.land()
	}
}

package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// sideKey handles the sidebar while it has focus. Moving shows each
// destination at once; prompts can capture, jump or run a command.
func (m *Model) sideKey(k string) {
	g, d, c, z := m.prefix == "g", m.prefix == "d", m.prefix == "c", m.prefix == "z"
	m.prefix = ""
	_, height := m.size()
	page := max(height-2, 1) // exclude the header and status line
	if c {
		m.sideChange(k)
		return
	}
	if z {
		m.sidePlace(k)
		return
	}
	switch k {
	case "A", "I", "w", "b", "e", "W", "B", "E":
		m.sideType(k)
	case "c":
		if m.sideTyped() {
			m.prefix = "c"
		}
	case "d":
		if d {
			m.sideDelete()
		} else {
			m.prefix = "d"
		}
	case "^":
		// The entry is the project's top-level row, pinned as it is in
		// Projects. The selection stays where it is, on the entry now there,
		// so pinning one project after another never jumps to the top.
		if m.sel.kind == kindProject {
			at := m.sideAt()
			m.toggle([]string{m.sel.id}, sigil.FieldPin, "1")
			m.scan() // the entries in their new order
			if at >= 0 && at < len(m.side) && !m.side[at].same(m.sel) {
				m.open(m.side[at])
			}
		} else {
			m.msg = "only a project is pinned here"
		}
	case "u":
		m.sideReplay(&m.undo, &m.redo, "undo")
	case "ctrl+r":
		m.sideReplay(&m.redo, &m.undo, "redo")
	case "j", "down":
		m.sideStep(1)
	case "k", "up":
		m.sideStep(-1)
	case "ctrl+d":
		m.sideStep(max(page/2, 1))
	case "ctrl+u":
		m.sideStep(-max(page/2, 1))
	case "ctrl+f", "pgdown":
		m.sideStep(page)
	case "ctrl+b", "pgup":
		m.sideStep(-page)
	case "G", "end":
		m.sideStep(len(m.side))
	case "home":
		m.sideStep(-len(m.side))
	case "g":
		if g {
			m.sideStep(-len(m.side))
		} else {
			m.prefix = "g"
		}
	case "s":
		if g {
			m.goStart()
		}
	case "z":
		m.prefix = "z"
	case "ctrl+e":
		m.sideNudge(1)
	case "ctrl+y":
		m.sideNudge(-1)
	case "tab", "enter", "esc", "l", "right":
		m.leaveSidebar()
	case ":":
		m.leaveSidebar()
		m.ask = &prompt{kind: askCommand}
	case "f":
		m.ask = &prompt{kind: askJump}
	case "F":
		m.ask = &prompt{kind: askFilters}
	case "a":
		m.ask = &prompt{kind: askCapture}
	}
}

func (m *Model) normalKey(k string) {
	if k == "esc" && (m.count > 0 || m.operator != "") {
		m.endSweep()
		m.count, m.prefix, m.operator, m.opCount = 0, "", "", 0
		return
	}
	if m.operator == "c" {
		m.operator, m.opCount, m.count = "", 0, 0
		if k == "c" {
			m.normalAct("cc", 0)
		}
		return
	}
	if m.prefix == "" && len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		// Saturate rather than overflow; every consumer stops at its boundary.
		digit, limit := int(k[0]-'0'), int(^uint(0)>>1)
		if m.count > (limit-digit)/10 {
			m.count = limit
		} else {
			m.count = m.count*10 + digit
		}
		return
	}
	if m.operator != "" {
		m.operatorKey(k)
		return
	}
	if k == "esc" && m.sweep != "" {
		m.prefix = ""
	}
	if m.prefix != "" {
		k, m.prefix = m.prefix+k, ""
	} else if (k == ">" || k == "<") && len(m.picked) > 0 {
		// On a selection the shift needs no second key, as in Vim's visual
		// mode, so pressing it again shifts the rows one more level.
		m.endSweep()
		count := m.count
		m.count = 0
		m.operate(k, k, count)
		return
	} else if k == "d" || k == "y" || k == "c" || k == ">" || k == "<" {
		m.endSweep()
		m.operator, m.opCount, m.count = k, m.count, 0
		if k == "c" {
			m.opCount = 0
		}
		return
	} else if k == "g" || k == "z" {
		m.prefix = k
		return
	}
	if k == "V" {
		m.count = 0
		if m.sweep != "" {
			m.endSweep()
		} else {
			m.startSweep()
		}
		return
	}
	if (k == "k" || k == "up") && m.cursor == 0 && m.count == 0 && m.sweep == "" && m.bodyRow() != "" {
		// Above the first row is the body of the row the pane opens.
		if len(m.picked) > 0 {
			m.msg = keysIn("a selection stays among the rows: `Esc` clears it, then `k` reaches the body")
			return
		}
		m.enterBody()
		return
	}
	if k == "o" && m.sweep != "" {
		// While sweeping, o swaps the anchor and the cursor, as in Vim, so
		// the other end can be moved.
		m.count = 0
		if i := slices.IndexFunc(m.vis, func(v visRow) bool { return v.id == m.sweep }); i >= 0 {
			m.sweep, m.cursor = m.current(), i
		}
		return
	}
	if isMotion(k) {
		defer m.updateSweep()
	} else if k != "zz" && k != "zt" && k != "zb" && k != "ctrl+e" && k != "ctrl+y" {
		// Placing the row in the pane changes nothing a sweep reads.
		m.endSweep()
	}
	count := m.count
	m.count = 0
	m.act(k, count)
}

// act runs a completed key with its count. A key that changed rows is what
// the dot key repeats next.
func (m *Model) act(k string, count int) {
	tree, gen := m.tree, m.tree.Gen()
	defer func() {
		switch k {
		case "x", "!", "^", "t", "J", "K", "p", "P", "gp", "gP", "ctrl+a", "ctrl+x":
			if m.tree == tree && m.tree.Gen() != gen {
				m.repeat = repeatAct{key: k, count: count}
			}
		}
	}()
	if count > 0 {
		switch k {
		case "x", "!", "^", "t", "m", "L", ".", "#", "@", "$", "*", "-", "~", "v", "zc", "zo":
			if len(m.picked) > 0 {
				m.msg = keysIn("a count cannot act on a selection: act without one, or `Esc` clears the selection")
				return
			}
		}
		switch k {
		case "J", "K":
			m.undoGroup = []outline.Op{}
			for range count {
				before := len(m.undoGroup)
				m.normalAct(k, 0)
				if len(m.undoGroup) == before {
					break
				}
			}
			if len(m.undoGroup) > 0 {
				m.undo = append(m.undo, m.undoGroup)
				m.keepHistory()
			}
			m.undoGroup = nil
			return
		case "u", "ctrl+r":
			steps := 0
			for range count {
				before := len(m.undo)
				if k == "ctrl+r" {
					before = len(m.redo)
				}
				m.normalAct(k, 0)
				after := len(m.undo)
				if k == "ctrl+r" {
					after = len(m.redo)
				}
				if after == before {
					break
				}
				steps++
			}
			if steps > 1 {
				verb := "undo"
				if k == "ctrl+r" {
					verb = "redo"
				}
				m.msg = fmt.Sprintf("%s: %d steps", verb, steps)
			}
			return
		case "v":
			for range min(count, len(m.vis)-m.cursor) {
				m.normalAct(k, 0)
			}
			return
		}
	}
	m.normalAct(k, count)
}

// isMotion names the keys motionTarget reads.
func isMotion(k string) bool {
	switch k {
	case "j", "k", "down", "up", "gg", "G", "home", "end", "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup",
		"}", "{", ")", "(", "H", "]", "[", "n", "N", "zj", "zk":
		return true
	}
	return false
}

// sibling is the shown row at i's depth next in that direction, before any
// shallower row; i itself when there is none.
func (m *Model) sibling(i, step int) int {
	for j := i + step; j >= 0 && j < len(m.vis) && m.vis[j].depth >= m.vis[i].depth; j += step {
		if m.vis[j].depth == m.vis[i].depth {
			return j
		}
	}
	return i
}

// finder reads a row against the filter on screen, else the one last kept
// or dropped, for n and N. It is nil when there is none.
func (m *Model) finder() func(id string) bool {
	if m.at.query != "" {
		return func(id string) bool { return m.at.matched[id] }
	}
	today := m.today()
	q := m.query(m.find, m.findHere, today)
	terms := q.terms
	if len(terms) == 0 {
		return nil
	}
	m.scan() // computed filter words read the scan's answers
	hasAbove := slices.ContainsFunc(terms, func(t term) bool { return t.above })
	above := make([]int, len(terms))
	under := m.underSets(terms, today)
	return func(id string) bool {
		r := m.tree.Row(id)
		clear(above)
		for p := r.Parent; hasAbove && p != ""; {
			pr := m.tree.Row(p)
			l := sigil.FromFields(pr.Fields)
			for i, t := range terms {
				if t.above && above[i] == 0 && m.holdsAny(pr, l, t, today) {
					above[i] = 1
				}
			}
			p = pr.Parent
		}
		return m.matches(r, q, today, above, under)
	}
}

// motionTarget reads only the visible rows; operators use it without moving.
func (m *Model) motionTarget(k string, count int) (int, bool) {
	target := m.cursor
	if len(m.vis) == 0 {
		return target, isMotion(k)
	}
	step := 1
	switch k {
	case "{", "(", "[", "N", "zk":
		step = -1
	}
	switch k {
	case "}", "{":
		// The next or previous sibling, passing over what is under each.
		for range max(count, 1) {
			next := m.sibling(target, step)
			if next == target {
				break
			}
			target = next
		}
	case ")", "(":
		for next := m.sibling(target, step); next != target; next = m.sibling(target, step) {
			target = next
		}
	case "H":
		// The parent, without folding anything; a count climbs that many.
		for range max(count, 1) {
			up := target - 1
			for up >= 0 && m.vis[up].depth >= m.vis[target].depth {
				up--
			}
			if up < 0 {
				break
			}
			target = up
		}
	case "]", "[", "n", "N", "zj", "zk":
		hit := func(id string) bool { return strings.HasSuffix(m.tree.Row(id).Text(), ":") }
		if k == "zj" || k == "zk" {
			// The next or previous row with rows under it, folded or open.
			hit = func(id string) bool { return len(m.tree.Children(id)) > 0 }
		}
		if k == "n" || k == "N" {
			if hit = m.finder(); hit == nil {
				m.msg = keysIn("nothing to find: keep a filter with `/` and `Enter` first")
				return target, true
			}
		}
		left := max(count, 1)
		for i := target + step; i >= 0 && i < len(m.vis) && left > 0; i += step {
			if hit(m.vis[i].id) {
				target, left = i, left-1
			}
		}
		if target == m.cursor && (k == "n" || k == "N") {
			m.msg = "no match further on"
		}
	case "gg", "home", "G", "end":
		// A count names the shown row to go to, counted from 1 as :numbers
		// draws the cursor's; without one they go to the first and last.
		switch {
		case count > 0:
			target = min(count, len(m.vis)) - 1
		case k == "gg" || k == "home":
			target = 0
		default:
			target = len(m.vis) - 1
		}
		target = max(target, 0)
	case "j", "down":
		target += min(max(count, 1), max(len(m.vis)-1-target, 0))
	case "k", "up":
		target -= min(max(count, 1), target)
	case "ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b", "pgdown", "pgup":
		_, height := m.size()
		step := max(height-2, 1)
		if k == "ctrl+d" || k == "ctrl+u" {
			step = max(step/2, 1)
		}
		step *= min(max(count, 1), len(m.vis)/step+1)
		if k == "ctrl+u" || k == "ctrl+b" || k == "pgup" {
			target -= min(step, target)
		} else {
			target += min(step, max(len(m.vis)-1-target, 0))
		}
	default:
		return target, false
	}
	return target, true
}

func (m *Model) operatorKey(k string) {
	if m.prefix != "" {
		k, m.prefix = m.prefix+k, ""
	} else if k == "g" || k == "z" || k == "i" {
		// g and z begin a motion, i a row object: ic and is.
		m.prefix = k
		return
	}
	op, count := m.operator, 0
	if m.opCount > 0 || m.count > 0 {
		a, b, limit := max(m.opCount, 1), max(m.count, 1), int(^uint(0)>>1)
		count = limit
		if a <= limit/b {
			count = a * b
		}
	}
	m.operator, m.opCount, m.count = "", 0, 0
	m.operate(op, k, count)
}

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
		m.pick(ids)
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

// foldOrParent is h: it folds the row or steps to its parent, and in a flat
// view opens the row where it lives.
func (m *Model) foldOrParent(cur string) {
	if m.at.list != "" || (m.at.query != "" && m.at.flat) {
		if !m.single() {
			return
		}
		m.leave()
		m.zoom = append(m.zoom, m.at)
		m.at = place{root: m.tree.Row(cur).Parent, returnRow: cur}
		if m.hiddenRow(cur) {
			m.at.kept = map[string]bool{cur: true}
		}
		m.arrive()
		m.seek(cur)
	} else if m.at.query != "" && len(m.tree.Children(cur)) > 0 && !m.isFolded(cur) {
		m.applyFolds(map[string]bool{cur: true})
	} else if m.at.query != "" {
		// Folded or with nothing under it, h steps to the parent shown.
		for i := m.cursor - 1; i >= 0; i-- {
			if m.vis[i].depth < m.vis[m.cursor].depth {
				m.cursor = i
				break
			}
		}
	} else if len(m.tree.Children(cur)) > 0 && !m.folded[cur] {
		m.setFold(cur, true)
		m.rebuild()
	} else if p := m.tree.Row(cur).Parent; p != m.at.root {
		m.seek(p)
	}
}

// unfoldOrChild is l: it unfolds the row or steps to its first child.
func (m *Model) unfoldOrChild(cur string) {
	if m.at.list != "" || (m.at.query != "" && m.at.flat) {
		return
	} else if m.at.query != "" && m.isFolded(cur) {
		m.applyFolds(map[string]bool{cur: false})
	} else if m.at.query != "" {
		if next := m.cursor + 1; next < len(m.vis) && m.vis[next].depth > m.vis[m.cursor].depth {
			m.cursor = next
		}
	} else if m.folded[cur] {
		m.setFold(cur, false)
		m.rebuild()
	} else if kids := m.tree.Children(cur); len(kids) > 0 {
		m.seek(kids[0])
	}
}

// toggleDone is x: done and back. Any other state is stamped, since it is
// rarer.
func (m *Model) toggleDone(ids []string) {
	var tasks []string
	done := true
	for _, id := range ids {
		if state := m.tree.Row(id).Fields[sigil.FieldState]; state != "" {
			tasks = append(tasks, id)
			done = done && state == sigil.Done
		}
	}
	if len(tasks) == 0 {
		m.msg = keysIn("a note has no state: stamp it with `$open`")
		return
	}
	to := sigil.Done
	if done {
		to = sigil.Open
	}
	var ops []outline.Op
	for _, id := range tasks {
		ops = append(ops, m.setFields(id, map[string]string{sigil.FieldState: to})...)
	}
	if len(ops) > 0 {
		m.do(ops...)
	}
}

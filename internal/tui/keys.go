package tui

import (
	"fmt"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strings"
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
	case "S":
		if g {
			m.nextStart(1)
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
		case "x", "!", "^", "t", "gw", "gm", "J", "K", "p", "P", "gp", "gP", "ctrl+a", "ctrl+x":
			if m.tree == tree && m.tree.Gen() != gen {
				m.repeat = repeatAct{key: k, count: count}
			}
		}
	}()
	if count > 0 {
		switch k {
		case "x", "!", "^", "t", "gw", "gm", "m", "L", ".", "#", "@", "$", "*", "-", "~", "v", "zc", "zo":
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

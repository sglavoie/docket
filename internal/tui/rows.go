package tui

import (
	"fmt"
	"strconv"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// bumpDays moves the day each row already has, by a count of days: its
// deadline, else its start. It is one undo step.
func (m *Model) bumpDays(rows []string, later bool, count int) {
	n, sign := max(count, 1), "++"
	if !later {
		sign = "--"
	}
	var ops []outline.Op
	for _, id := range rows {
		r := m.tree.Row(id)
		if !m.live(id) {
			continue
		}
		at := "@"
		if r.Fields[sigil.FieldDue] == "" {
			if r.Fields[sigil.FieldStart] == "" {
				continue
			}
			at = "@@"
		}
		c, _ := parseStamp(at+sign+strconv.Itoa(n)+"d", m.today())
		ops = append(ops, m.stampOps(id, c)...)
	}
	if len(ops) == 0 {
		m.msg = keysIn("no day to move: `@` sets a deadline, `@@` a start")
		return
	}
	cur := m.current()
	if m.do(ops...) {
		m.rebuild()
		m.seek(cur)
		way := "later"
		if !later {
			way = "earlier"
		}
		days := "1 day"
		if n > 1 {
			days = fmt.Sprintf("%d days", n)
		}
		m.msg = "moved " + days + " " + way
	}
}

func (m *Model) indentOp(id string) (outline.Op, bool) {
	prev := m.prevSibling(id)
	if prev == "" {
		m.msg = "no row above to indent under"
		return outline.Op{}, false
	}
	return outline.Op{Kind: outline.Move, Row: id, Parent: prev, Pos: m.tree.PosLast(prev, m.pinned(id))}, true
}

func (m *Model) outdentOp(id string) (outline.Op, bool) {
	r := m.tree.Row(id)
	if r.Parent == m.at.root {
		m.msg = "already at the top level"
		return outline.Op{}, false
	}
	p := m.tree.Row(r.Parent)
	return outline.Op{Kind: outline.Move, Row: id, Parent: p.Parent, Pos: m.tree.PosAfter(p.Parent, p.ID, m.pinned(id))}, true
}

func (m *Model) pinned(id string) bool { return m.tree.Row(id).Pinned() }

// placeOps moves rows under parent to land directly after the sibling named,
// or first when it is "", keeping their order. Each keeps its pin, so it
// lands as near there as its group allows; the rows themselves are passed
// over as neighbours.
func (m *Model) placeOps(rows []string, parent, after string) []outline.Op {
	moving := make(map[string]bool, len(rows))
	for _, id := range rows {
		moving[id] = true
	}
	gaps := map[bool]*[2]string{}
	var ops []outline.Op
	for _, id := range rows {
		g := m.pinned(id)
		gap := gaps[g]
		if gap == nil {
			left, right := m.tree.Gap(parent, after, g, moving)
			gap = &[2]string{left, right}
			gaps[g] = gap
		}
		gap[0] = outline.Between(gap[0], gap[1])
		ops = append(ops, outline.Op{Kind: outline.Move, Row: id, Parent: parent, Pos: gap[0]})
	}
	return ops
}

// appendOps moves rows to be the last children of parent, in order, each
// after the last of its own group.
func (m *Model) appendOps(rows []string, parent string) []outline.Op {
	last := map[bool]string{}
	var ops []outline.Op
	for _, id := range rows {
		g := m.pinned(id)
		pos, ok := last[g]
		if ok {
			pos = outline.Between(pos, "")
		} else {
			pos = m.tree.PosLast(parent, g)
		}
		last[g] = pos
		ops = append(ops, outline.Op{Kind: outline.Move, Row: id, Parent: parent, Pos: pos})
	}
	return ops
}

// pinWall says why a row cannot be reordered past next: pinned rows stay
// above the rest. It is empty when the two are in one group.
func (m *Model) pinWall(rows []string, next string) string {
	for _, id := range rows {
		if m.pinned(id) != m.pinned(next) {
			if m.pinned(id) {
				return keysIn("pinned rows stay above the rest: `^` unpins it")
			}
			return keysIn("pinned rows stay above the rest: `^` pins it")
		}
	}
	return ""
}

// shift indents or outdents id, inside the open edit when there is one.
func (m *Model) shift(id string, indent bool) {
	if m.flat() {
		return
	}
	op, ok := m.outdentOp(id)
	if indent {
		op, ok = m.indentOp(id)
	}
	if !ok {
		return
	}
	if m.edit != nil {
		inv, err := m.apply([]outline.Op{op})
		if err != nil {
			m.msg = err.Error()
			return
		}
		m.edit.ops = append(m.edit.ops, op)
		m.edit.inv = append(inv, m.edit.inv...)
	} else if !m.do(op) {
		return
	}
	if indent {
		m.setFold(op.Parent, false)
	}
	m.rebuild()
	m.seek(id)
}

// selectedRoots drops descendants of selected rows, preserving acting order.
func (m *Model) selectedRoots(ids []string) []string {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	var roots []string
	for _, id := range ids {
		p := m.tree.Row(id).Parent
		for p != "" && !selected[p] {
			p = m.tree.Row(p).Parent
		}
		if p == "" {
			roots = append(roots, id)
		}
	}
	return roots
}

// selectedBlock requires adjacent siblings and orders them by the tree.
// Folds can hide selections, so acting order need not be sibling order.
func (m *Model) selectedBlock(ids []string) []string {
	roots := m.selectedRoots(ids)
	selected := make(map[string]bool, len(roots))
	for _, id := range roots {
		selected[id] = true
	}
	if len(roots) == 0 {
		return nil
	}
	parent := m.tree.Row(roots[0]).Parent
	for _, id := range roots {
		if m.tree.Row(id).Parent != parent {
			m.msg = "select rows that sit together to move them"
			return nil
		}
	}
	var block []string
	for _, id := range m.tree.Children(parent) {
		if selected[id] {
			block = append(block, id)
		} else if len(block) > 0 {
			break
		}
	}
	if len(block) != len(roots) {
		m.msg = "select rows that sit together to move them"
		return nil
	}
	return block
}

func (m *Model) moveBlock(ids []string, key string) {
	if m.flat() {
		return
	}
	block := m.selectedBlock(ids)
	if len(block) == 0 {
		return
	}
	first, last := block[0], block[len(block)-1]
	parent := m.tree.Row(first).Parent
	var ops []outline.Op
	switch key {
	case ">", "<":
		op, ok := m.outdentOp(first)
		if key == ">" {
			op, ok = m.indentOp(first)
		}
		if !ok {
			return
		}
		parent = op.Parent
		if key == ">" {
			ops = m.appendOps(block, parent)
		} else {
			ops = m.placeOps(block, parent, m.tree.Row(first).Parent)
		}
	case "J":
		next := m.tree.NextSibling(last)
		if next == "" {
			return
		}
		if wall := m.pinWall(block, next); wall != "" {
			m.msg = wall
			return
		}
		ops = m.placeOps(block, parent, next)
	case "K":
		prev := m.prevSibling(first)
		if prev == "" {
			return
		}
		if wall := m.pinWall(block, prev); wall != "" {
			m.msg = wall
			return
		}
		ops = m.placeOps(block, parent, m.tree.PrevSibling(prev))
	}
	cur := m.current()
	if m.do(ops...) {
		if key == ">" {
			m.setFold(parent, false)
		}
		m.rebuild()
		m.seek(cur)
	}
}

func (m *Model) reorder(id string, down bool) {
	if m.flat() {
		return
	}
	r := m.tree.Row(id)
	var pos string
	if down {
		next := m.tree.NextSibling(id)
		if next == "" {
			m.msg = keysIn("already the last of its siblings: `>>` or `m` moves it elsewhere")
			return
		}
		if wall := m.pinWall([]string{id}, next); wall != "" {
			m.msg = wall
			return
		}
		pos = m.tree.PosAfter(r.Parent, next, r.Pinned())
	} else {
		prev := m.prevSibling(id)
		if prev == "" {
			m.msg = keysIn("already the first of its siblings: `<<` or `m` moves it elsewhere")
			return
		}
		if wall := m.pinWall([]string{id}, prev); wall != "" {
			m.msg = wall
			return
		}
		pos = m.tree.PosBefore(r.Parent, prev, r.Pinned())
	}
	if m.do(outline.Op{Kind: outline.Move, Row: id, Parent: r.Parent, Pos: pos}) {
		m.rebuild()
		m.seek(id)
	}
}

// newRow opens a blank row for typing: above the cursor, as the first child
// of an open parent, or else directly below.
func (m *Model) newRow(above bool) {
	m.newRowAt(above, m.current())
}

// openSpot is where o opens a row below cur: as the first child of an open
// parent, else directly after it, and with no row last in the place. The row
// goes under parent, after the sibling named, or first when it is "".
func (m *Model) openSpot(cur string) (parent, after string) {
	switch {
	case cur == "":
		kids := m.tree.Children(m.at.root)
		if len(kids) == 0 {
			return m.at.root, ""
		}
		return m.at.root, kids[len(kids)-1]
	case len(m.tree.Children(cur)) > 0 && !m.folded[cur]:
		return cur, ""
	default:
		return m.tree.Row(cur).Parent, cur
	}
}

// moveHere moves the selected roots to where o would open a row, in screen
// order, as one undo step. The cursor stays on its row.
func (m *Model) moveHere(ids []string) {
	cur := m.current()
	roots := m.selectedRoots(ids)
	moving := make(map[string]bool, len(roots))
	for _, id := range roots {
		moving[id] = true
	}
	parent, after := m.openSpot(cur)
	var live []string
	for _, id := range roots {
		if m.live(id) {
			live = append(live, id)
		}
	}
	ops := m.placeOps(live, parent, after)
	if len(ops) > 0 && m.do(ops...) {
		m.rebuild()
		m.seek(cur)
		m.msg = "moved here"
	}
}

func (m *Model) newRowAt(above bool, cur string) {
	if m.at.list != "" && m.at.query == "" {
		m.msg = keysIn("add rows inside a project, or press `a` for the Inbox")
		return
	}
	if m.flat() {
		return
	}
	// The new row takes the pin of the sibling it opens beside, so it is
	// drawn where it was opened.
	var parent, pos string
	var pin bool
	if above && cur != "" {
		parent = m.tree.Row(cur).Parent
		pin = m.pinned(cur)
		pos = m.tree.PosBefore(parent, cur, pin)
	} else {
		var after string
		parent, after = m.openSpot(cur)
		if after != "" {
			pin = m.pinned(after)
		} else if kids := m.tree.Children(parent); len(kids) > 0 {
			pin = m.pinned(kids[0])
		}
		pos = m.tree.PosAfter(parent, after, pin)
	}
	ops := []outline.Op{{Kind: outline.Insert, Row: m.newID(), Parent: parent, Pos: pos}}
	if pin {
		ops = append(ops, outline.Op{Kind: outline.Set, Row: ops[0].Row, Field: sigil.FieldPin, Value: "1"})
	}
	op := ops[0]
	inv, err := m.apply(ops)
	if err != nil {
		m.msg = err.Error()
		return
	}
	m.rebuild()
	m.seek(op.Row)
	m.edit = &editor{row: op.Row, fresh: true, back: cur, ops: ops, inv: inv}
	m.edit.mark("o")
	if above {
		m.edit.mark("O")
	}
}

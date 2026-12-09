package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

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

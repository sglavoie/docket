package tui

func (m *Model) setFold(id string, folded bool) {
	if m.folded[id] == folded {
		return
	}
	if folded {
		m.folded[id] = true
	} else {
		delete(m.folded, id)
	}
	if err := m.backend.SetFold(id, folded); err != nil {
		m.msg = "not saved: " + err.Error()
	}
}

// foldOutline folds or opens every row with children under the pane's root,
// as zM and zR do, saving all local view state together.
func (m *Model) foldOutline(fold bool) {
	if m.noFolds() {
		return
	}
	changes := map[string]bool{}
	var walk func(string)
	walk = func(parent string) {
		for _, id := range m.tree.Children(parent) {
			if hiddenTop(id) {
				continue
			}
			if len(m.tree.Children(id)) > 0 {
				if m.isFolded(id) != fold {
					changes[id] = fold
				}
				walk(id)
			}
		}
	}
	walk(m.at.root)
	m.applyFolds(changes)
}

// foldBranches folds or unfolds rows all the way down: each row given and
// every row under it that has rows of its own.
func (m *Model) foldBranches(ids []string, fold bool) {
	if m.noFolds() {
		return
	}
	changes := map[string]bool{}
	parents := 0
	var walk func(id string)
	walk = func(id string) {
		kids := m.tree.Children(id)
		if len(kids) == 0 {
			return
		}
		parents++
		if m.isFolded(id) != fold {
			changes[id] = fold
		}
		for _, kid := range kids {
			walk(kid)
		}
	}
	for _, id := range ids {
		walk(id)
	}
	if parents == 0 {
		m.msg = "no rows under this one"
	}
	m.applyFolds(changes)
}

// foldStep folds or opens one level of the pane at a time, as Vim's zm and
// zr: zm folds the deepest open rows shown, zr opens the shallowest folded
// ones. A count takes that many levels.
func (m *Model) foldStep(fold bool, count int) {
	if m.noFolds() {
		return
	}
	for step := range max(count, 1) {
		level, changes := -1, map[string]bool{}
		for i, v := range m.vis {
			var takes bool
			if fold {
				takes = i+1 < len(m.vis) && m.vis[i+1].depth > v.depth
			} else {
				takes = m.isFolded(v.id) && len(m.tree.Children(v.id)) > 0
			}
			if !takes || (level >= 0 && (fold && v.depth < level || !fold && v.depth > level)) {
				continue
			}
			if v.depth != level {
				level, changes = v.depth, map[string]bool{}
			}
			changes[v.id] = fold
		}
		if len(changes) == 0 {
			if step == 0 && fold {
				m.msg = keysIn("every row here is folded: `zr` opens a level, `zR` all")
			} else if step == 0 {
				m.msg = keysIn("nothing is folded here: `zm` folds a level, `zM` all")
			}
			return
		}
		m.applyFolds(changes)
	}
}

// noFolds refuses a fold where rows do not stand in their tree: a list or a
// flat filter.
func (m *Model) noFolds() bool {
	switch {
	case m.at.list != "":
		m.msg = "nothing to fold in a list"
	case m.at.query != "" && m.at.flat:
		m.msg = "nothing to fold in a flat filter"
	default:
		return false
	}
	return true
}

// applyFolds saves a set of fold changes together and shows them, leaving
// the cursor on its row or on the nearest row above it still shown. In a
// filter the folds are the filter's own, held with it and never saved.
func (m *Model) applyFolds(changes map[string]bool) {
	if len(changes) == 0 {
		return
	}
	folds := m.folded
	if m.at.query != "" {
		if m.at.folds == nil {
			m.at.folds = map[string]bool{}
		}
		m.at.foldsFor, folds = m.at.query, m.at.folds
	} else if err := m.backend.SetFolds(changes); err != nil {
		m.msg = "not saved, nothing changed: " + err.Error()
		return
	}
	cur := m.current()
	for id, folded := range changes {
		if folded {
			folds[id] = true
		} else {
			delete(folds, id)
		}
	}
	m.rebuild()
	visible := make(map[string]int, len(m.vis))
	for i, row := range m.vis {
		visible[row.id] = i
	}
	for cur != "" && cur != m.at.root {
		if i, ok := visible[cur]; ok {
			m.cursor = i
			break
		}
		cur = m.tree.Row(cur).Parent
	}
}

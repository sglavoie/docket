package tui

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// sortRows reorders siblings once, leaving their descendants attached.
func (m *Model) sortRows(keys []string) {
	for i, key := range keys {
		if key == "@" || key == "!" || key == "$" || key == "~" || key == "~~" {
			continue
		}
		if name, ok := sigil.ParseTag(strings.TrimPrefix(key, "#")); ok && key[0] == '#' && !strings.Contains(name, "=") {
			keys[i] = "#" + name
			continue
		}
		m.msg = "unknown sort key: " + key + ": the keys are @ ! $ ~ ~~ #tag, or none for text"
		return
	}
	if m.flat() {
		return
	}
	cur := m.current()
	var block []string
	if len(m.picked) > 0 {
		block = m.selectedBlock(m.acting())
		if len(block) == 0 {
			return
		}
	} else if cur != "" {
		for _, id := range m.tree.Children(m.tree.Row(cur).Parent) {
			if !hiddenTop(id) {
				block = append(block, id)
			}
		}
	}
	if len(block) == 0 {
		m.msg = "nothing to sort"
		return
	}
	states := []string{sigil.Doing, sigil.Open, sigil.Waiting, "", sigil.Parked, sigil.Done, sigil.Canceled}
	ordered := slices.Clone(block)
	slices.SortStableFunc(ordered, func(a, b string) int {
		x, y := m.tree.Row(a).Fields, m.tree.Row(b).Fields
		// Each group is sorted on its own: pinned rows stay first.
		if xp, yp := m.pinned(a), m.pinned(b); xp != yp {
			if xp {
				return -1
			}
			return 1
		}
		if len(keys) == 0 {
			return strings.Compare(strings.ToLower(x[sigil.FieldText]), strings.ToLower(y[sigil.FieldText]))
		}
		for _, key := range keys {
			var order int
			switch key {
			case "@":
				xd, yd := x[sigil.FieldDue], y[sigil.FieldDue]
				switch {
				case xd == yd:
				case xd == "":
					order = 1
				case yd == "":
					order = -1
				default:
					order = strings.Compare(xd, yd)
				}
			case "!":
				xf, yf := x[sigil.FieldFlag] != "", y[sigil.FieldFlag] != ""
				if xf != yf {
					order = 1
					if xf {
						order = -1
					}
				}
			case "$":
				order = cmp.Compare(slices.Index(states, x[sigil.FieldState]), slices.Index(states, y[sigil.FieldState]))
			case "~":
				order = cmp.Compare(m.changedAt(b), m.changedAt(a))
			case "~~":
				order = cmp.Compare(m.tree.Row(b).Edited, m.tree.Row(a).Edited)
			default:
				order = byTagValue(x[sigil.FieldTags], y[sigil.FieldTags], key[1:])
			}
			if order != 0 {
				return order
			}
		}
		return 0
	})
	if slices.Equal(block, ordered) {
		m.msg = "already in order"
		return
	}
	parent := m.tree.Row(block[0]).Parent
	ops := m.placeOps(ordered, parent, m.tree.PrevSibling(block[0]))
	if m.do(ops...) {
		m.rebuild()
		m.seek(cur)
		m.msg = "sorted " + rowCount(len(block))
	}
}

// byTagValue orders two rows by the value a tag carries, lowest first, as
// numbers when both are and else as text: a row with the tag and no value
// follows those with one, and a row without the tag comes last.
func byTagValue(x, y, name string) int {
	rank := func(tags string) (int, string) {
		for _, tag := range strings.Fields(tags) {
			if sigil.TagName(tag) == name {
				if v := sigil.TagValue(tag); v != "" {
					return 0, v
				}
				return 1, ""
			}
		}
		return 2, ""
	}
	rx, vx := rank(x)
	ry, vy := rank(y)
	if rx != ry || rx != 0 {
		return cmp.Compare(rx, ry)
	}
	return compareValues(vx, vy)
}

// command runs a line typed after a colon.
func (m *Model) command(line string) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return
	}
	if old, new, ok := readSwap(line); ok {
		if old == "" {
			m.msg = keysIn("write it as `s/old/new`: every old in the rows' text becomes new")
			return
		}
		m.swapText(m.acting(), old, new)
		return
	}
	name := commandName(words[0])
	words[0] = name + words[0][len(name):]
	if uses, _ := commandMatches(line); len(words) == 1 && len(uses) == 1 {
		// A name the line has narrowed to one command is that command.
		words[0] = commandName(uses[0])
	}
	switch words[0] {
	case "help", "h":
		m.openHelp()
	case "tutor":
		m.tutor()
	case "q", "quit":
		m.quit = true
	case "sort":
		m.sortRows(words[1:])
	case "export":
		m.export(strings.Join(words[1:], " "))
	case "import":
		m.importFile(strings.Join(words[1:], " "))
	case "backup":
		m.backupCommand(strings.Join(words[1:], " "))
	case "sync":
		dir := strings.Join(words[1:], " ")
		switch {
		case dir == "off":
			m.syncDir, m.syncNote, m.syncFailed = "", "", false
			m.msg = "sync is off"
		case dir != "":
			var bad string
			if dir, bad = folderArg(dir); bad != "" {
				m.msg = "sync failed: " + bad
				return
			}
			if inside(dir, m.backupDir) {
				m.msg = "sync failed: " + tilde(dir) + " shares the backup copies' folder, and the database never goes in a sync folder"
				return
			}
			m.syncDir = dir
		case m.syncDir == "":
			m.msg = keysIn("name a folder the machines share: `sync ~/folder`")
			return
		}
		if err := m.backend.SetMeta(metaSyncDir, m.syncDir); err != nil {
			m.msg = "not saved: " + err.Error()
			return
		}
		if m.syncDir != "" {
			m.syncStart(true)
		}
	case "all":
		// The pane's rows become the selection: v picks one, this the pane.
		// A filter in context dims ancestors it did not match; they stay out.
		picked := map[string]bool{}
		for _, v := range m.vis {
			if m.at.query == "" || m.at.matched[v.id] {
				picked[v.id] = true
			}
		}
		if len(picked) == 0 {
			m.msg = "nothing to select"
			return
		}
		m.picked = picked
	case "review":
		m.open(entry{kind: kindReview})
	case "context":
		m.setContext(words[1:])
	case "e":
		if len(words) != 1 {
			m.msg = keysIn("`:e` reads the pane's rows again; it opens no file")
			return
		}
		m.reread()
	case "archive":
		m.archive()
	case "ack":
		if len(words) != 1 {
			m.msg = keysIn("`:ack` acknowledges the row or selection")
			return
		}
		m.acknowledgeUnlocks()
	case "save", "forget":
		m.keepFilter(words[0] == "save", strings.Join(words[1:], " "))
	case "numbers":
		// Each row says how many rows it is from the cursor, or stops.
		m.numbers = !m.numbers
		value, said := "", "row numbers hidden"
		if m.numbers {
			value, said = "1", "row numbers shown: each is a count from the cursor"
		}
		if err := m.backend.SetMeta(metaNumbers, value); err != nil {
			said = "not saved: " + err.Error()
		}
		m.msg = said
	case "closed":
		// Outlines leave done and canceled rows out, or show them again.
		m.hideClosed = !m.hideClosed
		value, said := "", "closed rows shown"
		if m.hideClosed {
			value, said = "1", "closed rows hidden"
		}
		if err := m.backend.SetMeta(metaHideClosed, value); err != nil {
			said = "not saved: " + err.Error()
		}
		m.vis, m.at.kept = nil, nil
		m.msg = said
	default:
		if hint, ok := strayCommands[words[0]]; ok && len(words) == 1 {
			m.msg = hint
			return
		}
		var uses []string
		for _, c := range commandUses {
			uses = append(uses, c.use)
		}
		m.msg = "no command " + words[0] + ": " + strings.Join(uses, ", ")
	}
}

// reread reads the place's rows again where it stands, as leaving and
// coming back would, but keeps the cursor, the folds and the selection:
// a list or a filter takes in what changed since it was opened, and a
// closed row held in an outline goes. The cursor stays on its row when
// that row is still shown, or else on the nearest one after it.
func (m *Model) reread() {
	if m.at.list == "" && m.at.query == "" && len(m.at.kept) == 0 {
		m.msg = "nothing held here: an outline is read as it changes"
		return
	}
	old := make([]string, 0, len(m.vis))
	for _, v := range m.vis {
		old = append(old, v.id)
	}
	at := m.cursor
	m.scan()
	switch m.at.list {
	case "":
	case kindUnlocked:
		m.at.unlockScan = scanKey{} // rebuild reads the list again
	default:
		m.at.rows = slices.Clone(m.lists[m.at.list])
		if m.at.list == kindToday {
			m.at.carried = maps.Clone(m.missed)
			m.at.sunk = m.closedOf(m.at.rows)
			m.at.nextToday = ""
		}
	}
	m.at.kept = nil
	if m.at.query != "" {
		m.refilter()
	}
	m.vis = nil
	m.rebuild()
	shown := map[string]bool{}
	for _, v := range m.vis {
		shown[v.id] = true
	}
	m.cursor = 0
	for i := range len(old) {
		// The cursor's row and those after it, then those above it.
		j := at + i
		if j >= len(old) {
			j = len(old) - 1 - i
		}
		if j >= 0 && shown[old[j]] {
			m.seek(old[j])
			break
		}
	}
	for id := range m.picked {
		if !shown[id] {
			delete(m.picked, id)
		}
	}
	gone, came := 0, len(shown)
	for _, id := range old {
		if shown[id] {
			came--
		} else {
			gone++
		}
	}
	m.msg = "read again"
	if gone == 0 && came == 0 {
		m.msg += ": nothing changed"
		return
	}
	if gone > 0 {
		m.msg += fmt.Sprintf(" · %d gone", gone)
	}
	if came > 0 {
		m.msg += fmt.Sprintf(" · %d new", came)
	}
}

// readSwap reads s/old/new, where the mark after the s may be any character
// that is not a letter, a digit or a blank. A last mark may close the line,
// which is how new ends in a blank. old is empty when the line is not whole.
func readSwap(line string) (old, new string, ok bool) {
	r := []rune(line)
	if len(r) < 2 || r[0] != 's' || r[1] == ' ' || r[1] == '_' || wordClass(r[1], false) == 1 {
		return "", "", false
	}
	parts := strings.Split(string(r[2:]), string(r[1]))
	if len(parts) == 3 && parts[2] == "" {
		parts = parts[:2]
	}
	if len(parts) != 2 {
		return "", "", true
	}
	return parts[0], parts[1], true
}

// swapText puts new wherever old stands in the text of the rows given, as
// one undo step. Fields are left alone: a stamp changes those.
func (m *Model) swapText(rows []string, old, new string) {
	var ops []outline.Op
	for _, id := range rows {
		if !m.live(id) {
			continue
		}
		if text := m.tree.Row(id).Text(); strings.Contains(text, old) {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: sigil.FieldText, Value: strings.ReplaceAll(text, old, new)})
		}
	}
	if len(ops) == 0 {
		m.msg = "no row here holds " + old
		return
	}
	if m.do(ops...) {
		m.repeat = repeatAct{old: old, new: new}
		m.msg = "changed " + rowCount(len(ops))
		if len(ops) == 1 {
			m.msg = "changed 1 row"
		}
	}
}

const archiveText = "Archive:"

// archive moves the closed work under the pane's root to the end of its
// project, under a heading named Archive, as one undo step. A closed row
// goes with everything under it, and stays where it is while anything under
// it is still to do.
func (m *Model) archive() {
	if m.at.list != "" || m.at.query != "" {
		m.msg = "archive works in an outline: open a project first"
		return
	}
	if m.at.root == inboxID {
		m.msg = keysIn("the Inbox has no archive: move the row to a project first (`m`)")
		return
	}
	var todo func(id string) bool
	todo = func(id string) bool {
		if l := sigil.FromFields(m.tree.Row(id).Fields); l.State != "" && !l.Closed() && l.State != sigil.Parked {
			return true
		}
		return slices.ContainsFunc(m.tree.Children(id), todo)
	}
	var ops []outline.Op
	moved := 0
	sweep := func(project, root string) {
		shelf := ""
		for _, id := range m.tree.Children(project) {
			if r := m.tree.Row(id); !r.Deleted() && r.Text() == archiveText {
				shelf = id
			}
		}
		var found []string
		var walk func(parent string)
		walk = func(parent string) {
			for _, id := range m.tree.Children(parent) {
				r := m.tree.Row(id)
				switch {
				case r.Deleted() || id == shelf:
				case sigil.FromFields(r.Fields).Closed() && !todo(id):
					found = append(found, id)
				default:
					walk(id)
				}
			}
		}
		// Zoomed inside the archive there is nothing left to shelve.
		if shelf == "" || (root != shelf && !m.tree.Contains(shelf, root)) {
			walk(root)
		}
		if len(found) == 0 {
			return
		}
		if shelf == "" {
			shelf = m.newID()
			last := m.tree.PosLast(project, false)
			if n := len(ops); n > 0 && ops[n-1].Parent == project {
				last = outline.Between(ops[n-1].Pos, "")
			}
			ops = append(ops,
				outline.Op{Kind: outline.Insert, Row: shelf, Parent: project, Pos: last},
				outline.Op{Kind: outline.Set, Row: shelf, Field: sigil.FieldText, Value: archiveText})
		}
		// A shelf made just now has no rows yet, so each group starts afresh.
		ops = append(ops, m.appendOps(found, shelf)...)
		moved += len(found)
	}
	if m.at.root == "" {
		for _, top := range m.tree.Children("") {
			if !hiddenTop(top) && !m.tree.Row(top).Deleted() {
				sweep(top, top)
			}
		}
	} else if p := m.projectOf(m.at.root); p != nil && p.ID != inboxID {
		sweep(p.ID, m.at.root)
	} else {
		m.msg = keysIn("the Inbox has no archive: move the row to a project first (`m`)")
		return
	}
	if moved == 0 {
		m.msg = "nothing closed to archive"
		return
	}
	cur := m.current()
	if m.do(ops...) {
		m.vis, m.at.kept = nil, nil
		m.rebuild()
		m.seek(cur)
		m.msg = "archived " + rowCount(moved) + " under " + archiveText
		if moved == 1 {
			m.msg = "archived 1 row under " + archiveText
		}
	}
}

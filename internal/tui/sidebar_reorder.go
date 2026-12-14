package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func (m *Model) reorderToday(id string, down bool) {
	if m.at.query != "" {
		m.flat()
		return
	}
	rows := make([]string, len(m.vis))
	positions := make([]string, len(m.vis))
	initialize := false
	for i, v := range m.vis {
		rows[i] = v.id
		positions[i] = m.tree.Row(v.id).Fields[fieldTodayPos]
		// Equal keys are possible after sync; make room before using Between.
		if positions[i] == "" || (i > 0 && positions[i] <= positions[i-1]) {
			initialize = true
		}
	}
	at := slices.Index(rows, id)
	next := at - 1
	if down {
		next = at + 1
	}
	if at < 0 || next < 0 || next >= len(rows) {
		return
	}
	// The line between the day's own rows and the carried picks holds: a
	// row is carried by the day it was picked, not by where it is put.
	if m.at.carried[rows[at]] != m.at.carried[rows[next]] {
		if m.at.carried[id] {
			m.msg = keysIn("carried picks stay below the line: `t` `t` picks it for today")
		} else {
			m.msg = keysIn("today's rows stay above the line: `J` `K` order them there")
		}
		return
	}
	// Closed rows sit below the open ones, so J and K order each part.
	if m.at.sunk[rows[at]] != m.at.sunk[rows[next]] {
		if m.at.sunk[id] {
			m.msg = keysIn("closed rows stay below the open ones: `x` reopens it")
		} else {
			m.msg = keysIn("open rows stay above the closed ones: `J` `K` order them there")
		}
		return
	}
	var ops []outline.Op
	if initialize {
		pos := ""
		for i, row := range rows {
			pos = outline.Between(pos, "")
			positions[i] = pos
			ops = append(ops, outline.Op{Kind: outline.Set, Row: row, Field: fieldTodayPos, Value: pos})
		}
	}
	var before, after string
	if down {
		before = positions[next]
		if next+1 < len(rows) {
			after = positions[next+1]
		}
	} else {
		after = positions[next]
		if next > 0 {
			before = positions[next-1]
		}
	}
	ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldTodayPos, Value: outline.Between(before, after)})
	if m.do(ops...) {
		m.rebuild()
		m.seek(id)
	}
}

// sideStep moves the sidebar selection, showing each destination as it goes.
func (m *Model) sideStep(by int) {
	at := -1
	for i, e := range m.side {
		if e.same(m.sel) {
			at = i
		}
	}
	next := max(0, min(at+by, len(m.side)-1))
	if at < 0 {
		next = 0
	}
	if next != at {
		m.open(m.side[next])
	}
}

// sideAt is where the selection sits among the entries, or -1.
func (m *Model) sideAt() int {
	for i, e := range m.side {
		if e.same(m.sel) {
			return i
		}
	}
	return -1
}

// sideKeep opens the entry now at a position whose own entry has gone, so
// the selection never rests on a project that is no longer listed.
func (m *Model) sideKeep(at int) {
	if m.sideAt() < 0 && len(m.side) > 0 {
		m.open(m.side[max(0, min(at, len(m.side)-1))])
	}
}

// sideDelete is dd on the chosen entry. A project's entry is its top-level
// row, so the row goes as it does under the cursor in Projects, as one undo
// step; any other entry is a list or a filter and says what removes it.
func (m *Model) sideDelete() {
	e := m.sel
	switch e.kind {
	case kindProject:
	case kindFilter:
		m.msg = "a saved filter is not deleted here: " + keyName(":forget "+e.id) + " drops it"
		if m.builtin(e.id) {
			m.msg = "/" + e.id + " is built in: " + keyName(":save "+e.id) + " over it puts your own in its place"
		}
		return
	default:
		m.msg = keysIn("only a project is deleted here: `Enter`, then `dd` takes rows")
		return
	}
	at := m.sideAt()
	m.takeRows("d", []string{e.id})
	if m.live(e.id) {
		return
	}
	msg := m.msg
	m.sideKeep(at)
	m.msg = msg
}

// builtin reports whether the filter by that name is a built-in one.
func (m *Model) builtin(name string) bool {
	return slices.ContainsFunc(m.filters, func(f savedFilter) bool { return f.Name == name && f.Builtin })
}

// sideTyped reports whether the chosen entry's name can be typed in, and
// says what works when it cannot. A project's name is its top-level row.
func (m *Model) sideTyped() bool {
	switch m.sel.kind {
	case kindProject:
		return true
	case kindFilter:
		m.msg = keysIn("a saved filter keeps its name: `:save` it as another, then ") + keyName(":forget "+m.sel.id)
	default:
		m.msg = keysIn("only a project is renamed here: `Enter`, then `A` or `I` types in rows")
	}
	return false
}

// sideType opens the chosen project's row for typing in its own entry, as
// the key would on that row in Projects: A and I type at the end and the
// start, and a word motion steps into the text.
func (m *Model) sideType(k string) {
	if !m.sideTyped() {
		return
	}
	id := m.sel.id
	switch k {
	case "A", "I":
		m.editRow(id)
		if k == "I" {
			m.edit.caret = 0
		}
		m.edit.mark(k)
	default:
		m.enterText(id, k, 0)
	}
	m.edit.side = true
}

// sideChange completes c on the chosen project: cc retypes its name keeping
// its fields, and c with a motion or a text object changes that much of the
// name from its start, as the same keys do inside the row.
func (m *Model) sideChange(k string) {
	id := m.sel.id
	if k == "c" {
		m.retypeRow(id)
		m.edit.mark("cc")
		m.edit.side = true
		return
	}
	if len([]rune(k)) != 1 {
		return // Esc, or a key that is no motion, drops the c
	}
	m.editRow(id)
	e := m.edit
	e.side, e.sideC, e.normal, e.caret = true, true, true, 0
	for _, key := range textKeys("c" + k) {
		m.textKey(key)
	}
	switch {
	case m.edit != e:
	case !e.normal:
		e.inside = false // Esc ends the change, as it would one opened by cc
	case e.pend == "":
		m.finishEdit() // the motion went nowhere: nothing was changed
	}
}

// sideWidth is how wide the sidebar is drawn. Beside the pane it is as wide
// as its widest entry needs, as it is alone, so no name pushes its marks out
// of their column; it widens only while the pane keeps the width it has at
// sidebarFrom.
func (m *Model) sideWidth() int {
	w, _ := m.size()
	if w >= sidebarFrom {
		return min(m.sideFit(), w-3-(sidebarFrom-sidebarCols-3))
	}
	return min(w, m.sideFit())
}

// sideReplay is undo or redo with sidebar focus. A project the step brought
// back is chosen again, and one it took away gives up the selection.
func (m *Model) sideReplay(from, to *[][]outline.Op, verb string) {
	n, at := len(*from), m.sideAt()
	if n == 0 {
		m.replay(from, to, verb)
		return
	}
	group := (*from)[n-1]
	row := group[len(group)-1].Row
	m.replay(from, to, verb)
	if len(*from) == n {
		return
	}
	msg := m.msg
	for _, e := range m.side {
		if e.kind == kindProject && e.id == row && !e.same(m.sel) {
			m.open(e)
		}
	}
	m.sideKeep(at)
	m.msg = msg
}

// targets are the destinations a picker offers: every top-level row, the
// Inbox and the headings, and for a jump the lists too. The filters are a
// picker of their own, so a name never has to be told from a filter's.
func (m *Model) targets(kind string) []entry {
	if kind == askFilters {
		out := make([]entry, 0, len(m.filters))
		for _, f := range m.filters {
			if f.Builtin && f.Name == kindUnlocked {
				out = append(out, entry{kind: kindUnlocked, label: "/unlocked"})
			} else {
				out = append(out, entry{kind: kindFilter, id: f.Name, label: "/" + f.Name})
			}
		}
		return out
	}
	out := []entry{{kind: kindInbox, label: "Inbox"}}
	if kind == askJump {
		out = append(out, entry{kind: kindToday, label: "Today"})
		for _, e := range cueLists {
			if len(m.lists[e.kind]) > 0 {
				out = append(out, e)
			}
		}
		out = append(out, entry{kind: kindProjects, label: "Projects"})
	}
	for _, top := range m.tree.Children("") {
		if !hiddenTop(top) {
			out = append(out, entry{kind: kindProject, id: top, label: m.tree.Row(top).Text()})
		}
	}
	return append(out, m.headings...)
}

// offers are the destinations a picker shows for what is typed: its matches,
// with here for a blank move or none for a blank link before them.
func (m *Model) offers(a *prompt, text string) []entry {
	places := m.targets(a.kind)
	if a.kind == askLink {
		places = places[1:] // a link points at a row, and the Inbox is a place
	}
	// A jump and a link reach every row by its text once something is typed;
	// a row must hold the words, where a place may answer to its letters.
	if a.kind == askJump {
		if id, why := m.rowLink(text); id != "" {
			return []entry{m.linkOffer(id)}
		} else if why != "" {
			return nil
		}
	}
	var hits []entry
	if (a.kind == askJump || a.kind == askLink) && text != "" {
		hits = match(text, 3, places, m.rowNames)
	} else {
		hits = match(text, 3, places)
	}
	if a.kind == askMove && text == "" && m.canMoveHere() {
		hits = append([]entry{{kind: kindHere, label: "here"}}, hits...)
	}
	if a.kind == askLink && text == "" && slices.ContainsFunc(a.rows, func(id string) bool {
		return m.tree.Row(id).Fields[fieldLink] != ""
	}) {
		hits = append([]entry{{kind: kindNone, label: "none"}}, hits...)
	}
	return hits
}

// picker reports a prompt that lists matches to choose from.
func picker(kind string) bool {
	return kind == askJump || kind == askFilters || kind == askMove || kind == askLink
}

// linkTo points rows at a row, or at none, as one undo step.
func (m *Model) linkTo(rows []string, to entry) {
	dest := to.rowID()
	if to.kind == kindNone {
		dest = ""
	} else if !m.live(dest) {
		m.msg = "that row is no longer live: " + to.label
		return
	}
	var ops []outline.Op
	for _, id := range rows {
		if m.live(id) && id != dest && m.tree.Row(id).Fields[fieldLink] != dest {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldLink, Value: dest})
		}
	}
	switch {
	case len(ops) == 0 && len(rows) == 1 && rows[0] == dest:
		m.msg = "a row cannot link to itself"
	case len(ops) == 0 || !m.do(ops...):
	case dest == "":
		m.msg = "link removed"
		m.repeat = repeatAct{link: to}
	default:
		m.msg = "linked to " + to.label + keysIn(": `gl` follows it")
		m.repeat = repeatAct{link: to}
		// A link that closes a loop says so the moment it is made.
		m.scan()
		for _, id := range rows {
			if loop := m.loopSays(id); loop != "" {
				m.msg = loop
				break
			}
		}
	}
}

// openURL starts the system opener without holding up the next key.
func openURL(address string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the process off the keys' path once it finishes.
	go func() { _ = cmd.Wait() }()
	return nil
}

// addressIn is the first address in a row's text that can be opened: a web,
// Mail or file URL, or the path of a file that is there. A path may end in
// `:line` or `:line:column`, as a compiler names a place, and opens the file.
// A path naming nothing is passed over and given back as missing, the first
// of them, so a row holding only that can say why nothing opened.
func addressIn(text string) (address, missing string) {
	for _, word := range strings.Fields(text) {
		if address := linkOf(word); address != "" {
			return address, missing
		}
		path := pathOf(word)
		if path == "" {
			continue
		}
		if file := existingFile(path); file != "" {
			return file, missing
		}
		if missing == "" {
			missing = path
		}
	}
	return "", missing
}

// existingFile is the file a path names, with `~` read as the home folder and
// a trailing `:line` or `:line:column` dropped when the path without it is
// the one there, or nothing.
func existingFile(path string) string {
	full := path
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		full = filepath.Join(home, rest)
	}
	for try := 0; try < 3; try++ {
		if _, err := os.Stat(full); err == nil {
			return full
		}
		i := strings.LastIndexByte(full, ':')
		if i < 0 || i == len(full)-1 || strings.Trim(full[i+1:], "0123456789") != "" {
			return ""
		}
		full = full[:i]
	}
	return ""
}

// follow goes to the row the cursor's row links to, as a jump. It is the one
// thing gl does: an address in the text is gx's and the way back is gL's,
// so a row holding a link and an address reaches both.
func (m *Model) follow() {
	cur := m.current()
	if cur == "" {
		return
	}
	switch dest := m.tree.Row(cur).Fields[fieldLink]; {
	case dest == "":
		m.msg = keysIn("this row has no link: `L` makes one") + m.otherWays(cur, "gl")
	case !m.live(dest):
		m.msg = "the linked row is gone"
	default:
		m.jump(entry{kind: kindRow, id: dest})
	}
}

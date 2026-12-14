package tui

import (
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"slices"
	"strings"
	"time"
)

// rebuild recomputes the visible rows and the sidebar, and keeps the cursor
// inside the rows.
func (m *Model) rebuild() {
	cur := m.current()
	m.scan()
	if m.at.list == kindUnlocked && m.at.unlockScan != m.scanned {
		m.at.unlockScan = m.scanned
		m.at.rows = m.lists[kindUnlocked]
		if m.at.query != "" {
			m.refilter()
		}
	}
	if m.at.list == kindToday {
		m.sortToday(m.at.rows, m.at.carried, m.at.sunk)
		if m.at.nextToday != "" && !m.readyPick(m.at.nextToday) {
			m.at.nextToday = ""
		}
	}
	// A closed row, or one of another context, that was on screen stays
	// until the place is left, so changing a row never pulls it from under
	// the cursor.
	onScreen := map[string]bool{}
	for _, v := range m.vis {
		onScreen[v.id] = true
	}
	hidden := func(id string, inOutline bool) bool {
		if inOutline && !m.hiddenRow(id) || !inOutline && !m.elsewhere(id) {
			return false
		}
		if !onScreen[id] && !m.at.kept[id] {
			return true
		}
		if m.at.kept == nil {
			m.at.kept = map[string]bool{}
		}
		m.at.kept[id] = true
		return false
	}
	m.vis = m.vis[:0]
	m.paneTotal = taskTotals{}
	m.paneReady = 0
	countRow := func(id string) {
		t := m.totals[id].own
		// A held unpicked row still draws, but it is no longer work for Today.
		// Keep counting the done rows, including a finished carry.
		if m.at.list != kindToday || m.inToday[id] || t.done > 0 {
			m.paneTotal.add(t)
		}
		if m.at.list == kindToday && m.inToday[id] && m.ready[id] {
			m.paneReady++
		}
	}
	if m.at.query != "" {
		// A filter shows every row it found but those under one of its own
		// folds. It counts every match, folded or not, as an outline does.
		m.hides = map[string]int{}
		fold, under := "", -1 // the fold being skipped and its depth
		for _, v := range m.at.hits {
			if !m.live(v.id) {
				continue
			}
			if m.at.matched[v.id] {
				countRow(v.id)
			}
			if under >= 0 && v.depth > under {
				if v.depth == under+1 {
					m.hides[fold]++
				}
				continue
			}
			fold, under = "", -1
			m.vis = append(m.vis, v)
			if m.isFolded(v.id) {
				fold, under = v.id, v.depth
			}
		}
	} else if m.at.list != "" {
		for _, id := range m.at.rows {
			if m.live(id) && !hidden(id, false) {
				m.vis = append(m.vis, visRow{id, 0})
				countRow(id)
			}
		}
	} else {
		var walk func(parent string, depth int)
		walk = func(parent string, depth int) {
			for _, id := range m.tree.Children(parent) {
				if hiddenTop(id) || hidden(id, true) {
					continue
				}
				m.vis = append(m.vis, visRow{id, depth})
				if !m.folded[id] {
					walk(id, depth+1)
				}
			}
		}
		walk(m.at.root, 0)
		m.paneTotal = m.totals[m.at.root].under
	}
	m.cursor = max(0, min(m.cursor, len(m.vis)-1))
	for id := range m.picked {
		if !m.live(id) || m.at.list == kindUnlocked && m.unlocked[id] == "" {
			delete(m.picked, id)
			delete(m.sweepBase, id)
		}
	}
	if m.at.list == kindToday || m.at.list == kindUnlocked {
		m.seek(cur)
	}
}

// flat refuses an act that needs the whole tree in view: while a list or a
// filter is showing, a row's siblings are not all on screen.
func (m *Model) flat() bool {
	switch {
	case m.at.query != "":
		m.msg = keysIn("clear the filter first (`Esc`)")
	case m.at.list != "":
		m.msg = keysIn("a list has no order: `h` shows the row where it lives, `Enter` works inside it")
	default:
		return false
	}
	return true
}

// single refuses an act that works on one row while several are selected.
func (m *Model) single() bool {
	if len(m.picked) > 0 {
		m.msg = keysIn("that works on one row: press `Esc` to clear the selection")
		return false
	}
	return true
}

// prevSibling is the row drawn above id among its siblings.
func (m *Model) prevSibling(id string) string {
	if prev := m.tree.PrevSibling(id); !hiddenTop(prev) {
		return prev
	}
	return ""
}

func (m *Model) current() string {
	if m.cursor < len(m.vis) {
		return m.vis[m.cursor].id
	}
	return ""
}

// land asks for the cursor's row to be shown mid-pane when the pane was not
// showing it, so a row reached from afar is read with what is around it.
func (m *Model) land() { m.centre = true }

// firstMatch is where the first row a filter found is drawn, since in
// context the rows above it are only there to place it. With no filter it
// is the first row.
func (m *Model) firstMatch() int {
	for i, v := range m.at.hits {
		if m.at.matched[v.id] {
			return i
		}
	}
	return 0
}

// seek puts the cursor on id when it is visible.
func (m *Model) seek(id string) {
	for i, v := range m.vis {
		if v.id == id {
			m.cursor = i
			return
		}
	}
}

// reselect brings back the selection last cleared, the rows of it shown
// here, as Vim's gv. A selection standing now becomes the one gv returns to.
func (m *Model) reselect() {
	if len(m.lastPicked) == 0 {
		m.msg = keysIn("no selection to bring back: `v` selects a row, `V` sweeps")
		return
	}
	shown := map[string]bool{}
	for _, v := range m.vis {
		if m.lastPicked[v.id] && (m.at.query == "" || m.at.matched[v.id]) {
			shown[v.id] = true
		}
	}
	if len(shown) == 0 {
		m.msg = "none of the last selection's rows are shown here"
		return
	}
	if len(m.picked) > 0 {
		m.lastPicked = m.picked
	}
	m.picked = shown
}

func (m *Model) today() time.Time { return time.UnixMilli(m.now()).Local() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	return model, tea.Batch(cmd, m.keepPulse(), m.noteMessage(), m.noteTint())
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case pulseMsg:
		m.pulsing = false
		return m, nil
	case restMsg:
		return m, nil
	case motionMsg:
		m.stepMotion(msg)
		return m, nil
	case historyMsg:
		m.historyDone(msg)
		return m, nil
	case picksMsg:
		m.picksDone(msg)
		return m, nil
	case glideMsg:
		if msg.gen == m.glideGen {
			m.glideFrame = msg.frame
		}
		return m, nil
	case riseMsg:
		if msg.gen == m.riseGen {
			m.riseFrame = msg.frame
		}
		return m, nil
	case tea.BackgroundColorMsg:
		m.paint(msg.Color, msg.IsDark())
		return m, nil
	case tea.BlurMsg:
		m.blurred = m.now()
		return m, nil
	case tea.FocusMsg:
		m.welcomeBack()
		// The terminal may have changed its colours while away, as Docket.app
		// does when macOS turns dark or light.
		return m, tea.RequestBackgroundColor
	case uv.DarkColorSchemeEvent, uv.LightColorSchemeEvent:
		return m, tea.Batch(tea.RequestBackgroundColor,
			tea.Tick(recolorAfter, func(time.Time) tea.Msg { return recolorMsg{} }))
	case recolorMsg:
		return m, tea.RequestBackgroundColor
	case tickMsg:
		m.backup()
		m.markSeen()
		m.expireContext()
		if m.now()-m.copiedAt >= copyEvery.Milliseconds() {
			m.copyStart(false, false)
		}
		m.refresh()
		m.syncSettle()
		m.syncStart(false)
		m.rebuild()
		return m, tea.Batch(tick(), m.syncCmd(), m.copyCmd(), tea.RequestBackgroundColor)
	case flashMsg:
		if msg.gen == m.flashGen {
			m.unflash()
		}
		return m, nil
	case sweepMsg:
		if msg.gen == m.flashGen && m.closeFrame > 0 {
			m.closeFrame = msg.frame
		}
		return m, nil
	case fadeMsg:
		return m, m.stepFade(msg)
	case copyDoneMsg:
		m.copyDone(msg.done)
	case syncDoneMsg:
		m.syncHeld = &msg
		m.syncSettle()
		m.rebuild()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		// A Start here cue still on the status line refits to the new width,
		// keeping any notice said after it.
		if rest, ok := strings.CutPrefix(m.msg, m.startSaid); m.startSaid != "" && ok && (rest == "" || strings.HasPrefix(rest, " · ")) {
			m.msg = m.startPre + m.startSays(m.startPick, m.startAt) + rest
		}
	case tea.PasteMsg:
		m.msg = ""
		m.paste(msg.Content)
		m.rebuild()
	case tea.KeyPressMsg:
		m.msg = ""
		m.refresh()
		if msg.String() == "ctrl+c" {
			if m.edit != nil {
				m.finishEdit()
			}
			if m.ask != nil && m.ask.kind == askCapture {
				m.capture(string(m.ask.ed.buf))
			}
			m.ask = nil
			m.syncQuit()
			m.copyQuit()
			return m, m.quitCmd()
		}
		outlineKey := !m.help && m.edit == nil && m.ask == nil && !m.sideFocus
		tree, gen := m.tree, m.tree.Gen()
		left, done := m.picksLeft(), m.doneToday
		picksBefore, readyBefore := m.inToday, m.ready
		shown, help, typing := m.shownKey(), m.help, m.typingFilter()
		m.recorded, m.closing = false, closing{}
		var before []visRow // the rows drawn before the key, for what moves after it
		undone := len(m.undo)
		if outlineKey && motionEvery > 0 {
			before = slices.Clone(m.vis)
		}
		switch {
		case m.help && m.helpFind != nil:
			m.helpFindKey(msg)
		case m.help:
			m.helpKey(msg.String())
		case m.edit != nil:
			m.editKey(msg)
		case m.ask != nil:
			m.askKey(msg)
		case m.sideFocus:
			m.sideKey(msg.String())
		default:
			m.normalKey(msg.String())
		}
		// Outline navigation and pending grammar use the existing visible rows.
		// Place and fold changes rebuild explicitly in their handlers.
		if !outlineKey || m.tree != tree || m.tree.Gen() != gen {
			m.rebuild()
		} else {
			// The sidebar still follows a minute turning over between keys.
			m.scan()
		}
		if m.resumed != "" {
			if m.msg == "" {
				m.msg = m.resumed
			}
			m.resumed = ""
		}
		m.sayDoing()
		m.sayPutDown()
		m.sayDue()
		m.sayDayDone(left, done, picksBefore, readyBefore)
		m.sayProjectDone()
		m.sayTwin()
		m.lightClosed()
		if before != nil && m.tree == tree && !m.help && m.edit == nil && m.ask == nil && m.shownKey() == shown &&
			(m.tree.Gen() != gen || len(m.vis) != len(before)) {
			var moved map[string]bool
			if len(m.undo) > undone {
				moved = movedRows(m.undo[len(m.undo)-1])
			}
			m.startMotion(before, moved)
		}
		// Another place, or help opening, eases in; closing help returns at once.
		if m.help && !help || !m.help && !typing && !m.typingFilter() && m.shownKey() != shown {
			m.startFade()
			m.askHistory()
		}
		if m.quit {
			m.syncQuit()
			m.copyQuit()
			return m, m.quitCmd()
		}
		m.syncSettle()
	}
	cmd := tea.Batch(m.pendingCmd, m.syncCmd(), m.copyCmd(), m.historyCmd(), m.picksCmd())
	m.pendingCmd = nil
	return m, cmd
}

// startFlash lights a copy until its own timer ends it; a copy made sooner
// takes the light over.
func (m *Model) startFlash() tea.Cmd {
	m.closeFrame = 0 // a copy lights what it took, and sweeps no glyph
	m.flashGen++
	gen := m.flashGen
	return tea.Tick(flashFor, func(time.Time) tea.Msg { return flashMsg{gen} })
}

// unflash puts out whatever a copy lit, in the outline and on the line.
func (m *Model) unflash() {
	m.flashed = nil
	m.closeFrame = 0
	if m.edit != nil {
		m.edit.flash = [2]int{}
	}
	if m.ask != nil {
		m.ask.ed.flash = [2]int{}
	}
}

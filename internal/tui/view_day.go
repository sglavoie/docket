package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/sigil"
	"strconv"
	"strings"
	"time"
)

// dayHeading names a day as a heading reads it: Today, Yesterday, else
// its weekday and date, with the year when it is not this one.
func dayHeading(day string, today time.Time) string {
	t, err := time.ParseInLocation("2006-01-02", day, today.Location())
	if err != nil {
		return day
	}
	switch day {
	case today.Format("2006-01-02"):
		return "Today"
	case today.AddDate(0, 0, -1).Format("2006-01-02"):
		return "Yesterday"
	}
	if t.Year() != today.Year() {
		return t.Format("Mon Jan 2 2006")
	}
	return t.Format("Mon Jan 2")
}

// guideMark is the indent guide, one under each ancestor's glyph.
const guideMark = "│"

// guides is the indent before row i's glyph, with a faint guide under the
// glyph of each ancestor the pane shows, so the shape of the outline is seen.
// The guide of the cursor's own siblings is drawn a step brighter, so the
// group the cursor stands in reads at a glance. A wrapped line also carries
// the row's own guide, under its glyph, when its children follow.
func (m *Model) guides(i int, wrapped bool) string {
	v := m.vis[i]
	depth := v.depth
	if wrapped {
		if i+1 < len(m.vis) && m.vis[i+1].depth > depth {
			depth++
		} else {
			return strings.Repeat("  ", v.depth+1)
		}
	}
	if depth == 0 {
		return ""
	}
	// The cursor's group: the guide at its parent's depth, among the rows
	// under the same parent.
	active, parent := -1, ""
	if m.cursor < len(m.vis) && !m.sideFocus {
		c := m.vis[m.cursor]
		if c.depth > 0 {
			active, parent = c.depth-1, m.tree.Row(c.id).Parent
		}
	}
	c := m.colors()
	var b strings.Builder
	for k := range depth {
		style := c.guide
		if k == active {
			id := v.id
			if !(wrapped && k == v.depth) {
				for up := v.depth - k - 1; up > 0 && id != ""; up-- {
					id = m.tree.Row(id).Parent
				}
				id = m.tree.Row(id).Parent
			}
			if id == parent {
				style = c.dim
			}
		}
		b.WriteString(style + guideMark + sgrReset + " ")
	}
	return b.String()
}

// listDepth is the most completions listed at once; the list scrolls to keep
// the one written in view.
const listDepth = 10

// listOver draws the completions being walked one above another, the last
// just above the bottom line and the one written on the line in reverse, over
// the rows at column x, so every value can be read before Tab reaches it.
func (m *Model) listOver(lines, items []string, at, x, w int) {
	// The header stays, so the list never hides what the pane is, and the
	// list keeps to the pane, so it never hides the sidebar's names.
	left := 0
	if w >= sidebarFrom {
		left = m.sideWidth() + 3
	}
	depth := min(len(items), listDepth, len(lines)-1)
	m.listAt(lines, items, at, x, left, w, len(lines)-depth, depth)
}

// listAt draws depth rows starting at row first, between columns left and w.
func (m *Model) listAt(lines, items []string, at, x, left, w, first, depth int) {
	n := len(items)
	if depth <= 0 {
		return
	}
	x-- // the cell's padding goes before the letters, which line up
	top := max(0, at-depth+1)
	widest := 0
	for _, it := range items {
		widest = max(widest, ansi.StringWidth(it))
	}
	bar := 0
	if n > depth {
		bar = 1 // a column showing how far down the list stands
	}
	inner := min(widest+2, max(w-left-bar, 3))
	x = max(left, min(x, w-inner-bar))
	c := m.colors()
	// The thumb's share of the bar is the share of the list in view.
	thumb, thumbAt := max(1, depth*depth/n), top*depth/n
	for r := range depth {
		i := top + r
		cell := " " + ansi.Truncate(items[i], inner-2, "…")
		cell += strings.Repeat(" ", inner-ansi.StringWidth(cell))
		if i == at {
			cell = sgrReverse + sgrBold + strings.ReplaceAll(cell, c.dim, "") + sgrReset
		} else {
			cell = c.selection + strings.ReplaceAll(cell, c.dim, c.dimSelected) + sgrReset
		}
		if bar > 0 {
			if r >= thumbAt && r < thumbAt+thumb {
				cell += sgrReverse + " " + sgrReset
			} else {
				cell += c.cursor + " " + sgrReset
			}
		}
		row := first + r
		before := ansi.Truncate(lines[row], x, "")
		before += strings.Repeat(" ", x-ansi.StringWidth(before))
		lines[row] = before + sgrReset + cell + ansi.TruncateLeft(lines[row], x+inner+bar, "")
	}
}

// paneSize is the width and height View gives the outline pane.
func (m *Model) paneSize() (int, int) {
	w, h := m.size()
	if w >= sidebarFrom {
		w -= m.sideWidth() + 3
	}
	return w, max(h-1, 2)
}

// promptItems returns the list, the rune it aligns to, and its selection.
func (m *Model) promptItems(a *prompt) (items []string, from, at int) {
	line := string(a.ed.buf)
	switch {
	case picker(a.kind):
		offers := m.offers(a, strings.TrimSpace(line))
		items = make([]string, len(offers))
		dim := m.colors().dim
		for i, e := range offers {
			items[i] = e.label
			if e.hint != "" {
				items[i] += dim + " (" + e.hint + ")"
			}
		}
		return items, 0, min(a.choice, len(items)-1)
	case a.kind == askCommand:
		if len(a.menu) > 0 {
			return a.menu, a.menuAt, a.choice - 1
		}
		name := strings.TrimLeft(line, " ")
		if len(name) > len(commandName(name)) {
			// The rest of the line is arguments: listed when the command
			// takes a name that can be offered, until it is written whole.
			from, names, _ := m.argumentOffers(line)
			if len(names) == 1 && strings.EqualFold(line[from:], names[0]) {
				return nil, 0, -1
			}
			return names, len([]rune(line[:from])), -1
		}
		uses, _ := commandMatches(name)
		if len(uses) == 1 && strings.EqualFold(commandFill(uses[0]), name) {
			return nil, 0, -1
		}
		return uses, len(line) - len(name), -1
	default:
		names, from, mark := m.valueList(&a.ed, a.kind)
		return m.valueItems(names, mark), from, a.ed.walk - 1
	}
}

func (m *Model) View() tea.View {
	w, h := m.size()
	if m.help {
		help := strings.Split(m.helpView(), "\n")
		m.fadeLines(help, m.reveal())
		v := tea.NewView(m.paintText(strings.Join(help, "\n")))
		v.AltScreen = true
		v.ReportFocus = true
		v.Cursor = m.helpCaret()
		v.WindowTitle, v.ProgressBar = m.pulse()
		return v
	}

	bodyH := max(h-1, 2)
	var lines []string
	var caret *tea.Cursor
	var inlineResume string
	switch {
	case w >= sidebarFrom:
		sw := m.sideWidth()
		side, sc := m.sideView(sw, bodyH)
		pane, c, note := m.paneLines(w-sw-3, bodyH)
		inlineResume = note
		m.fadeLines(pane, m.reveal())
		for i := range pane {
			lines = append(lines, side[i]+m.colors().dim+" │ "+sgrReset+pane[i])
		}
		if c != nil {
			c.X += sw + 3
			caret = c
		}
		if sc != nil {
			caret = sc
		}
	case m.sideFocus:
		// Too narrow for both: the sidebar takes the pane while it has focus,
		// no wider than its widest entry, so each count stays beside the
		// name it counts.
		lines, caret = m.sideView(min(w, m.sideFit()), bodyH)
	default:
		lines, caret, inlineResume = m.paneLines(w, bodyH)
		m.fadeLines(lines, m.reveal())
	}

	var items []string
	var from, at int
	if m.ask != nil {
		items, from, at = m.promptItems(m.ask)
	} else if e := m.edit; e != nil && caret != nil {
		names, start, mark := m.valueList(e, surfaceRow)
		items, from, at = m.valueItems(names, mark), start, e.walk-1
	}
	// With no values to offer, a day being typed shows its weeks.
	calendar := false
	if len(items) == 0 {
		if a := m.ask; a != nil && (a.kind == askCapture || a.kind == askStamp) {
			items, from = m.dateCalendar(&a.ed, a.kind)
		} else if e := m.edit; e != nil && caret != nil && !e.side && !e.body {
			items, from = m.dateCalendar(e, surfaceRow)
		}
		calendar, at = len(items) > 0, -1
	}
	status, col, capturePreview := m.statusLine(w, inlineResume, len(items) > 0 && !calendar)
	if col >= 0 {
		caret = tea.NewCursor(col, len(lines))
		caret.Shape = tea.CursorBar
		completions := lines
		if capturePreview != "" && (len(items) == 0 || len(lines) > 2) {
			paneW, _ := m.paneSize()
			item := ansi.Truncate(capturePreview, max(paneW-2, 1), "…")
			m.listOver(lines, []string{item}, -1, 1, w)
			completions = lines[:len(lines)-1]
		}
		if len(items) > 0 {
			ed := &m.ask.ed
			from = min(max(from, ed.off), ed.caret)
			m.listOver(completions, items, at, col-ansi.StringWidth(string(ed.buf[from:ed.caret])), w)
		}
	} else if len(items) > 0 {
		// On a row, in the pane or the sidebar, they hang under the word,
		// or over it when there is more room above.
		e := m.edit
		y := caret.Y
		below, above := len(lines)-y-1, y-1 // the header stays
		depth, first := min(len(items), listDepth, below), y+1
		if depth < min(len(items), listDepth) && above > below {
			depth = min(len(items), listDepth, above)
			first = y - depth
		}
		m.listAt(lines, items, at, caret.X-ansi.StringWidth(string(e.buf[min(from, len(e.buf)):])), 0, w, first, depth)
	}
	lines = append(lines, status)

	v := tea.NewView(m.paintText(strings.Join(lines, "\n")))
	v.AltScreen = true
	v.ReportFocus = true
	v.Cursor = caret
	v.WindowTitle, v.ProgressBar = m.pulse()
	return v
}

// pulse is what the window says while Docket is behind other windows: its
// title counts what waits, as `Docket · inbox 2 · today 3 · overdue 1`, and
// the terminal's progress bar fills as Today's picks are closed, in the
// warning colour while anything is overdue. Neither is the screen's chrome
// (rule 6): the counts are the sidebar's, from the same scan.
func (m *Model) pulse() (string, *tea.ProgressBar) {
	title := "Docket"
	// The row in hand is named first, with how long it has been in hand,
	// so it is seen from behind other windows; Docket.app shows it beside
	// its menu-bar icon.
	if doing := m.doingTitle(); doing != "" {
		title += " · " + doing
	}
	inbox := 0
	for _, e := range m.side {
		if e.kind == kindInbox {
			inbox = e.count
		}
	}
	left := m.picksLeft()
	for _, part := range []struct {
		name string
		n    int
	}{{"inbox", inbox}, {"today", left}, {"overdue", m.overdue}} {
		if part.n > 0 {
			title += " · " + part.name + " " + strconv.Itoa(part.n)
		}
	}
	picks := len(m.lists[kindToday])
	if picks == 0 {
		return title, tea.NewProgressBar(tea.ProgressBarNone, 0)
	}
	state := tea.ProgressBarDefault
	if m.overdue > 0 {
		state = tea.ProgressBarWarning
	}
	return title, tea.NewProgressBar(state, (picks-left)*100/picks)
}

// doingTitle names the row in hand for the terminal's title: `doing Draft
// report 25m`, or `doing Draft report since Nov 20`, or how many rows are
// doing when there are several; "" with none. Past its estimate it adds a
// part of its own, `· past est 30m`, which Docket.app reads to colour the
// menu bar: a title has no colour to say it in.
func (m *Model) doingTitle() string {
	switch {
	case m.doing == 0:
		return ""
	case m.doing > 1:
		return strconv.Itoa(m.doing) + " doing"
	}
	r := m.tree.Row(m.doingRow)
	if r == nil {
		return ""
	}
	l := sigil.FromFields(r.Fields)
	title := "doing " + ansi.Truncate(shownText(l.Text), 32, "…")
	if age, ok := m.doingAge(m.doingRow, l); ok {
		title += " " + strings.TrimPrefix(strings.TrimPrefix(age.text, "· "), "doing ")
	}
	if m.pastEst(m.doingRow, l) {
		est, _ := estimateOf(l)
		title += " · past est " + duration(est)
	}
	return title
}

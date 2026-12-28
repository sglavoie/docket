package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/sigil"
	"math"
	"strconv"
	"strings"
	"time"
)

// editHint names the keys of the row, body or project name being typed.
func (m *Model) editHint(listed bool) string {
	switch {
	case m.edit.normal:
		return m.edit.textStatus()
	case m.edit.body:
		return "Esc back to the caret · Enter a new line · Tab a tab"
	}
	if !listed {
		if hint := m.sigilHint(m.edit, surfaceRow); hint != "" {
			return hint
		}
	}
	keys := "Enter next row · Esc done · Tab indent"
	switch {
	case m.edit.side && m.edit.inside:
		// A project's name is one row, and nothing moves it from here.
		keys = "Esc back to the caret · Enter done"
	case m.edit.side:
		keys = "Enter or Esc done"
	case m.edit.inside:
		keys = "Esc back to the caret · Enter next row · Tab indent"
	}
	if m.completionSuffix(m.edit, surfaceRow) != "" {
		keys += " · → completes"
	}
	return keys
}

// sideHint says what the chosen entry's marks stand for and the keys that
// act on it.
func (m *Model) sideHint(w int) string {
	keys := "j k choose · Enter work in it"
	// A project is a top-level row, so it is added where those rows
	// are, in Projects; no key in the sidebar adds one, so it is said.
	adds := ""
	switch m.sel.kind {
	case kindProjects:
		adds = " · o in it adds a project"
	case kindProject:
		keys += " · A I cc rename it · dd delete it"
		adds = " · o in Projects adds one"
	}
	if says := m.sideSays(); says != "" {
		// What the entry's marks stand for leads, since the keys are
		// learned once and the marks change with every entry.
		keys = says + " · " + keys
	}
	if adds != "" {
		// Said only where it fits, so it never costs the marks, a
		// waiting key or :help.
		room := ansi.StringWidth(keys) + ansi.StringWidth(adds) + 1 + ansi.StringWidth(":help")
		if p := m.pending(); p != "" {
			room += 2 + ansi.StringWidth(p)
		}
		if room <= w {
			keys += adds
		}
	}
	return keys
}

// promptLine draws the line being asked, its caret's column, and what is
// read above it when that does not fit beside it.
func (m *Model) promptLine(w int, listed bool) (string, int, string) {
	a := m.ask
	label := askLabels[a.kind]
	lw := ansi.StringWidth(label)
	text, col := a.ed.window(max(w-lw, 1), m.styler(a.kind))
	line := m.colors().accent + label + sgrReset + text
	room := w - lw - ansi.StringWidth(text) - 3
	hint := ""
	if !listed && (a.kind == askCapture || a.kind == askFilter || a.kind == askStamp) {
		hint = m.sigilHint(&a.ed, a.kind)
	}
	if a.kind == askCapture && len(a.ed.buf) > 0 && m.msg == "" {
		beside, above := m.captureNote(room, hint)
		return line + beside, lw + col, above
	}
	if room <= 3 {
		return line, lw + col, ""
	}
	if m.msg != "" {
		// A line that stays open says what its Enter did, or why it did
		// nothing, where the hint was: nowhere else is left to say it.
		base := ""
		if failing(m.msg) {
			base = m.colors().alert
		}
		said := ansi.Truncate(m.drawKeys(m.msg, base), room, "…")
		return line + "   " + said + sgrReset, lw + col, ""
	}
	if note := m.promptNote(hint, listed); note != "" {
		line += "   " + m.colors().dim + ansi.Truncate(note, room, "…") + sgrReset
	}
	return line, lw + col, ""
}

// captureNote says where the capture line will file its row: beside the
// draft when that fits, else above it.
func (m *Model) captureNote(room int, hint string) (beside, above string) {
	to, _, unmatched := m.route(string(m.ask.ed.buf))
	note := to.label
	if unmatched != "" {
		note += m.colors().warn + " · " + unmatched + " didn’t match" + m.colors().dim
	}
	picked := ""
	if pickField(m.at.list) != "" {
		picked = " · picked for " + pickWords(m.at.list)
	}
	if preview := "files in " + note + picked; ansi.StringWidth(preview) <= room {
		if hint != "" {
			preview += " · " + hint
		}
		return "   " + m.colors().dim + ansi.Truncate(preview, room, "…") + sgrReset, ""
	}
	if hint != "" && room > 3 {
		beside = "   " + m.colors().dim + ansi.Truncate(hint, room, "…") + sgrReset
	}
	above = "→ " + note
	if paneW, _ := m.paneSize(); ansi.StringWidth(above+picked) <= paneW-2 {
		above += picked
	}
	return beside, above
}

// promptNote is the hint beside the line being asked.
func (m *Model) promptNote(hint string, listed bool) string {
	a := m.ask
	switch {
	case a.kind == askCapture && len(a.ed.buf) == 0:
		// The one word this line reads that no other does.
		return "%name files it in a project or heading"
	case a.kind == askFilter:
		shape := "in context"
		if m.at.flat {
			shape = "flat"
		}
		// The line read back in words, so its marks need not be remembered.
		found := matchCount(len(m.at.matched))
		switch {
		case listed:
			return found + " · " + shape + " · Tab completes"
		case strings.TrimSpace(string(a.ed.buf)) == "":
			// A blank line hides nothing, so it counts nothing and names
			// what it reads instead.
			return shape + " · Ctrl+T switches · words, #tag, $state, @date, ! · - excludes"
		case hint != "":
			return found + " · " + hint
		}
		if reads := readBack(string(a.ed.buf), m.today()); reads != "" {
			return found + " · " + shape + " · " + reads
		}
		return found + " · " + shape + " · Ctrl+T switches"
	case a.kind == askStamp:
		note := strconv.Itoa(len(a.rows)) + " row"
		if len(a.rows) != 1 {
			note += "s"
		}
		if hint == "" {
			hint = "-#tag and -@ remove"
		}
		return note + " · " + hint
	case a.kind == askResume || a.kind == askCheck:
		return "Enter keeps it · a blank line takes it off · Esc leaves it"
	case a.kind == askCommand:
		return m.commandHint(a, listed)
	case picker(a.kind) && !listed:
		return "nothing matches"
	}
	return ""
}

// stuckPick is how many days ago the cursor's row was picked, when Today
// shows it, it was carried from an earlier day, and no task is under it;
// 0 otherwise.
func (m *Model) stuckPick() int {
	if m.at.list != kindToday || m.cursor < 0 || m.cursor >= len(m.vis) {
		return 0
	}
	id := m.vis[m.cursor].id
	r := m.tree.Row(id)
	if r == nil || !carried(r.Fields, sigil.FromFields(r.Fields), sigil.FieldToday, m.today().Format("2006-01-02")) {
		return 0
	}
	t := m.today()
	pick, err := time.ParseInLocation("2006-01-02", r.Fields[sigil.FieldToday], t.Location())
	if err != nil {
		return 0
	}
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	days := int(math.Round(midnight.Sub(pick).Hours() / 24))
	if days < 1 || m.taskUnder(id) {
		return 0
	}
	return days
}

// taskUnder reports whether any row under id, at any depth, is a task.
func (m *Model) taskUnder(id string) bool {
	for _, kid := range m.tree.Children(id) {
		if m.tree.Row(kid).Fields[sigil.FieldState] != "" || m.taskUnder(kid) {
			return true
		}
	}
	return false
}

// pending is the keys typed so far that wait for more: a count, an operator,
// a g or z, in the order they were typed. Empty when nothing waits.
func (m *Model) pending() string {
	num := func(n int) string {
		if n > 0 {
			return strconv.Itoa(n)
		}
		return ""
	}
	switch {
	case m.help:
		return num(m.helpCount) + m.helpPend
	case m.ask != nil:
		return ""
	case m.edit != nil:
		if e := m.edit; e.normal {
			return num(e.opCount) + e.pend + num(e.count)
		}
		return ""
	}
	return num(m.opCount) + m.operator + num(m.count) + m.prefix
}

// paneDraw is the pane while it is drawn: what is being typed, and how the
// rows and the body above them stand.
type paneDraw struct {
	*Model
	w, h, listH int
	flatView    bool
	typed       *editor // the row being typed in the pane
	editing     editLayout
	cols        int // the width of the columns at the right edge

	bodyEdit  bool // the caret is in the body
	body      []string
	bodyPos   editLayout
	ruleAfter bool // a rule stands between the body and the rows

	lines  []string
	caret  *tea.Cursor
	resume string // the left-off note drawn on its row
}

// paneLines draws the header and rows and reports the resume note it displayed.
func (m *Model) paneLines(w, h int) ([]string, *tea.Cursor, string) {
	d := &paneDraw{
		Model: m, w: w, h: h, listH: max(h-1, 1),
		flatView: m.at.list != "" || (m.at.query != "" && m.at.flat),
		typed:    m.edit,
	}
	// A project named in the sidebar is typed there, not in the pane.
	if d.typed != nil && d.typed.side {
		d.typed = nil
	}
	// The body of the row the pane opens is drawn first, with a rule between
	// it and the rows: folded to its first line unless it was opened, and
	// scrolling with the rows as part of the first. Stepped into, it takes the
	// whole pane and scrolls by its caret.
	d.bodyEdit = d.typed != nil && d.typed.body
	if d.bodyEdit {
		d.typed = nil
	}
	d.body, d.bodyPos = m.bodyLayout(w, d.bodyEdit)
	d.ruleAfter = len(d.body) > 0 && len(m.vis) > 0 && !d.bodyEdit
	d.layTyped()
	m.listColumns(w)
	d.cols = columnsWidth(m.colW)
	m.carriedRule = m.carriedDay(d.carriedRuled)
	m.placeTop(d.listH, d.rowHeight, d.span)

	// A jump's scroll eases in from where the pane was drawn.
	from := m.glideTop(m.top)

	d.lines = make([]string, 0, h)
	d.lines = append(d.lines, "") // the header, once the rows say how far they reach
	d.drawBody(from)
	drawn, whole := d.drawRows(from)
	d.lines[0] = m.paneHeader(w, m.ruler(drawn, whole))
	if !m.sideFocus && (m.edit == nil || !m.edit.side) {
		// The focused pane shades its header in a hue of its own, so focus
		// shows even with no rows, and the shade is not taken for the cursor.
		d.lines[0] = m.tint(d.lines[0], w, m.colors().header)
	}
	for len(d.lines) < h {
		d.lines = append(d.lines, "")
	}
	if !d.bodyEdit {
		m.drawEmpty(d.lines, 1+len(d.body), w, len(m.vis) == 0 || drawn == len(m.vis) && whole)
	}
	return d.lines, d.caret, d.resume
}

// add draws a line, if one is left.
func (d *paneDraw) add(line string) {
	if len(d.lines) < d.h {
		d.lines = append(d.lines, line)
	}
}

// textX is how many columns stand before a row's text.
func (d *paneDraw) textX(i int) int { return d.numberCols() + 2 + 2*d.vis[i].depth + 2 }

// bodyX is the column the body starts in.
func (d *paneDraw) bodyX() int { return d.numberCols() + 4 }

// layTyped wraps the row being typed, with the caret's line in view.
func (d *paneDraw) layTyped() {
	e := d.typed
	if e == nil {
		return
	}
	d.editing = e.wrapped(max(d.w-d.textX(d.cursor), 1), d.styler(surfaceRow))
	p := d.editing.pos[e.caret]
	e.top = max(0, min(e.top, len(d.editing.lines)-d.listH))
	e.top = max(0, min(e.top, p.y))
	if p.y >= e.top+d.listH {
		e.top = p.y - d.listH + 1
	}
}

// isTyped reports the row being typed.
func (d *paneDraw) isTyped(i int) bool { return d.typed != nil && d.typed.row == d.vis[i].id }

// rowLines uses the same layout for height and drawing. It reports a
// left-off note only when it fits on the row.
func (d *paneDraw) rowLines(i int) ([]string, string) {
	if d.isTyped(i) {
		return d.editing.lines, ""
	}
	width := max(d.w-d.textX(i)-d.cols, 1)
	r := d.tree.Row(d.vis[i].id)
	text, status := d.rowWords(r, i == d.cursor, d.flatView)
	lines := wrap(text, width)
	if len(status) == 0 && d.at.list != kindToday {
		return lines, ""
	}

	// Keep the status together beside the last title line or start it
	// on a fresh line. Only a status wider than the pane splits.
	right := wrap(status, width)
	last := len(lines) - 1
	start := width - ansi.StringWidth(right[0])
	room := start - ansi.StringWidth(lines[last])
	if right[0] != "" {
		room-- // leave a space between the title and status
	}
	if len(right) > 1 || room < 0 {
		for _, line := range right {
			lines = append(lines, strings.Repeat(" ", max(width-ansi.StringWidth(line), 0))+line)
		}
		return lines, ""
	}
	var resume string
	if last == 0 && d.at.list == kindToday {
		lines[0], resume = d.todayCues(i, r, lines[0], room)
	}
	if right[0] != "" {
		lines[last] += strings.Repeat(" ", start-ansi.StringWidth(lines[last])) + right[0]
	}
	return lines, resume
}

// carriedRuled reports the first carried row: in Today and the focus lists a
// rule sets the span's own rows apart from the picks carried from before it. It takes a line
// of its own, and only when the day has rows of its own above it.
func (d *paneDraw) carriedRuled(i int) bool {
	c := d.at.carried
	return pickField(d.at.list) != "" && d.at.query == "" && i > 0 && c[d.vis[i].id] && !c[d.vis[i-1].id]
}

func (d *paneDraw) changedDay(i int) string { return d.dayOf(d.sinceAt(d.vis[i].id)) }

// dayRuled reports the first row of a day: a flat list ordered by when its
// rows changed reads in days, a rule naming each, so no row says it.
func (d *paneDraw) dayRuled(i int) bool {
	return d.at.byDay && (i == 0 || d.changedDay(i) != d.changedDay(i-1))
}

// rowHeight is how many lines a row takes, with the rule and body above it.
func (d *paneDraw) rowHeight(i int) int {
	lines, _ := d.rowLines(i)
	n := len(lines)
	if d.carriedRuled(i) || d.dayRuled(i) {
		n++
	}
	if i == 0 && !d.bodyEdit {
		n += len(d.body)
		if d.ruleAfter {
			n++
		}
	}
	return n
}

func (d *paneDraw) span(from, to int) int {
	used := 0
	for i := from; i <= to && used <= d.listH; i++ {
		used += d.rowHeight(i)
	}
	return used
}

// placeCaret puts the terminal's cursor on the line about to be drawn.
func (d *paneDraw) placeCaret(x int, e *editor) {
	d.caret = tea.NewCursor(x, len(d.lines))
	d.caret.Shape = tea.CursorBar
	if e.normal {
		d.caret.Shape = tea.CursorBlock
	}
}

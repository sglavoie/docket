package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"strconv"
	"strings"
)

// drawBody draws the body above the rows, or in their place while the caret
// is in it.
func (d *paneDraw) drawBody(from int) {
	indent := strings.Repeat(" ", d.bodyX())
	switch {
	case d.bodyEdit:
		// The rows wait while the body is read or edited.
		e := d.edit
		d.top = 0
		p := d.bodyPos.pos[min(e.caret, len(d.bodyPos.pos)-1)]
		e.top = max(0, min(e.top, len(d.body)-d.listH, p.y))
		if p.y >= e.top+d.listH {
			e.top = p.y - d.listH + 1
		}
		for n := e.top; n < len(d.body) && len(d.lines) < d.h; n++ {
			if n == p.y {
				d.placeCaret(d.bodyX()+p.x, e)
			}
			d.add(indent + d.body[n])
		}
	case from == 0 && len(d.body) > 0:
		// A body taller than the room above the cursor's row gives up its
		// first lines, so the cursor is always seen.
		skip := 0
		if len(d.vis) > 0 {
			skip = min(len(d.body), max(0, d.span(0, d.cursor)-d.listH))
		}
		for _, line := range d.body[skip:] {
			d.add(indent + line)
		}
	}
	if d.ruleAfter && from == 0 {
		d.add(d.colors().dim + indent + strings.Repeat("─", max(d.w-d.bodyX()-2, 1)) + sgrReset)
	}
}

// drawRows draws the rows that fit and reports how many, and whether the
// last is all there.
func (d *paneDraw) drawRows(from int) (drawn int, whole bool) {
	whole = true
	if d.bodyEdit {
		return 0, whole
	}
	for i := from; i < len(d.vis) && len(d.lines) < d.h; i++ {
		drawn++
		if !d.drawRow(i) {
			whole = false
		}
	}
	for _, g := range d.ghostsBefore("", d.w) {
		d.add(g)
	}
	return drawn, whole
}

// drawRow draws one row and what stands above it, and reports whether all of
// it fits.
func (d *paneDraw) drawRow(i int) bool {
	id, typed := d.vis[i].id, d.isTyped(i)
	r := d.tree.Row(id)
	state, kids := r.Fields[sigil.FieldState], len(d.tree.Children(id))
	if d.flatView {
		kids = 0 // nothing folds in a flat view, so no row offers to
	}
	if typed {
		// The row being typed shows what its line makes of it so far.
		notes := d.typed.notes
		if d.typed.fresh {
			notes = d.defaultsToNotes(r.Parent)
		}
		state = sigil.Parse(string(d.typed.buf), notes, d.today()).State
	}
	glyph := d.rowGlyph(i, state, kids)
	number, blank, gutter, mark := d.rowMargin(i)
	indent := d.guides(i, false)
	// A deleted row fades where it stood before the rows close up.
	for _, g := range d.ghostsBefore(id, d.w) {
		d.add(g)
	}
	if d.dayRuled(i) {
		d.add(d.colors().dim + d.dayRule(d.w, i, d.changedDay) + sgrReset)
	} else if d.carriedRuled(i) {
		d.add(d.colors().dim + d.todayRule(d.w) + sgrReset)
	}
	row := d.rowLines(i)
	// A row indented or outdented slides a column on its way.
	switch off := d.sliding(id); {
	case off < 0 && strings.HasSuffix(indent, " "):
		indent = indent[:len(indent)-1]
	case off > 0:
		indent += " "
	}
	rowFrom, whole := len(d.lines), true
	for n, text := range row {
		if typed && n < d.typed.top {
			continue
		}
		if len(d.lines) == d.h {
			whole = false
			break
		}
		if p := d.editing.pos; typed && n == p[d.typed.caret].y {
			d.placeCaret(d.textX(i)+p[d.typed.caret].x, d.typed)
		}
		line := blank + gutter + mark + d.guides(i, true) + text
		if n == 0 {
			space := " "
			if d.at.list == kindToday && d.at.nextToday == id && !typed {
				// Use the existing gutter even when only the marker fits.
				next := d.colors().accent + "›" + sgrReset
				bare := number + gutter + mark + indent + glyph + " " + text
				switch {
				case !d.picked[id]:
					mark = next
				case i != d.cursor:
					gutter = next
				default:
					space = next
				}
				const label = "Next · "
				if len(row) == 1 && ansi.StringWidth(bare)+ansi.StringWidth(label) <= d.w {
					text = d.colors().accent + label + sgrReset + text
				}
			}
			line = number + gutter + mark + indent + glyph + space + text
			line += d.rowTail(i, r, state, line, len(row) == 1)
		}
		d.lines = append(d.lines, d.tint(line, d.w, d.rowBackground(i)))
	}
	// A row that has just appeared eases in after the one above it.
	if reveal := d.arriving(id); reveal < 1 {
		d.fadeLines(d.lines[rowFrom:], reveal)
	}
	return whole
}

// rowTail is what follows a row's first line: the left-off note of the doing
// row under the cursor in Today, and the columns at the right edge.
func (d *paneDraw) rowTail(i int, r *outline.Row, state, line string, single bool) string {
	tail := ""
	show := d.at.list == kindToday && !d.sideFocus && d.edit == nil && d.ask == nil && len(d.picked) == 0 && d.sweep == "" && d.pending() == ""
	if show && state == sigil.Doing && i == d.cursor && single {
		if note := r.Fields[fieldResume]; note != "" && ansi.StringWidth(line)+ansi.StringWidth(" · Left off "+note) <= d.w {
			d.resume = note
			tail = d.colors().dim + " · " + d.colors().accent + "Left off " + sgrReset + d.colors().dim + note + sgrReset
		}
	}
	if d.cols > 0 && !d.isTyped(i) {
		l := sigil.FromFields(r.Fields)
		quiet := l.Closed() || l.State == sigil.Parked || l.Later(d.today())
		cells := d.columns(d.listCells(r, quiet))
		tail += strings.Repeat(" ", max(d.w-ansi.StringWidth(line+tail)-ansi.StringWidth(cells), 0)) + cells
	}
	return tail
}

// bodyLayout is the body drawn above the rows, and where its characters stand
// while the caret is in it.
func (m *Model) bodyLayout(w int, bodyEdit bool) (body []string, bodyLayout editLayout) {
	if id := m.bodyRow(); id != "" {
		bw := m.bodyWidth(w)
		switch {
		case bodyEdit && len(m.edit.buf) == 0 && m.edit.normal:
			body = []string{m.colors().dim + ansi.Truncate("no body · A writes one", bw, "…") + sgrReset}
			bodyLayout = editLayout{lines: body, pos: []textPoint{{0, 0}}}
		case bodyEdit:
			bodyLayout = m.edit.wrapped(bw, nil)
			body = bodyLayout.lines
		case m.tree.Row(id).Fields[fieldBody] == "":
		case m.bodyOpen(id):
			body = m.bodyWrapped(m.tree.Row(id).Fields[fieldBody], bw)
		default:
			body = []string{m.bodyFolded(m.tree.Row(id).Fields[fieldBody], bw)}
		}
	}
	return body, bodyLayout
}

// rowBackground is the colour a row is drawn on. A copy's flash wins over the
// selection, which wins over the cursor; only the focused pane is live.
func (m *Model) rowBackground(i int) string {
	v := m.vis[i]
	background := ""
	if m.flashed[v.id] {
		background = m.colors().flash
	} else if m.picked[v.id] {
		background = m.colors().selection
	} else if i == m.cursor && !m.sideFocus {
		background = m.settling(v.id, m.colors().cursor)
	} else {
		background = m.settling(v.id, "")
	}
	return background
}

// placeTop settles the first row drawn: as a key asked for, and so the
// cursor's row is whole on screen with no gap at the end. height is the lines
// a row takes, span those of a run of rows.
func (m *Model) placeTop(listH int, height func(int) int, span func(from, to int) int) {
	// A row landed on from afar, and not on screen, is shown mid-pane; zt, zz
	// and zb place the cursor's row wherever it is.
	afar := m.centre && m.cursor < len(m.vis) && (m.cursor < m.top || span(m.top, m.cursor) > listH)
	if m.scroll != 0 && m.cursor < len(m.vis) || afar {
		m.top = m.cursor
		above := listH - height(m.cursor)
		switch m.scroll {
		case 't':
			above = 0
		case 'z', 0:
			above /= 2
		}
		for m.top > 0 {
			n := height(m.top - 1)
			if n > above {
				break
			}
			m.top, above = m.top-1, above-n
		}
	}
	m.centre, m.scroll = false, 0
	if m.nudge != 0 && len(m.vis) > 0 {
		// Ctrl+E and Ctrl+Y scroll the rows and keep the cursor on the pane,
		// moving it only as far as it has to go.
		m.top = max(0, min(m.top+m.nudge, len(m.vis)-1))
		for m.top > 0 && span(m.top-1, len(m.vis)-1) <= listH {
			m.top-- // no gap at the end
		}
		m.cursor = max(m.cursor, m.top)
		for m.cursor > m.top && span(m.top, m.cursor) > listH {
			m.cursor--
		}
	}
	m.nudge = 0
	// Keep the cursor's row whole on screen, and leave no gap at the end.
	m.top = max(0, min(m.top, m.cursor))
	for m.top < m.cursor && span(m.top, m.cursor) > listH {
		m.top++
	}
	for m.top > 0 && span(m.top-1, len(m.vis)-1) <= listH {
		m.top--
	}
}

// rowGlyph is the state drawn before a row, as it fades, breathes or sweeps.
func (m *Model) rowGlyph(i int, state string, kids int) string {
	v := m.vis[i]
	r := m.tree.Row(v.id)
	glyph := m.stateGlyph(state, kids, m.isFolded(v.id))
	if state == sigil.Doing && m.pulseOn() {
		glyph = m.pulseGlyph()
	}
	if fade := m.closedFade(r); fade != "" && i != m.cursor && !m.picked[v.id] {
		glyph = strings.Replace(glyph, m.colors().dim, fade, 1)
	}
	if m.closeFrame > 0 && m.flashed[v.id] && state == sigil.Done {
		// A row just finished draws its circle filling to a check.
		glyph = m.colors().accent + closeSweep[m.closeFrame-1] + sgrReset
	}
	if m.at.list == kindReview && state == "" {
		// Every row in review is a project, so a note's dot says nothing;
		// one parked or closed during the review keeps its glyph.
		glyph = " "
	}
	return glyph
}

// rowMargin is what stands left of a row: its number under :numbers, the
// blank its wrapped lines leave there, the cursor's mark and the selection's.
func (m *Model) rowMargin(i int) (number, blank, gutter, mark string) {
	v := m.vis[i]
	gutter = " "
	if i == m.cursor {
		gutter = m.colors().accent + "▌" + sgrReset
		if m.sideFocus {
			gutter = m.colors().dim + "▌" + sgrReset
		}
	}
	mark = " "
	if m.picked[v.id] {
		mark = m.colors().accent + "┃" + sgrReset
	}
	// With :numbers, each row says how far it is from the cursor, so a
	// count is read off the screen and not guessed.
	blank = strings.Repeat(" ", m.numberCols())
	if m.numbers {
		// The cursor's own row says where it stands, from 1, which a
		// count before G or gg goes back to.
		d := i - m.cursor
		if d < 0 {
			d = -d
		}
		number = m.colors().dim + fmt.Sprintf("%*d ", m.numberCols()-1, d) + sgrReset
		if i == m.cursor {
			number = fmt.Sprintf("%-*d ", m.numberCols()-1, i+1)
		}
	}
	return number, blank, gutter, mark
}

// drawEmpty fills the room the rows leave: a moment when nothing is left to
// do here, or why a pane is empty. The rows start at line start, and all says
// that every row is on screen.
func (m *Model) drawEmpty(lines []string, start, w int, all bool) {
	h := len(lines)
	if moment := m.moment(); len(moment) > 0 && all {
		// A pane with nothing left to do here says so in the middle of the
		// room the rows leave, as a moment and not a hint.
		used := start
		for i := len(lines) - 1; i >= used; i-- {
			if lines[i] != "" {
				used = i + 1
				break
			}
		}
		room := h - used
		if len(m.vis) > 0 {
			used++ // a finished day keeps a line between its rows and the moment
			room--
		}
		if room >= len(moment) {
			at := used + (room-len(moment))/2
			for i, text := range moment {
				pad := max((w-ansi.StringWidth(text))/2, 0)
				lines[at+i] = strings.Repeat(" ", pad) + ansi.Truncate(text, w, "…")
			}
			moment = nil
		}
		if len(m.vis) == 0 && moment != nil && start < h {
			lines[start] = "  " + ansi.Truncate(m.keyed(m.emptyText(), m.colors().dim), max(w-2, 1), "…")
		}
	} else if len(m.vis) == 0 && start < h {
		lines[start] = "  " + ansi.Truncate(m.keyed(m.emptyText(), m.colors().dim), max(w-2, 1), "…")
	}
}

// carriedDay is the day every carried pick in Today was made, when they
// share one and the rule above them is drawn, so the rule says it once and
// the rows below it need not; "" otherwise.
func (m *Model) carriedDay(ruled func(int) bool) string {
	if m.at.list != kindToday || m.at.query != "" {
		return ""
	}
	day, shown := "", false
	for i, v := range m.vis {
		if !m.at.carried[v.id] {
			continue
		}
		shown = shown || ruled(i)
		pick := m.tree.Row(v.id).Fields[sigil.FieldToday]
		switch {
		case pick == "":
		case day == "":
			day = pick
		case pick != day:
			return ""
		}
	}
	if !shown {
		return ""
	}
	return day
}

// todayRule is the line between the day's own rows and the picks carried
// from an earlier day, naming that day when they share one.
func (m *Model) todayRule(w int) string {
	rule := max(w-4, 1)
	if m.carriedRule == "" {
		return "  " + strings.Repeat("─", rule)
	}
	label := " carried from " + dayWords(m.carriedRule, m.today()) + " "
	if ansi.StringWidth(label)+4 > rule {
		return "  " + strings.Repeat("─", rule)
	}
	return "  ──" + label + strings.Repeat("─", rule-2-ansi.StringWidth(label))
}

// dayRule is the line above the first row of a day in a list read by when
// its rows changed: the day, and how many of its rows are done when all of
// them are, as `── Tue Nov 24 · 7 done ──`. It counts the day's rows that
// follow, which in a list ordered newest first are the day's rows.
func (m *Model) dayRule(w, i int, dayOf func(int) string) string {
	day := dayOf(i)
	n, done := 0, true
	for j := i; j < len(m.vis) && dayOf(j) == day; j++ {
		n++
		done = done && m.tree.Row(m.vis[j].id).Fields[sigil.FieldState] == sigil.Done
	}
	label := " " + dayHeading(day, m.today())
	if done {
		label += " · " + strconv.Itoa(n) + " done"
	}
	label += " "
	rule := max(w-4, 1)
	if ansi.StringWidth(label)+4 > rule {
		label = " " + dayHeading(day, m.today()) + " "
	}
	if ansi.StringWidth(label)+4 > rule {
		return "  " + strings.Repeat("─", rule)
	}
	return "  ──" + label + strings.Repeat("─", rule-2-ansi.StringWidth(label))
}

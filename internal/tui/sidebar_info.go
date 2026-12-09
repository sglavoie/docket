package tui

import (
	tea "charm.land/bubbletea/v2"
	"cmp"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/sigil"
	"math"
	"strconv"
	"strings"
)

// sideInfo is what an entry says at its right edge: a count, a finished
// day, or a project's deadline mark and age, each in its column. It starts
// at its first mark: the blank cells before one are the label's to use, and
// the line pads the info to the right edge, which keeps the columns.
func (m *Model) sideInfo(e entry, cols projectCols) string {
	switch {
	case e.kind == kindProject:
		mark := ""
		switch e.due {
		case 2:
			// Bold as well, so overdue is not told by colour alone.
			mark = m.colors().alert + sgrBold + "@" + sgrReset
		case 1:
			mark = m.colors().warn + "@" + sgrReset
		}
		age := projectAge(e)
		if age != "" {
			style := ageStyle(m.colors(), int64(e.age))
			// One mark speaks for an entry: a deadline outranks an age,
			// which then stays dim beside it.
			if e.idle || mark != "" {
				style = m.colors().dim
			}
			age = style + age + sgrReset
		}
		if cols.packed {
			if mark != "" && age != "" {
				mark += " "
			}
			return mark + age
		}
		info := ""
		if cols.mark {
			info = cmp.Or(mark, " ")
			if cols.age > 0 {
				info += " "
			}
		}
		info += strings.Repeat(" ", cols.age-ansi.StringWidth(age)) + age
		return strings.TrimLeft(info, " ")
	case e.count > 0:
		return sideCount(m.colors(), e)
	case e.done:
		// A finished day is told from one with nothing picked.
		return m.colors().dim + "✓" + sgrReset
	}
	return ""
}

// countFrom is the count past which Waiting and Stale say only that they
// hold more than it, as `99+`.
const countFrom = 99

// sideCount is a list's count. The Inbox and Today hold what is the user's
// to do, so theirs are in the text colour; Waiting and Stale hold what is
// not, so theirs are dim, and past countFrom say only `99+`, since a
// number that large is read as a debt and not as a count. The list's own
// header gives it exactly.
func sideCount(c palette, e entry) string {
	switch e.kind {
	case kindWaiting, kindStale:
		n := strconv.Itoa(e.count)
		if e.count > countFrom {
			n = strconv.Itoa(countFrom) + "+"
		}
		return c.dim + n + sgrReset
	}
	return c.text + strconv.Itoa(e.count) + sgrReset
}

// ageCalm is the age, in days, an age stays dim below: the Stale rule, so
// work touched within a fortnight raises nothing.
const ageCalm = 14

// ageRed is the age, in days, an age is drawn red from.
const ageRed = 42

// ageStyle draws an age in days on a fixed scale, so a sidebar of young
// projects stays quiet however one compares with another: dim below
// ageCalm, then the text colour warming smoothly through pale yellow,
// yellow and orange to red at ageRed and past it. Only work left alone for
// weeks is coloured, and so the eye finds it.
func ageStyle(c palette, age int64) string {
	if age < ageCalm {
		return c.dim
	}
	t := min(max(float64(age-ageCalm)/float64(ageRed-ageCalm), 0), 1)
	at := t * float64(len(c.ages)-1)
	i := min(int(at), len(c.ages)-2)
	f := at - float64(i)
	from, to := c.ages[i], c.ages[i+1]
	ch := func(k int) string {
		return strconv.Itoa(int(math.Round(from[k] + (to[k]-from[k])*f)))
	}
	return "\x1b[38;2;" + ch(0) + ";" + ch(1) + ";" + ch(2) + "m"
}

// sideFit is the width the sidebar needs: its widest entry, so each count
// stays beside the name it counts, and never narrower than sidebarCols.
func (m *Model) sideFit() int {
	w := sidebarCols
	cols := m.projectColumns()
	for _, e := range m.side {
		need := 2 + ansi.StringWidth(e.label)
		if info := ansi.StringWidth(m.sideInfo(e, cols)); info > 0 {
			need += 1 + info
		}
		w = max(w, need)
	}
	if m.parked > 0 {
		w = max(w, 2+len(parkedLabel(m.parked)))
	}
	if m.syncNote != "" {
		w = max(w, 2+ansi.StringWidth(m.syncNote))
	}
	return min(w, sidebarAlone)
}

// sideView draws the sidebar at exactly w columns and h rows, and places
// the caret when a project's name is being typed in its entry.
func (m *Model) sideView(w, h int) ([]string, *tea.Cursor) {
	type line struct {
		text  string
		sel   bool
		entry bool // a destination, which a marker counts when it is hidden
		caret int  // the caret's column plus one, on the line that holds it
	}
	var lines []line
	at := make([]int, len(m.side)) // each entry's first line
	cols := m.projectColumns()
	for i, e := range m.side {
		// The filters the user saved are a group of their own, set apart
		// from the four lists every outline has.
		if e.kind == kindProjects || (e.kind == kindFilter && m.side[i-1].kind != kindFilter) {
			lines = append(lines, line{})
		}
		at[i] = len(lines)
		sel := e.same(m.sel)
		if ed := m.edit; ed != nil && ed.side && e.kind == kindProject && e.id == ed.row {
			// The name being typed takes the entry's place, wrapped to the
			// sidebar, with what the line makes of it so far in colour.
			room := max(w-2, 1)
			l := ed.wrapped(room, m.styler(surfaceRow))
			p := l.pos[ed.caret]
			for n, text := range l.lines {
				at := 0
				if n == p.y {
					at = 2 + p.x + 1
				}
				text = m.tint(m.colors().accent+"▌"+sgrReset+" "+text, w, m.colors().cursor)
				lines = append(lines, line{text: text, sel: true, entry: n == 0, caret: at})
			}
			continue
		}
		info := m.sideInfo(e, cols)
		if e.kind == kindProject && ansi.StringWidth(e.label) > w-3-ansi.StringWidth(info) {
			// The columns never cost a name: one they would cut packs its
			// marks to the right edge instead.
			info = m.sideInfo(e, projectCols{packed: true})
		}
		gutter := " "
		if sel {
			gutter = m.colors().dim + "▌" + sgrReset
			if m.sideFocus {
				gutter = m.colors().accent + "▌" + sgrReset
			}
		}
		room := w - 2 - ansi.StringWidth(info)
		if info != "" {
			room--
		}
		label := ansi.Truncate(e.label, max(room, 1), "…")
		pad := strings.Repeat(" ", max(w-2-ansi.StringWidth(label)-ansi.StringWidth(info), 0))
		color, mark := "", " "
		if e.kind == kindProject {
			color = m.projectColor(m.tree.Row(e.id))
			if m.pinned(e.id) {
				// The pin takes the blank column, so no name moves or narrows.
				mark = m.colors().accent + "^" + sgrReset
			}
		}
		switch {
		case sel:
			label = color + sgrBold + label + sgrReset
		case color != "":
			label = color + label + sgrReset
		}
		text := gutter + mark + label + pad + info
		if sel && m.sideFocus {
			text = m.tint(text, w, m.colors().cursor)
		}
		lines = append(lines, line{text: text, sel: sel, entry: true})
	}
	if m.parked > 0 {
		// A parked project has no entry, so the count stands for it while
		// the pane is inside one.
		gutter, here := " ", false
		if r := m.tree.Row(m.sel.id); m.sel.kind == kindProject && r != nil && r.Fields[sigil.FieldState] == sigil.Parked {
			gutter, here = m.colors().dim+"▌"+sgrReset, true
		}
		text := gutter + " " + m.colors().dim + parkedLabel(m.parked) + sgrReset
		lines = append(lines, line{}, line{text: text, sel: here})
	}
	// The last word on sync is the sidebar's last line whatever is scrolled:
	// a pass that failed is an alarm, and an alarm out of sight is none.
	var foot []line
	if m.syncNote != "" {
		style := m.colors().dim
		if m.syncFailed {
			style = m.colors().alert
		}
		foot = []line{{}, {text: "  " + style + ansi.Truncate(m.syncNote, w-2, "…") + sgrReset}}
	}
	if len(lines)+len(foot) <= h || h < sidebarFootFrom {
		// Everything fits, or the sidebar is too short to give two rows up.
		lines, foot = append(lines, foot...), nil
	}
	whole := h
	h -= len(foot)

	// Keep the selection in view when the list is taller than the pane, and
	// off the last row while more follows, which a marker takes.
	off, sel := 0, -1
	for i, l := range lines {
		if l.sel {
			sel = i
		}
		if l.sel && len(lines) > h && i >= h-1 {
			off = max(min(i-h/2, len(lines)-h), 0)
		}
	}
	if s := &m.sideScroll; s.pinned && len(lines) > h {
		// Scrolled by Ctrl+E, Ctrl+Y or a z key, the list stays put while
		// the selection is in view, and moves only as far as to show it.
		off = max(0, min(s.top, len(lines)-h))
		if lo, hi := sideSpan(off, h, len(lines)); sel >= 0 && sel < lo {
			off = max(sel-1, 0)
		} else if sel > hi {
			off = max(0, min(sel-h+2, len(lines)-h))
		}
	}
	m.sideScroll.top, m.sideScroll.height, m.sideScroll.lines, m.sideScroll.at = off, h, len(lines), at
	// What is scrolled out of sight is counted at the edge it left by.
	hidden := func(from, to int) string {
		n := 0
		for _, l := range lines[from:to] {
			if l.entry {
				n++
			}
		}
		return strconv.Itoa(n)
	}
	if h >= 3 && off > 0 {
		lines[off] = line{text: "  " + m.colors().dim + "↑ " + hidden(0, off+1) + sgrReset}
	}
	if last := off + h - 1; h >= 3 && last < len(lines)-1 {
		lines[last] = line{text: "  " + m.colors().dim + "↓ " + hidden(last, len(lines)) + sgrReset}
	}
	out := make([]string, whole)
	var caret *tea.Cursor
	for i := range out {
		text := ""
		if i >= h {
			text = foot[i-h].text
		} else if off+i < len(lines) {
			text = lines[off+i].text
			if at := lines[off+i].caret; at > 0 {
				caret = tea.NewCursor(min(at-1, w-1), i)
				caret.Shape = tea.CursorBar
				if m.edit.normal {
					caret.Shape = tea.CursorBlock
				}
			}
		}
		out[i] = text + strings.Repeat(" ", max(w-ansi.StringWidth(text), 0))
	}
	return out, caret
}

// parkedLabel says what the sidebar's last count counts: projects, since a
// parked task inside an active project is not in it.
func parkedLabel(n int) string {
	if n == 1 {
		return "1 parked project"
	}
	return strconv.Itoa(n) + " parked projects"
}

// sideScroll is how the sidebar was last drawn, for the keys that scroll it.
type sideScroll struct {
	pinned bool  // scrolled by a key, so the list no longer centres itself
	top    int   // the first line drawn
	height int   // the lines the list has, under any sync line
	lines  int   // the lines of the whole list
	at     []int // each entry's first line
}

// sideSpan is the first and last line a list scrolled to off shows a
// destination on: a scrolled edge holds the count of what it hides.
func sideSpan(off, h, lines int) (int, int) {
	lo, hi := off, off+h-1
	if h >= 3 && off > 0 {
		lo++
	}
	if h >= 3 && hi < lines-1 {
		hi--
	}
	return lo, hi
}

// sideNudge scrolls a sidebar taller than its pane by lines, down for
// more, as Ctrl+E and Ctrl+Y do. The selection stays until it would leave
// the pane, and then goes to the nearest destination still shown.
func (m *Model) sideNudge(by int) {
	s := &m.sideScroll
	if s.lines <= s.height || len(s.at) != len(m.side) {
		return
	}
	s.pinned = true
	s.top = max(0, min(s.top+by, s.lines-s.height))
	lo, hi := sideSpan(s.top, s.height, s.lines)
	at := m.sideAt()
	if at >= 0 && s.at[at] >= lo && s.at[at] <= hi {
		return
	}
	next := -1
	for i, line := range s.at {
		if line >= lo && line <= hi && (next < 0 || by < 0) {
			next = i // the first shown going down, the last going up
		}
	}
	if next >= 0 && next != at {
		m.open(m.side[next])
	}
}

// sidePlace draws the selection at the top, middle or bottom of a sidebar
// taller than its pane, as zt, zz and zb do among the rows.
func (m *Model) sidePlace(where string) {
	s := &m.sideScroll
	at := m.sideAt()
	if s.lines <= s.height || at < 0 || at >= len(s.at) || !strings.Contains("tzb", where) || len(where) != 1 {
		return
	}
	line := s.at[at]
	switch where {
	case "t":
		s.top = line - 1 // the line above holds the count of what is hidden
	case "z":
		s.top = line - s.height/2
	default:
		s.top = line - s.height + 2
	}
	s.top, s.pinned = max(0, min(s.top, s.lines-s.height)), true
}

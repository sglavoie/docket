package tui

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"strconv"
	"strings"
	"time"
)

// dim recedes an ancestor kept only to place a match, and a closed row that
// is fading.
func (d *rowDraw) dim() {
	if d.at.query != "" && !d.at.matched[d.r.ID] {
		for i := range d.words {
			italic := strings.HasSuffix(d.words[i].style, sgrItalic)
			d.words[i].style = d.colors().dim
			if italic {
				d.words[i].style += sgrItalic
			}
		}
	}
	if fade := d.closedFade(d.r); fade != "" && !d.onCursor && !d.picked[d.r.ID] {
		for i := range d.words {
			if rest, ok := strings.CutPrefix(d.words[i].style, d.colors().dim); ok {
				d.words[i].style = fade + rest
			}
		}
	}
}

// barCells is how many cells a heading's progress bar takes.
const barCells = 5

// progressBar draws how much of a heading is done: a cell filled in dim for
// each fifth of its tasks done, the rest faint, so the headings of a
// project are compared down the pane without reading a number. While a row
// under it is lit as done, the filled edge is lit in the accent, so the
// heading is seen to move.
func (m *Model) progressBar(id string, done, total int) string {
	c := m.colors()
	filled := (done*barCells + total/2) / total
	if done > 0 && filled == 0 {
		filled = 1 // something done is never drawn as nothing
	}
	if done < total && filled == barCells {
		filled = barCells - 1 // nor is something left drawn as all done
	}
	edge := c.dim
	if m.closeFrame > 0 && filled > 0 && m.litUnder(id) {
		edge = c.accent
	}
	var b strings.Builder
	if filled > 0 {
		b.WriteString(c.dim + strings.Repeat("━", filled-1) + edge + "━")
	}
	b.WriteString(c.guide + strings.Repeat("─", barCells-filled) + sgrReset)
	return b.String()
}

// litUnder reports a row lit as just done somewhere under id.
func (m *Model) litUnder(id string) bool {
	for lit := range m.flashed {
		for p := m.tree.Row(lit).Parent; p != ""; p = m.tree.Row(p).Parent {
			if p == id {
				return true
			}
		}
	}
	return false
}

// closedFadeDays is how many days a closed row takes to recede fully, and
// closedFadeMax how far from dim toward the pane it goes by then.
const (
	closedFadeDays = 28
	closedFadeMax  = 0.5
)

// closedFade is the colour a done or canceled row is drawn in in place of
// dim: dim on the day it closed, receding toward the pane day by day after,
// so a project reads as the work it has left and what was finished lately
// still shows. It is "" for a row that is not closed or closed today. The
// cursor's row and a selected one keep dim, so they read where they stand.
func (m *Model) closedFade(r *outline.Row) string {
	switch r.Fields[sigil.FieldState] {
	case sigil.Done, sigil.Canceled:
	default:
		return ""
	}
	days := (m.now() - m.changedAt(r.ID)) / (24 * time.Hour).Milliseconds()
	if days < 1 {
		return ""
	}
	c := m.colors()
	by := closedFadeMax * min(float64(days)/closedFadeDays, 1)
	return towards(rgbOfSGR(c.dim), c.ground, by)
}

// listCells is what Waiting, Stale and review say of a row in the columns
// at the pane's right edge, so it is read down the list as the sidebar's
// ages are: the age, and in review the tasks left and how many are ready
// before it. An empty cell holds its column.
func (m *Model) listCells(r *outline.Row, quiet bool) []word {
	switch m.at.list {
	case kindWaiting:
		age := days(m.listAge(r))
		if r.Fields[sigil.FieldState] == sigil.Waiting {
			age += " waiting"
		}
		return []word{{m.colors().dim, age}}
	case kindStale:
		// The age reads on the sidebar's fixed scale.
		style := ageStyle(m.colors(), m.listAge(r)/(24*time.Hour).Milliseconds())
		if quiet {
			style = m.colors().dim
		}
		return []word{{style, days(m.listAge(r))}}
	case kindReview:
		// A project parked or closed during the review has no line left.
		st, active := m.stats[r.ID]
		if !active {
			return nil
		}
		// Beside what is left, how much of it can be started now; a project
		// with work left and none of it ready is the one to look into.
		left := word{m.colors().dim, strconv.Itoa(st.open) + " to do"}
		ready := word{m.colors().dim, strconv.Itoa(st.ready) + " ready"}
		switch {
		case st.idle:
			left, ready = word{}, word{m.colors().dim, "∅"}
		case st.ready == 0:
			ready = word{m.colors().warn, "none ready"}
		}
		// The age reads as the sidebar draws it: none for a project touched
		// today, and against the oldest project otherwise.
		age := word{}
		if st.age > 0 {
			age = word{ageStyle(m.colors(), int64(st.age)), strconv.Itoa(st.age) + "d"}
		}
		return []word{left, ready, age}
	}
	return nil
}

// listColumns sets how wide each column at the pane's right edge is: as
// wide as its widest cell among the rows the list holds. It leaves none
// when the text would be left fewer than minText columns beside them.
func (m *Model) listColumns(w int) {
	m.colW = nil
	var widths []int
	for _, v := range m.vis {
		for i, c := range m.listCells(m.tree.Row(v.id), false) {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], ansi.StringWidth(c.text))
		}
	}
	if len(widths) == 0 {
		return
	}
	widest := 0
	for _, v := range m.vis {
		widest = max(widest, v.depth)
	}
	if w-(m.numberCols()+4+2*widest)-columnsWidth(widths) >= minText {
		m.colW = widths
	}
}

// minText is the least room the text of a listed row keeps beside the
// columns at the right edge.
const minText = 16

// columnsWidth is what the columns take from a line, with the gap that
// keeps them off the text and apart from one another.
func columnsWidth(widths []int) int {
	if len(widths) == 0 {
		return 0
	}
	n := 2 * len(widths)
	for _, w := range widths {
		n += w
	}
	return n
}

// columns draws a row's cells, each right-aligned in its column.
func (m *Model) columns(cells []word) string {
	out := ""
	for i, w := range m.colW {
		c := word{}
		if i < len(cells) {
			c = cells[i]
		}
		out += strings.Repeat(" ", 2+w-ansi.StringWidth(c.text))
		if c.text != "" {
			out += c.style + c.text + sgrReset
		}
	}
	return out
}

// wrap lays words out in lines of at most width columns. A word wider than
// a line is cut across lines, since nothing may be lost.
func wrap(words []word, width int) []string {
	lines := []string{""}
	used := 0
	link := ""
	put := func(w word) {
		if used > 0 {
			lines[len(lines)-1] += " "
			used++
		}
		text := w.text
		if w.style != "" {
			text = w.style + w.text + sgrReset
		}
		if link != "" {
			// Every piece of an address carries the whole of it, so one
			// broken across lines still opens.
			text = ansi.SetHyperlink(link) + text + ansi.ResetHyperlink()
		}
		lines[len(lines)-1] += text
		used += ansi.StringWidth(w.text)
	}
	for _, w := range words {
		link = linkOf(w.text)
		// A separator belongs between fields on the same line.
		if field, ok := strings.CutPrefix(w.text, "· "); ok {
			if used > 0 && used+1+ansi.StringWidth(w.text) > width {
				lines, used = append(lines, ""), 0
			}
			if used == 0 {
				w.text = field
			}
		}
		for ansi.StringWidth(w.text) > width {
			// Fill what is left of this line, or start a new one.
			room := width - used
			if used > 0 {
				room--
			}
			if room < 1 {
				lines, used = append(lines, ""), 0
				continue
			}
			head := ansi.Truncate(w.text, room, "")
			if head == "" {
				// A character wider than the room left.
				lines, used = append(lines, ""), 0
				if width < 2 {
					break
				}
				continue
			}
			put(word{w.style, head})
			w.text = strings.TrimPrefix(w.text, head)
			lines, used = append(lines, ""), 0
		}
		need := ansi.StringWidth(w.text)
		if used > 0 && used+1+need > width {
			lines, used = append(lines, ""), 0
		}
		if w.text != "" {
			put(w)
		}
	}
	if n := len(lines); n > 1 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// linkSchemes are the addresses a row draws as links: the web, a Mail
// message, and a file named by its URL.
var linkSchemes = []string{"https://", "http://", "message://", "file://"}

// linkOf is the address a word is, without the punctuation a sentence
// leaves after it, or nothing.
func linkOf(w string) string {
	for _, scheme := range linkSchemes {
		if strings.HasPrefix(w, scheme) {
			return strings.TrimRight(w, ".,;:!?)")
		}
	}
	return ""
}

// pathOf is the file a word names, as an absolute path or one from the home
// folder, without the punctuation a sentence leaves after it, or nothing. It
// reads no disk, so drawing never waits on one.
func pathOf(w string) string {
	w = strings.TrimRight(w, ".,;:!?)")
	if len(w) < 2 || !(strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~/")) {
		return ""
	}
	return w
}

// whereFlat is where a row in a flat view lives: its project, or, when the
// pane is inside that project and the header already names it, the nearest
// heading over the row there. The project is given when it is the one named.
func (m *Model) whereFlat(r *outline.Row) (string, *outline.Row) {
	p := m.projectOf(r.ID)
	if p == nil || p.ID == r.ID {
		return "", nil
	}
	if here := m.projectOf(m.at.root); m.at.root == "" || here == nil || here.ID != p.ID {
		return p.Text(), p
	}
	for id := r.Parent; id != "" && id != m.at.root; {
		up := m.tree.Row(id)
		if up == nil {
			break
		}
		if name, heading := strings.CutSuffix(up.Text(), ":"); heading {
			return name, nil
		}
		id = up.Parent
	}
	return "", nil
}

// placeParts names a place from the project down. A heading drops its
// colon, as it does wherever else a path is written: the mark between two
// names already says one holds the other.
func (m *Model) placeParts(p place) []string {
	switch {
	case p.list != "":
		name := p.list
		if focusList(name) {
			name = pickWords(name)
		}
		return []string{strings.ToUpper(name[:1]) + name[1:]}
	case p.root == "":
		return []string{"Projects"}
	}
	var parts []string
	for id := p.root; id != ""; {
		r := m.tree.Row(id)
		if r == nil {
			break
		}
		name := shownText(r.Text())
		if short := strings.TrimSuffix(name, ":"); short != "" {
			name = short
		}
		parts = append([]string{name}, parts...)
		id = r.Parent
	}
	return parts
}

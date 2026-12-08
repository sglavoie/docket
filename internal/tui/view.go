package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

func (m *Model) size() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

// numberCols is the width :numbers takes at the left of the pane: the
// digits of the last row's place and a blank, and never under three.
func (m *Model) numberCols() int {
	if !m.numbers {
		return 0
	}
	return max(len(strconv.Itoa(len(m.vis)))+1, 3)
}

// stateGlyph is the one column that says what a row is. A note shows its
// fold, or a dot when it has none; a task shows its state, and a folded task counts its
// children after its text instead.
func (m *Model) stateGlyph(state string, kids int, folded bool) string {
	switch state {
	case sigil.Open:
		return "○"
	case sigil.Doing:
		return m.colors().accent + "●" + sgrReset
	case sigil.Waiting:
		return m.colors().warn + "◔" + sgrReset
	case sigil.Done:
		return m.colors().dim + "✓" + sgrReset
	case sigil.Canceled:
		return m.colors().dim + "✕" + sgrReset
	case sigil.Parked:
		return m.colors().dim + "◌" + sgrReset
	}
	switch {
	case kids == 0:
		return m.colors().dim + "·" + sgrReset
	case folded:
		return m.colors().dim + "▸" + sgrReset
	}
	return m.colors().dim + "▾" + sgrReset
}

// todayMark follows a row picked for Today wherever it is drawn but there.
const todayMark = "★"

// bodyMark follows the text of a row with a body.
const bodyMark = "≡"

// isFolded reports a row drawn folded. A filter reads its own folds, not the
// outline's, so a fold made outside it never hides a match; a flat filter
// has none.
func (m *Model) isFolded(id string) bool {
	if m.at.query != "" {
		return !m.at.flat && m.at.folds[id]
	}
	return m.folded[id]
}

// word is one styled word of a row. A row is drawn as words so that it can
// wrap at any of them and keep each word's colour on every line.
type word struct {
	style, text string
}

// rowDraw is one row while its words are gathered.
type rowDraw struct {
	*Model
	r        *outline.Row
	l        sigil.Line
	day      string // today
	isToday  bool   // the pane is Today
	onCursor bool
	flatView bool
	quiet    bool // dimmed whole, raising no alarm
	starred  bool // picked for Today
	marking  bool // drawn with what the filter found in it
	words    []word
}

// rowWords is a row's text followed by its fields, each spelled with the
// sigil that writes it, then what the view adds: the children a task hides,
// and in a flat view its project. What a list says of a row in columns at
// the right edge follows it only when the pane has no room for them. A closed or parked row is dimmed
// whole and raises no alarm.
func (m *Model) rowWords(r *outline.Row, onCursor, flat bool) []word {
	l := sigil.FromFields(r.Fields)
	d := &rowDraw{
		Model: m, r: r, l: l, onCursor: onCursor, flatView: flat,
		day:     m.today().Format("2006-01-02"),
		isToday: m.at.list == kindToday,
		quiet:   l.Closed() || l.State == sigil.Parked || l.Later(m.today()),
		marking: m.at.matched[r.ID] && len(m.at.marks) > 0,
	}
	d.starred = isPicked(r.Fields, l, d.day)
	if d.isToday && !d.starred && (l.StartOn(m.today()) != d.day || l.State == "") {
		// Today holds its rows until it is opened again, so one unpicked
		// there recedes where it sits.
		d.quiet = true
	}
	if m.at.query == "" && r.Parent != "" && m.elsewhere(r.ID) {
		// A row not of the context the user is in is shown only to place
		// one that is, or because it changed on screen: it recedes. A
		// project keeps its look, and a filter shows its rows as found.
		d.quiet = true
	}
	d.addText()
	d.addProgress()
	d.addMarks()
	d.addDates()
	d.addTags()
	d.addTimes()
	d.addLinks()
	d.addHidden()
	if flat {
		d.addPlace()
	}
	d.dim()
	return d.words
}

func (d *rowDraw) add(style, text string) { d.words = append(d.words, word{style, text}) }

// tone is a style, unless the row is dimmed whole.
func (d *rowDraw) tone(style string) string {
	if d.quiet {
		return d.colors().dim
	}
	return style
}

// addProject names the row's project in its colour, except in the lists read
// by age. Its dot stays dim and wraps with the name.
func (d *rowDraw) addProject() {
	if where, project := d.whereFlat(d.r); where != "" {
		aged := d.at.list == kindWaiting || d.at.list == kindStale
		if color := d.projectColor(project); color != "" && !d.quiet && !aged {
			where = color + where
		}
		d.add(d.colors().dim, "· "+where)
	}
}

// heading reports a row ending in a colon.
func (d *rowDraw) heading() bool { return strings.HasSuffix(d.l.Text, ":") }

// textStyle is how the row's text is drawn. A heading and a project carry
// the outline's shape: a heading is drawn bold in the accent colour, a
// project bold. A heading with every task under it done has nothing left to
// say, so it keeps its weight and gives up its colour.
func (d *rowDraw) textStyle() string {
	under := d.totals[d.r.ID].under
	// A project is drawn in its own colour, so it is known wherever it is.
	if color := d.projectColor(d.r); color != "" && !d.heading() {
		return color + sgrBold
	}
	switch {
	case d.heading() && under.total > 0 && under.done == under.total:
		return d.colors().dim + sgrBold
	case d.heading():
		return d.colors().accent + sgrBold
	case d.r.Parent == "" || d.onCursor:
		return sgrBold
	}
	return ""
}

// triggerWords is how many of a title's words are its trigger: those up to
// and including the first that ends in :: after other characters, when a
// word follows it. `after lunch:: open the form` has two; a title with no
// such word, or ending in it, has none.
func triggerWords(words []string) int {
	for i, w := range words[:max(len(words)-1, 0)] {
		if len(w) > 2 && strings.HasSuffix(w, "::") {
			return i + 1
		}
	}
	return 0
}

// shownText is a title as it reads wherever it is quoted: a trigger's ::
// as the one colon its row draws.
func shownText(text string) string {
	words := strings.Fields(text)
	n := triggerWords(words)
	if n == 0 {
		return text
	}
	words[n-1] = strings.TrimSuffix(words[n-1], ":")
	return strings.Join(words, " ")
}

// addText is the context, the text and the mark of a body. A match is drawn
// with what the filter found in it.
func (d *rowDraw) addText() {
	var marked map[int]bool
	if d.marking {
		marked = markWords(d.l.Text, d.at.marks)
	}
	mark, body := d.colors().accent+sgrUnderline, d.textStyle()
	// A context leads the text, so where the work is done is read first. It
	// is told apart by colour as a tag is.
	if d.l.Context != "" {
		style := d.tone(d.tagColor(d.l.Context))
		if d.marking && markContext(d.l.Context, d.at.marks) {
			style = mark
		}
		d.add(style, "["+d.l.Context+"]")
	}
	words := strings.Fields(d.l.Text)
	trigger := triggerWords(words)
	for i, w := range words {
		style := d.tone(body)
		if marked[i] {
			style = mark + body
		}
		if i < trigger {
			// The trigger is set apart in italic, its :: drawn as one colon.
			style += sgrItalic
			if i == trigger-1 {
				w = strings.TrimSuffix(w, ":")
			}
		}
		d.add(style, w)
	}
	if text := d.r.Fields[fieldBody]; text != "" {
		// A row with a body says so; a match found only there is drawn on it.
		style := d.colors().dim
		if d.marking && len(marked) == 0 && markBody(text, d.at.marks) {
			style = mark
		}
		d.add(style, bodyMark)
	}
}

// addProgress says how much of a heading is done.
func (d *rowDraw) addProgress() {
	if under := d.totals[d.r.ID].under; d.heading() && under.total > 0 {
		d.add("", d.progressBar(d.r.ID, under.done, under.total))
		d.add(d.colors().dim, fmt.Sprintf("%d/%d", under.done, under.total))
	}
}

// addMarks is the flag, the pin and the pick.
func (d *rowDraw) addMarks() {
	if d.l.Flag {
		// The alert colour is kept for alarms, overdue and not written, so a
		// list of flags never reads as one. Bold keeps it seen.
		d.add(d.tone(d.colors().warn+sgrBold), "!")
	}
	if d.l.Pin {
		// ^ toggles the pin, so the row says which way the key will go.
		d.add(d.tone(d.colors().accent), "^")
	}
	if d.starred && !d.isToday {
		// t toggles the pick, so the row says which way the key will go.
		// Today itself holds nothing else, and says it of no row.
		d.add(d.tone(d.colors().accent), todayMark)
	}
}

// addDates is the deadline, the start and the repeat.
func (d *rowDraw) addDates() {
	if d.l.Due != "" {
		label, days := sigil.DueLabel(d.l.Due, d.today())
		style := d.colors().dim
		// The colours the sidebar marks a project with, so the row behind
		// its mark is found: overdue is bold too, not told by colour alone.
		switch {
		case days < 0:
			style = d.colors().alert + sgrBold
		case days <= dueSoonDays:
			style = d.colors().warn
		}
		// A label such as "@Nov 20" stays in one piece.
		d.add(d.tone(style), label)
	}
	d.addBorrowed()
	if d.isToday {
		d.addProject()
	}
	// Today already names its day. Waiting spells out a follow-up's next day.
	start := d.l.StartOn(d.today())
	if d.at.list == kindWaiting && d.l.FollowsUp() && start != "" {
		style := d.colors().text
		if start == d.day {
			style = d.colors().warn
		}
		d.add(style, "· Follow up "+byDay(start, d.today()))
	} else if start != "" && (start != d.day || !d.isToday) {
		label, _ := sigil.DueLabel(start, d.today())
		d.add(d.colors().dim, "@"+label)
	}
	if d.l.Every != "" {
		d.add(d.colors().dim, "*"+d.l.Every)
	}
}

// addBorrowed says the deadline a task borrows from the work waiting on it,
// dim, so it is not read as one typed; past, in the warning colour, what can
// no longer land.
func (d *rowDraw) addBorrowed() {
	b, ok := d.borrowed[d.r.ID]
	if !ok {
		return
	}
	via := ansi.Truncate(shownText(d.tree.Row(b.via).Text()), 20, "…")
	if b.due < d.day {
		d.add(d.tone(d.colors().warn), "· can't land "+via)
		return
	}
	d.add(d.colors().dim, "· due "+byDay(b.due, d.today())+" via "+via)
}

func (d *rowDraw) addTags() {
	for _, tag := range d.l.Tags {
		if d.marking && markTag(tag, d.at.marks) {
			d.add(d.colors().accent+sgrUnderline, "#"+tag)
			continue
		}
		if !d.isToday || d.onCursor {
			d.add(d.tone(d.tagColor(tag)), "#"+tag)
		}
	}
}

// addTimes says how long a row has been in hand, and when a filter that asks
// found it changed.
func (d *rowDraw) addTimes() {
	if d.l.State == sigil.Doing {
		// The row in hand says how long it has been in hand, as wall-clock
		// time from when it went doing: a duration today, a day before.
		if age, ok := d.doingAge(d.r.ID, d.l); ok {
			d.add(d.tone(age.style), age.text)
		}
	}
	if d.at.since != 0 && d.at.matched[d.r.ID] && !d.at.byDay {
		// A filter that asks when rows changed says when each one did.
		on := time.UnixMilli(d.sinceAt(d.r.ID)).In(d.today().Location()).Format("2006-01-02")
		mark := "~"
		if d.at.since == 'e' {
			mark = "~~"
		}
		d.add(d.colors().dim, mark+dayWords(on, d.today()))
	}
}

// addLinks names the row this one points at, and those pointing here.
func (d *rowDraw) addLinks() {
	if to := d.r.Fields[fieldLink]; to != "" {
		// A link names the row it points at as that row reads now.
		name := "gone"
		if d.live(to) {
			name = ansi.Truncate(shownText(d.tree.Row(to).Text()), 28, "…")
		}
		d.add(d.colors().dim, "→ "+name)
	}
	// A row others link to says so, so the way back is seen from it: the
	// one row by name, or how many.
	switch from := d.pointers[d.r.ID]; len(from) {
	case 0:
	case 1:
		d.add(d.colors().dim, "← "+ansi.Truncate(shownText(d.tree.Row(from[0]).Text()), 28, "…"))
	default:
		d.add(d.colors().dim, "← "+strconv.Itoa(len(from)))
	}
}

// addHidden counts the rows a row hides after its text: when folded, and
// always in a flat view, where nothing folds. A note that already says what
// it holds does not: a heading its progress, a project under review its
// tasks.
func (d *rowDraw) addHidden() {
	kids := len(d.tree.Children(d.r.ID))
	if d.at.query != "" && d.isFolded(d.r.ID) {
		kids = d.hides[d.r.ID] // a filter's fold hides only what the filter found
	}
	said := d.at.list == kindReview || d.heading() && d.totals[d.r.ID].under.total > 0
	if kids > 0 && (d.flatView || d.isFolded(d.r.ID)) && (d.l.State != "" || !said) {
		d.add(d.colors().dim, "+"+strconv.Itoa(kids))
	}
}

// addPlace is what a flat view says of a row: when an old pick was made, the
// columns the pane has no room for, and its project. Each thing keeps its
// dot, so a wrapped row never leaves one hanging at the end of a line.
func (d *rowDraw) addPlace() {
	// A pick an earlier day left undone says when it was made, unless the
	// rule above the carried picks already says it.
	if pick := d.r.Fields[sigil.FieldToday]; d.isToday && d.starred && pick != d.day && (pick != d.carriedRule || !d.at.carried[d.r.ID]) {
		d.add(d.colors().dim, "· picked "+dayWords(pick, d.today()))
	}
	if d.colW == nil {
		// Too narrow for columns, what they say follows the text.
		for _, c := range d.listCells(d.r, d.quiet) {
			if c.text != "" {
				d.add(c.style, "· "+c.text)
			}
		}
	}
	if !d.isToday {
		d.addProject()
	}
}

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
// ages are: the age, and in review the tasks left before it. An empty cell
// holds its column.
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
		left := word{m.colors().dim, strconv.Itoa(st.open) + " to do"}
		if st.idle {
			left.text = "∅"
		}
		// The age reads as the sidebar draws it: none for a project touched
		// today, and against the oldest project otherwise.
		age := word{}
		if st.age > 0 {
			age = word{ageStyle(m.colors(), int64(st.age)), strconv.Itoa(st.age) + "d"}
		}
		return []word{left, age}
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
		return []string{strings.ToUpper(p.list[:1]) + p.list[1:]}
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

// paneHeader says where the pane is: the place in the text colour under its
// dimmed ancestors, what it holds dimmed after it, a held filter in the
// accent colour since it hides rows, and the ruler at the right edge. A
// line too narrow for all of it gives up the ruler, then the rows above the
// place from the project down, since the place is what the pane shows.
func (m *Model) paneHeader(w int, ruler string) string {
	c := m.colors()
	parts := m.placeParts(m.at)
	summary := m.paneTotal.summary()
	if m.at.list == kindWaiting {
		// None of Waiting is the user's to do: it is waited on.
		summary = m.paneTotal.said(m.paneTotal.waiting, "waiting")
	}
	if m.at.list == kindUnlocked {
		summary = m.paneTotal.said(m.paneTotal.todo, "unlocked")
	}
	if m.at.root == inboxID && m.at.list == "" && m.at.query == "" {
		// The Inbox is emptied by filing, so it counts what the sidebar
		// counts beside it: every row in it not yet closed, notes too.
		summary = m.paneTotal.said(m.inboxLeft(), "to file")
	}
	if p := m.projectOf(m.at.root); p != nil && m.at.list == "" {
		// A project out of the sidebar says why, since nothing there marks it.
		switch state := p.Fields[sigil.FieldState]; state {
		case sigil.Parked, sigil.Done, sigil.Canceled:
			if summary != "" {
				state += " · " + summary
			}
			summary = state
		}
	}
	if m.at.list == kindReview && len(m.vis) > 0 {
		// A review is walked project by project, so it says how many there are.
		summary = strconv.Itoa(len(m.vis)) + " projects"
		if len(m.vis) == 1 {
			summary = "1 project"
		}
	}
	suffix := ""
	if m.at.query != "" {
		suffix = "  " + c.accent + "/ " + m.at.query + sgrReset
		if m.at.flat {
			suffix += c.dim + "  (flat)" + sgrReset
		}
	} else if m.hideClosed && m.at.list == "" {
		suffix = c.dim + "  · closed hidden" + sgrReset
	}
	if m.context != "" {
		suffix += c.dim + "  · [" + m.context + "]" + sgrReset
	}
	tail := ""
	if m.at.list == kindToday {
		tail = m.todaySummary(w - ansi.StringWidth(parts[0]+suffix))
	} else if summary != "" {
		tail = c.dim + "  · " + summary + sgrReset
	}
	if r := m.tree.Row(m.at.root); r != nil && r.Parent == "" && m.at.list == "" && m.at.query == "" && m.at.root != inboxID {
		// A project's header says when the work left in it lands, and
		// draws its own week, as Today's does, each when the line has room
		// for it whole.
		if text, atRisk := m.projectForecast(m.at.root); text != "" {
			gap, color := c.dim+"  · ", c.dim
			if tail != "" {
				gap = c.dim + " · "
			}
			if atRisk {
				color = c.warn
			}
			if part := gap + sgrReset + color + text + sgrReset; ansi.StringWidth(parts[0]+tail+suffix+part)+len(ruler)+2 <= w {
				tail += part
			}
		}
		if week := m.projectBars(m.at.root); week != "" {
			gap := c.dim + "  · " + sgrReset
			if tail != "" {
				gap = c.dim + " · " + sgrReset
			}
			if ansi.StringWidth(parts[0]+tail+suffix+gap+week)+len(ruler)+2 <= w {
				tail += gap + week
			}
		}
	}
	tail += suffix
	// The project, first of the parts, is named in its colour.
	color := ""
	if m.at.list == "" {
		color = m.projectColor(m.projectOf(m.at.root))
	}
	// The header with the first cut rows above the place left out.
	line := func(cut int) string {
		above := ""
		if cut > 0 {
			above = "… › "
		}
		for i, name := range parts[cut : len(parts)-1] {
			if cut+i == 0 && color != "" {
				name = color + name + sgrReset + c.dim
			}
			above += name + " › "
		}
		if above != "" {
			above = c.dim + above + sgrReset
		}
		place := parts[len(parts)-1]
		if len(parts) == 1 && color != "" {
			place = color + place + sgrReset
		}
		return above + place + tail
	}
	header := line(0)
	if gap := w - ansi.StringWidth(header) - ansi.StringWidth(ruler); ruler != "" && gap >= 2 {
		return header + strings.Repeat(" ", gap) + c.dim + ruler + sgrReset
	}
	for cut := 1; cut < len(parts) && ansi.StringWidth(header) > w; cut++ {
		header = line(cut)
	}
	return ansi.Truncate(header, w, "…") + sgrReset
}

// todaySummary keeps the remaining work and the cue for the next decision
// at the front. A deadline due today or overdue is then all it says; a calm
// day adds the secondary details, each only when it fits on the line in
// full.
func (m *Model) todaySummary(w int) string {
	c := m.colors()
	t := m.paneTotal
	onHold := t.todo - t.waiting - m.paneReady
	waitingOnly := t.todo > 0 && t.todo == t.waiting
	tail := ""
	switch {
	case waitingOnly:
		tail = c.dim + "  · " + sgrReset + strconv.Itoa(t.waiting) + " waiting"
	case t.todo > 0:
		tail = c.dim + "  · " + sgrReset + strconv.Itoa(m.paneReady) + " ready"
	case t.done > 0:
		tail = c.dim + "  · " + c.accent + "all " + strconv.Itoa(t.done) + " done" + sgrReset
	}
	room := w - ansi.StringWidth(tail)
	add := func(text, color string) {
		if text == "" {
			return
		}
		gap := " · "
		if tail == "" {
			gap = "  · "
		}
		if used := ansi.StringWidth(gap + text); used <= room {
			tail += c.dim + gap + sgrReset + color + text + sgrReset
			room -= used
		}
	}

	usual := ""
	if m.usualDay > 0 && !waitingOnly {
		usual = "usually " + strconv.Itoa(m.usualDay) + " a day"
	}
	deadline, deadlineColor, urgent := "", c.warn, false
	if len(m.near) > 0 {
		day := byDay(m.dueOf(m.near[0]), m.today())
		deadline, urgent = "next due "+day, day == "today"
		if m.overdue > 0 {
			deadline, deadlineColor = strconv.Itoa(m.overdue)+" overdue", c.alert
		}
	}
	if urgent {
		// A deadline due today or past is the one thing the day has to
		// say, so nothing else is said beside it: the rest waits for a
		// calm day with room for it.
		add(deadline, deadlineColor)
		return tail
	}
	if !waitingOnly && t.waiting > 0 {
		add(strconv.Itoa(t.waiting)+" waiting", c.dim)
	}
	if onHold > 0 {
		add(strconv.Itoa(onHold)+" on hold", c.dim)
	}
	add(deadline, deadlineColor)
	if t.todo > 0 && t.done > 0 {
		add(strconv.Itoa(t.done)+" done", c.dim)
	}
	if t.estimated && !waitingOnly {
		// The estimate is said as typed, and then at the user's own pace
		// when the log knows one; with no room for both, as typed.
		est := duration(t.minutes)
		if paced, ok := m.atYourPace(t.minutes); ok && ansi.StringWidth(" · "+est+" · ≈ "+duration(paced)+" at your pace") <= room {
			est += " · ≈ " + duration(paced) + " at your pace"
		}
		add(est, c.dim)
	}
	add(m.colliding(), c.dim)
	if m.unsized > 0 && !waitingOnly {
		add(strconv.Itoa(m.unsized)+" unsized", c.dim)
	}
	add(usual, c.dim)
	add(m.weekBars(), c.dim)
	return tail
}

// ruler is where the pane is among its rows, as Vim's ruler says it, given
// how many rows are drawn and whether the last of them is whole. It says
// nothing when every row is on screen.
func (m *Model) ruler(drawn int, whole bool) string {
	end := m.top + drawn
	if !whole {
		end--
	}
	switch {
	case m.top == 0 && end >= len(m.vis):
		return ""
	case m.top == 0:
		return "Top"
	case end >= len(m.vis):
		return "Bot"
	}
	return strconv.Itoa(min(m.top*100/max(len(m.vis)-drawn, 1), 99)) + "%"
}

// savedFilter reports whether a filter is saved under the name, or built in.
func (m *Model) savedFilter(name string) bool {
	m.scan()
	for _, f := range m.filters {
		if f.Name == name {
			return true
		}
	}
	return false
}

// moment is what the pane says, centred, when there is nothing left to do
// in it: an Inbox with everything filed, and a Today with every pick
// closed. Each is the end of a pass, and is seen as one; nil elsewhere.
func (m *Model) moment() []string {
	if m.at.query != "" || m.edit != nil {
		return nil
	}
	c := m.colors()
	date := c.dim + m.today().Format("Monday, January 2") + sgrReset
	switch {
	case len(m.vis) == 0 && m.at.list == "" && m.at.root == inboxID:
		return []string{
			c.accent + "✓" + sgrReset,
			c.text + "Everything is filed" + sgrReset,
			date,
			"",
			m.keyed("`a` captures a thought", c.dim),
		}
	case len(m.vis) > 0 && m.at.list == kindToday && m.paneTotal.todo == 0 && m.paneTotal.done > 0:
		return []string{
			c.accent + "✓" + sgrReset,
			date,
		}
	}
	return nil
}

func (m *Model) emptyText() string {
	switch {
	case m.at.query != "" && m.ask == nil:
		// A held filter is the one thing between the pane and its rows.
		return "Nothing matches. `Esc` drops the filter."
	case m.at.query != "":
		return "Nothing matches."
	case m.hidesForContext():
		return "Nothing here for [" + m.context + "]. `:context` alone shows every context."
	case m.at.list == kindToday && m.savedFilter("next"):
		// What could be done is where a day's picks come from.
		return "Nothing picked for today. `t` picks a row; `/next` lists what can be done."
	case m.at.list == kindToday && m.savedFilter("suggest"):
		return "Nothing picked for today. `t` picks a row; `/suggest` lists what could be."
	case m.at.list == kindToday:
		return "Nothing picked for today. Press `t` on a row to pick it."
	case m.at.list == kindWaiting:
		return "Nothing is waiting. Stamp a row `$waiting` to list it here."
	case m.at.list == kindUnlocked:
		return "No unlocked tasks to acknowledge."
	case m.at.list == kindStale:
		return "Nothing has gone stale."
	case m.at.list == kindReview:
		return "No active projects to review."
	case m.hideClosed && len(m.tree.Children(m.at.root)) > 0 && m.at.root != "":
		return "Nothing open here. `:closed` shows the closed rows."
	case m.at.root == inboxID:
		return "The Inbox is empty. Press `a` to capture a thought."
	case m.at.root == "":
		return "No projects yet. Press `o` to add one."
	}
	return "Nothing here yet. Press `o` to add a row."
}

// listAge is how long a row has waited, in Waiting, or sat untouched, in
// Stale, in milliseconds.
func (m *Model) listAge(r *outline.Row) int64 {
	if m.at.list == kindStale {
		return m.now() - r.Modified
	}
	return m.now() - m.changedAt(r.ID)
}

func days(ms int64) string {
	return strconv.FormatInt(ms/(24*time.Hour).Milliseconds(), 10) + "d"
}

// statusLine is the bottom row, the prompt's caret column, and any capture
// preview that needs the row above it.
func (m *Model) statusLine(w int, inlineResume string, listed bool) (string, int, string) {
	if m.ask != nil {
		return m.promptLine(w, listed)
	}
	right := ":help"
	if n := len(m.picked); n > 0 {
		// The keys now act on these rows, so the count is in the colour
		// their marks are drawn in and only the hint is dim.
		right = m.colors().accent + strconv.Itoa(n) + " selected" + sgrReset + m.colors().dim
		if m.sweep != "" {
			// A sweep is a mode, and a mode is said while it lasts.
			right += " · V keeps · Esc clears"
		} else {
			right += " · Esc clears"
		}
	}
	left := m.messageLine(inlineResume)
	if left == "" {
		// A standing hint is dimmed, so a message is seen to be one.
		if left = m.nextKeys(); left == "" {
			left = m.standingHint(w, inlineResume, listed)
		}
		if left != "" {
			left = m.colors().dim + left + sgrReset
		}
	}
	if m.edit != nil {
		right = ""
	}
	// What is typed and not yet complete sits at the right, as typed, and
	// is the last thing a narrow line gives up.
	pend := ansi.Truncate(m.pending(), w, "…")
	if pend == "" {
		left = ansi.Truncate(left, w, "…")
		gap := w - ansi.StringWidth(left) - ansi.StringWidth(right)
		if gap < 1 {
			return left, -1, ""
		}
		return left + strings.Repeat(" ", gap) + m.colors().dim + right + sgrReset, -1, ""
	}
	pw := ansi.StringWidth(pend)
	tail := ""
	if right != "" && ansi.StringWidth(left)+1+pw+2+ansi.StringWidth(right) <= w {
		tail = "  " + m.colors().dim + right + sgrReset
	}
	left = ansi.Truncate(left, max(w-pw-1-ansi.StringWidth(tail), 0), "…")
	gap := max(w-ansi.StringWidth(left)-pw-ansi.StringWidth(tail), 0)
	return left + strings.Repeat(" ", gap) + sgrBold + pend + sgrReset + tail, -1, ""
}

// messageLine is the message the status line holds, without the left-off
// note when the row already says it.
func (m *Model) messageLine(inlineResume string) string {
	msg := m.msg
	if inlineResume != "" {
		for _, lead := range []string{"Left off · ", "left off: "} {
			prefix := lead + inlineResume
			if msg == prefix {
				msg = ""
			} else if rest, ok := strings.CutPrefix(msg, prefix+" · "); ok {
				msg = rest
			}
		}
	}
	switch {
	case failing(msg):
		// What did not reach the disk or the sync folder is the one message
		// that must not pass for a confirmation.
		return m.drawKeys(msg, m.colors().alert)
	case msg != "" && m.msgResting():
		// A message read once rests in dim, so the line is quiet until
		// there is something new to say.
		return m.colors().dim + plainKeys(msg) + sgrReset
	}
	return m.drawKeys(msg, "")
}

// standingHint is what the status line says with no message and no key
// waiting. The hints are in order: the first whose turn it is and that has
// something to say is the one read.
func (m *Model) standingHint(w int, inlineResume string, listed bool) string {
	fixed := func(text string) func() string { return func() string { return text } }
	idle := m.edit == nil && !m.sideFocus && len(m.picked) == 0 && m.sweep == "" && m.pending() == ""
	for _, hint := range []struct {
		when bool
		say  func() string
	}{
		{m.edit != nil, func() string { return m.editHint(listed) }},
		// A body is reached from the first row. Only one that is there is
		// named: a hint on every first row would soon go unread.
		{idle && m.cursor == 0 && m.bodyRow() != "" && m.tree.Row(m.bodyRow()).Fields[fieldBody] != "",
			fixed("k edits its body")},
		// Where the row's work was left off, what to check before it is
		// delivered, and a first step too big or not written yet.
		{idle, func() string { return m.rowSays(inlineResume == "") }},
		// A long Stale list names the way to set it down.
		{idle && m.at.list == kindStale && m.at.query == "" && len(m.vis) > 0, fixed(staleHint)},
		{idle && m.at.list == kindUnlocked && m.unlocked[m.current()] != "",
			fixed(":ack clears the cue · t picks it for Today")},
		{m.sideFocus, func() string { return m.sideHint(w) }},
		{m.at.list == kindUnlocked && len(m.picked) > 0 && m.sweep == "" && m.pending() == "",
			fixed(":ack acknowledges the selection")},
	} {
		if hint.when {
			if text := hint.say(); text != "" {
				return text
			}
		}
	}
	return ""
}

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
	if m.at.list == kindToday {
		picked = " · picked for Today"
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
	if r == nil || !carried(r.Fields, sigil.FromFields(r.Fields), m.today().Format("2006-01-02")) {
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

// rowLines reuses the editing layout for height accounting and drawing. A
// listed row wraps short of its columns, so they stay clear on every line.
func (d *paneDraw) rowLines(i int) []string {
	if d.isTyped(i) {
		return d.editing.lines
	}
	return wrap(d.rowWords(d.tree.Row(d.vis[i].id), i == d.cursor, d.flatView), max(d.w-d.textX(i)-d.cols, 1))
}

// carriedRuled reports the first carried row: in Today a rule sets the day's
// own rows apart from the picks carried from an earlier day. It takes a line
// of its own, and only when the day has rows of its own above it.
func (d *paneDraw) carriedRuled(i int) bool {
	c := d.at.carried
	return d.at.list == kindToday && d.at.query == "" && i > 0 && c[d.vis[i].id] && !c[d.vis[i-1].id]
}

func (d *paneDraw) changedDay(i int) string { return d.dayOf(d.sinceAt(d.vis[i].id)) }

// dayRuled reports the first row of a day: a flat list ordered by when its
// rows changed reads in days, a rule naming each, so no row says it.
func (d *paneDraw) dayRuled(i int) bool {
	return d.at.byDay && (i == 0 || d.changedDay(i) != d.changedDay(i-1))
}

// rowHeight is how many lines a row takes, with the rule and body above it.
func (d *paneDraw) rowHeight(i int) int {
	n := len(d.rowLines(i))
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

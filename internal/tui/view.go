package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"strconv"
	"strings"
	"time"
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

// rowWords keeps the fields after the title and its marks in the outline.
// Lists and filters return them separately for alignment at the right edge.
func (m *Model) rowWords(r *outline.Row, onCursor, flat bool) (text, status []word) {
	l := sigil.FromFields(r.Fields)
	d := &rowDraw{
		Model: m, r: r, l: l, onCursor: onCursor, flatView: flat,
		day:     m.today().Format("2006-01-02"),
		isToday: m.at.list == kindToday,
		quiet:   l.Closed() || l.State == sigil.Parked || l.Later(m.today()),
		marking: m.at.matched[r.ID] && len(m.at.marks) > 0,
	}
	d.starred = isPicked(r.Fields, l, sigil.FieldToday, d.day)
	if m.unpicked(r.ID) {
		// A list holds its rows until it is opened again, so one unpicked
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
	titleEnd := len(d.words)
	d.addFocus()
	d.addDates()
	d.addTags()
	d.addTimes()
	d.addLinks()
	d.addHidden()
	if flat {
		d.addPlace()
	}
	d.dim()
	if flat || d.at.query != "" {
		return d.words[:titleEnd], d.words[titleEnd:]
	}
	return d.words, nil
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
// by age. Its separator stays dim.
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

// addProgress says how much of a heading is done, or of any row in focus.
func (d *rowDraw) addProgress() {
	if under := d.totals[d.r.ID].under; (d.heading() || focusList(d.at.list)) && under.total > 0 {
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

// addFocus names the focus lists a row is in, but in the list itself: gw and
// gm toggle them, so the row says which way the key will go.
func (d *rowDraw) addFocus() {
	for _, list := range focusLists {
		if list != d.at.list && d.pickedIn(list, d.r) {
			d.add(d.colors().dim, "· "+pickWords(list))
		}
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
// dim, so it is not read as one typed; past, or after the day the task may
// start, in the warning colour, what can no longer land.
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
	if start := d.startsAfter(d.r.ID); start != "" {
		d.add(d.tone(d.colors().warn), "· starts "+byDay(start, d.today())+", needed "+byDay(b.due, d.today())+" for "+via)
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
	if focusList(d.at.list) && d.totals[d.r.ID].under.total > 0 {
		return // its progress says it
	}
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
// columns the pane has no room for, and its project.
func (d *rowDraw) addPlace() {
	// A pick an earlier span left undone says when it was made, unless the
	// rule above the carried picks already says it.
	list := d.at.list
	if pick := d.r.Fields[pickField(list)]; d.pickedIn(list, d.r) && pick != d.pickDay(list) && (pick != d.carriedRule || !d.at.carried[d.r.ID]) {
		d.add(d.colors().dim, "· picked "+d.spanWords(list, pick))
	}
	if d.colW == nil {
		// Too narrow for columns, what they say follows the text.
		for _, c := range d.listCells(d.r, d.quiet) {
			if c.text != "" {
				d.add(c.style, "· "+c.text)
			}
		}
	}
	d.addProject()
}

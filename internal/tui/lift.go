package tui

import (
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/sigil"
)

// The outline rewards what is finished, takes the user back in after time
// away, and names one row to start on when nothing is in hand. Nothing here
// is stored in the outline, and no key is added.

// metaSeen is the last day the outline was open on this machine, so a
// launch after days away is told from one the morning after.
const metaSeen = "seen"

// backAfter is how long the window must have been away before coming back
// to it reads the work in hand back, and awayFrom how many days must have
// passed since the outline was last open for a launch to say so.
const (
	backAfter = 10 * time.Minute
	awayFrom  = 2
)

// bars are the heights a day of the week is drawn in, lowest first.
var bars = []rune("▁▂▃▄▅▆▇█")

// weekBars draws the rows done on each of the last seven days, today last,
// each against the busiest of them; a day that finished nothing is a blank,
// and nothing counts the days in a row. It is said beside the usual day,
// once there is enough history for that, dim, with today's bar in the text
// colour.
func (m *Model) weekBars() string {
	if m.usualDay == 0 {
		return ""
	}
	return m.drawWeek(m.week, m.riseFrame)
}

// projectBars draws a project's own last seven days as Today draws the
// outline's, in its header, so whether the project is moving is seen
// without reading a number.
//
// One day alone draws a single bar, which compares nothing, so it waits
// until two of the seven days finished something.
func (m *Model) projectBars(id string) string {
	week, days := m.projectWeek[id], 0
	for _, n := range week {
		if n > 0 {
			days++
		}
	}
	if days < 2 {
		return ""
	}
	return m.drawWeek(week, 0)
}

// drawWeek draws seven days of rows done, today last, each against the
// busiest of them, from frame of a rise when one runs; nothing when the
// seven days finished nothing.
func (m *Model) drawWeek(week [7]int, rise int) string {
	top := 0
	for _, n := range week {
		top = max(top, n)
	}
	if top == 0 {
		return ""
	}
	c := m.colors()
	var b strings.Builder
	b.WriteString(c.dim + "7d ")
	for i, n := range week {
		glyph := ' '
		if n > 0 {
			glyph = bars[(n*len(bars)+top-1)/top-1]
		}
		if rise > 0 {
			// Rising, each day stands up in turn, today last, from the
			// lowest bar.
			switch {
			case i == rise-1 && n > 0:
				glyph = bars[0]
			case i >= rise-1:
				glyph = ' '
			}
		}
		if i == len(week)-1 {
			b.WriteString(sgrReset)
		}
		b.WriteRune(glyph)
	}
	return b.String() + sgrReset
}

// riseEvery is how long each frame of the week's bars rising takes, once
// the last pick of the day closes. Tests set it to nothing, as they do a
// copy's flash, and turn it on where they look for it.
var riseEvery = 75 * time.Millisecond

// riseMsg draws frame of the rise, unless a later rise has taken over.
type riseMsg struct{ gen, frame int }

// startRise stands the week's bars up one day after another, today last,
// when the last pick of the day closes: once, in the time a row is lit, so
// a finished day is seen as well as said. A frame past the seventh day ends
// it with every bar at its height.
func (m *Model) startRise() {
	if riseEvery == 0 {
		return
	}
	m.riseGen++
	m.riseFrame = 1
	gen := m.riseGen
	cmds := []tea.Cmd{m.pendingCmd}
	for frame := 2; frame <= len(m.week)+1; frame++ {
		cmds = append(cmds, tea.Tick(riseEvery*time.Duration(frame-1), func(time.Time) tea.Msg { return riseMsg{gen, frame} }))
	}
	last := len(m.week) + 1
	cmds = append(cmds, tea.Tick(riseEvery*time.Duration(last), func(time.Time) tea.Msg { return riseMsg{gen, 0} }))
	m.pendingCmd = tea.Batch(cmds...)
}

// closeFlashFor is how long a finished row is lit. Tests set it to nothing,
// as they do a copy's flash, and turn it on where they look for it.
var closeFlashFor = 300 * time.Millisecond

// closeSweep is what a finished row's glyph is drawn as while it is lit, in
// the accent, an equal share of the light each: its circle fills and turns
// to the check. None of them is a state's own glyph, so no frame is read as
// one; the check stays, dimmed, once the light is out.
var closeSweep = []string{"◍", "◉", "✓"}

// sweepMsg draws frame of closeSweep, from 1, unless a later light has
// taken over.
type sweepMsg struct{ gen, frame int }

// lightClosed lights the rows a change the user made has just finished, for
// a moment, and sweeps their glyphs to the check, so a row done is seen to
// be done. With Bell on it rings the terminal's bell once, which Docket.app
// plays as a sound when its setting asks for one. An undo, a sync pass and
// the day turning over light nothing and ring nothing.
func (m *Model) lightClosed() {
	if !m.recorded || len(m.closing.rows) == 0 {
		return
	}
	if m.Bell {
		m.pendingCmd = tea.Batch(m.pendingCmd, tea.Raw("\a"))
	}
	if closeFlashFor == 0 {
		return
	}
	m.flashed = m.closing.rows
	m.flashGen++
	m.closeFrame = 1
	gen := m.flashGen
	step := closeFlashFor / time.Duration(len(closeSweep))
	cmds := []tea.Cmd{m.pendingCmd}
	for frame := 2; frame <= len(closeSweep); frame++ {
		cmds = append(cmds, tea.Tick(step*time.Duration(frame-1), func(time.Time) tea.Msg { return sweepMsg{gen, frame} }))
	}
	cmds = append(cmds, tea.Tick(closeFlashFor, func(time.Time) tea.Msg { return flashMsg{gen} }))
	m.pendingCmd = tea.Batch(cmds...)
}

// pulseEvery is how often the doing row's glyph is drawn again while it
// pulses, and pulsePeriod how long one breath takes. Tests set pulseEvery to
// nothing, as they do a copy's flash, and turn it on where they look for it.
var pulseEvery = 150 * time.Millisecond

const pulsePeriod = 2400 * time.Millisecond

// pulseDepth is how far toward the pane the glyph eases at the bottom of a
// breath.
const pulseDepth = 0.55

// pulseMsg draws the next frame of the pulse.
type pulseMsg struct{}

// pulseOn reports the doing row's glyph pulsing: while exactly one row is
// doing, so the one thing in hand is the one thing that moves, and only
// while the window has focus, so a window behind others draws nothing.
func (m *Model) pulseOn() bool {
	return pulseEvery > 0 && m.blurred == 0 && m.doing == 1 && !m.help
}

// keepPulse asks for the pulse's next frame while it is on and none is
// already due.
func (m *Model) keepPulse() tea.Cmd {
	if m.pulsing || !m.pulseOn() {
		return nil
	}
	m.pulsing = true
	return tea.Tick(pulseEvery, func(time.Time) tea.Msg { return pulseMsg{} })
}

// pulseGlyph is the doing glyph as the pulse draws it now: the accent at
// the top of a breath, easing toward the pane and back over pulsePeriod.
func (m *Model) pulseGlyph() string {
	c := m.colors()
	phase := float64(m.now()%pulsePeriod.Milliseconds()) / float64(pulsePeriod.Milliseconds())
	low := (1 - math.Cos(2*math.Pi*phase)) / 2 // 0 at the top of a breath, 1 at its foot
	return towards(rgbOfSGR(c.accent), c.ground, pulseDepth*low) + "●" + sgrReset
}

// doingSays names the work in hand, led by lead, as `doing: Draft report ·
// left off: …`, or how many rows are, as `3 rows doing: /$doing lists them`.
// It is blank while nothing is doing.
func (m *Model) doingSays(lead string) string {
	m.scan()
	if m.doing > 1 {
		return strconv.Itoa(m.doing) + " rows " + lead + keysIn(": `/$doing` lists them")
	}
	if m.doing == 0 {
		return ""
	}
	var find func(id string) string
	find = func(id string) string {
		for _, kid := range m.tree.Children(id) {
			if m.tree.Row(kid).Fields[sigil.FieldState] == sigil.Doing {
				return kid
			}
			if got := find(kid); got != "" {
				return got
			}
		}
		return ""
	}
	id := find("")
	if id == "" {
		return ""
	}
	said := lead + ": " + m.named(id)
	if note := m.tree.Row(id).Fields[fieldResume]; note != "" {
		said += " · left off: " + note
	}
	return said
}

// focusedResume is the note on a doing row already under the pane's cursor.
func (m *Model) focusedResume() string {
	if m.sideFocus || m.help || m.ask != nil || m.edit != nil {
		return ""
	}
	if r := m.tree.Row(m.current()); r != nil && r.Fields[sigil.FieldState] == sigil.Doing {
		return r.Fields[fieldResume]
	}
	return ""
}

// startHere names one row to begin with when nothing is in hand: the
// soonest near delivery, else, after time away, the first /small match,
// else the pick in Today that suits the hour, else the first pick in
// Today's order, else the first /suggest match.
// Each candidate must be open and ready.
func (m *Model) startHere(away bool) string {
	m.scan()
	m.startRow = ""
	say := func(id, reason string) string {
		m.startRow = id
		return keysIn("start here (`gs`): ") + m.named(id) + reason
	}
	for _, id := range m.near {
		if m.canStart(id) {
			return say(id, ", "+m.dueSays(id))
		}
	}
	if away {
		for _, id := range m.found(builtinQuery("small")) {
			if m.canStart(id) {
				return say(id, keysIn(", a small one · `/small` lists more"))
			}
		}
	}
	if id, reason := m.startByHour(); id != "" {
		return say(id, reason)
	}
	for _, id := range m.lists[kindToday] {
		if m.canStart(id) {
			return say(id, ", first in Today")
		}
	}
	for _, id := range m.found(builtinQuery("suggest")) {
		if m.canStart(id) {
			return say(id, keysIn(" · `/suggest` lists more"))
		}
	}
	return ""
}

func (m *Model) canStart(id string) bool {
	return m.ready[id] && m.tree.Row(id).Fields[sigil.FieldState] == sigil.Open && !m.elsewhere(id)
}

func (m *Model) goStart() {
	m.scan()
	if !m.canStart(m.startRow) {
		m.msg = keysIn("no ready Start here task · `/suggest` lists options")
		return
	}
	m.jump(entry{kind: kindRow, id: m.startRow})
}

// builtinQuery is the query a built-in filter reads.
func builtinQuery(name string) string {
	for _, f := range builtins {
		if f.Name == name {
			return f.Query
		}
	}
	return ""
}

// found is what a query finds flat over Projects, leaving the pane's place
// as it was.
func (m *Model) found(query string) []string {
	held := m.at
	defer func() { m.at = held }()
	m.at = place{query: query, flat: true}
	m.refilter()
	var ids []string
	for _, hit := range m.at.hits {
		if m.live(hit.id) {
			ids = append(ids, hit.id)
		}
	}
	return ids
}

// resumeToday lands on the only work in hand if it is already in Today.
// At launch the cursor can go straight there without changing the list.
func (m *Model) resumeToday() string {
	if m.at.list != kindToday || m.doing != 1 {
		return ""
	}
	for i, v := range m.vis {
		r := m.tree.Row(v.id)
		if r.Fields[sigil.FieldState] == sigil.Doing {
			m.cursor = i
			m.land()
			if note := r.Fields[fieldResume]; note != "" {
				return "Left off · " + note
			}
			break
		}
	}
	return ""
}

// sayOpening leads with the note on the resumed row, when there is one.
// It also says what slipped while away and what to take up when the
// cursor's row has no note.
func (m *Model) sayOpening() {
	var said []string
	note := m.resumeToday()
	if note != "" {
		said = append(said, note)
	}
	if back := m.lookBack(); back != "" {
		said = append(said, back)
	}
	days := m.awayDays()
	if days >= awayFrom {
		said = append(said, "away "+strconv.Itoa(days)+" days")
		if n := len(m.missed); n == 1 {
			said = append(said, "1 pick carried")
		} else if n > 1 {
			said = append(said, strconv.Itoa(n)+" picks carried")
		}
		if n := len(m.found(builtinQuery("slipping"))); n > 0 {
			said = append(said, strconv.Itoa(n)+keysIn(" slipping: `/slipping` lists them"))
		}
	}
	if note == "" {
		if doing := m.doingSays("left doing"); doing != "" {
			said = append(said, doing)
		} else if start := m.startHere(days >= awayFrom); start != "" {
			said = append(said, start)
		}
	}
	m.msg = strings.Join(said, " · ")
	m.markSeen()
}

// awayDays is how many days have turned since the outline was last open on
// this machine, or 0 when that is not known.
func (m *Model) awayDays() int {
	seen, err := m.backend.Meta(metaSeen)
	if err != nil || seen == "" {
		return 0
	}
	then, err := time.ParseInLocation("2006-01-02", seen, m.today().Location())
	if err != nil {
		return 0
	}
	return m.daysBetween(then.UnixMilli(), m.now())
}

// markSeen notes that the outline is open today, once a day.
func (m *Model) markSeen() {
	if day := m.today().Format("2006-01-02"); day != m.seen {
		if m.backend.SetMeta(metaSeen, day) == nil {
			m.seen = day
		}
	}
}

// welcomeBack reads the work in hand back when the window has its focus
// again after a while away. With the cursor already on the work, the note
// leads. With nothing in hand, it names where to start. It says nothing
// over a message that something was not written, and nothing when there is
// nothing to take up.
func (m *Model) welcomeBack() {
	away := time.Duration(m.now()-m.blurred) * time.Millisecond
	if m.blurred == 0 || away < backAfter || failing(m.msg) {
		m.blurred = 0
		return
	}
	m.blurred = 0
	m.startRow = ""
	back := "back after " + awayFor(away)
	week := m.lookBack()
	if note := m.focusedResume(); note != "" {
		m.msg = "Left off · " + note + " · " + back
		if week != "" {
			m.msg += " · " + week
		}
		return
	}
	var said []string
	if week != "" {
		said = append(said, week)
	}
	if doing := m.doingSays("doing"); doing != "" {
		said = append(said, doing)
	} else if start := m.startHere(away >= 24*time.Hour); start != "" {
		said = append(said, start)
	}
	if len(said) == 0 {
		return
	}
	m.msg = back + " · " + strings.Join(said, " · ")
}

// metaLookedBack is the Monday of the week whose look back was last said
// on this machine, so it is said once a week.
const metaLookedBack = "looked-back"

// lookBack says, once a week, what the week before finished: `last week:
// 23 done in 9 projects · busiest Tue`. It is said at the first launch of
// the week, or on first coming back to a window left open into it. A week
// that finished nothing says nothing, and nothing counts weeks in a row.
func (m *Model) lookBack() string {
	today := m.today()
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	week := monday.Format("2006-01-02")
	if m.lookedBack == week {
		return ""
	}
	m.lookedBack = week
	if said, err := m.backend.Meta(metaLookedBack); err != nil || said == week {
		return ""
	}
	if m.backend.SetMeta(metaLookedBack, week) != nil {
		return ""
	}
	from := monday.AddDate(0, 0, -7).Format("2006-01-02")
	done := 0
	var onDay [7]int
	projects := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		for _, kid := range m.tree.Children(id) {
			r := m.tree.Row(kid)
			if r.Deleted() || kid == filtersID {
				continue
			}
			if r.Fields[sigil.FieldState] == sigil.Done {
				if on := m.dayOf(m.changedAt(kid)); on >= from && on < week {
					done++
					day, _ := time.ParseInLocation("2006-01-02", on, today.Location())
					onDay[(int(day.Weekday())+6)%7]++
					if p := m.projectOf(kid); p != nil && p.ID != inboxID && p.ID != kid {
						projects[p.ID] = true
					}
				}
			}
			walk(kid)
		}
	}
	walk("")
	if done == 0 {
		return ""
	}
	said := "last week: " + strconv.Itoa(done) + " done"
	switch n := len(projects); n {
	case 0:
	case 1:
		said += " in 1 project"
	default:
		said += " in " + strconv.Itoa(n) + " projects"
	}
	busiest, days := 0, 0
	for i, n := range onDay {
		if n > 0 {
			days++
		}
		if n > onDay[busiest] {
			busiest = i
		}
	}
	if days > 1 {
		said += " · busiest " + monday.AddDate(0, 0, busiest).Format("Mon")
	}
	return said
}

// awayFor spells a time away as 25m, 2h10m or, from a day, 3d.
func awayFor(d time.Duration) string {
	if d >= 24*time.Hour {
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	}
	return duration(d.Minutes())
}

// staleHint is what Stale says when nothing else is to be said: a list
// this long is a weight, and parking it all is one undo away.
const staleHint = ":all, then $p parks every row here · u brings them back"

// slippingHint is what /slipping says when it is opened holding rows: every
// row there says something of its own under the cursor, so the way to set
// the list down is said once, on arriving. An alarm that stands every day
// is soon not read, and putting the days off is one undo away.
const slippingHint = "`:all`, then `7 Ctrl+A` puts each day here off a week · `.` again · `u` brings them back"

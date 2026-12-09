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

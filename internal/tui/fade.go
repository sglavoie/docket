package tui

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// fadeFor is how long a newly shown place eases in. Tests set it to
// nothing, as they do a copy's flash, and turn it on where they look for it.
var fadeFor = 160 * time.Millisecond

// fadeFrame is how often a fade is drawn again while it runs.
const fadeFrame = 32 * time.Millisecond

// fadeFloor is how visible a newly shown place starts: it eases in without
// blanking, so stepping quickly through the sidebar never flashes an empty
// pane, and the first frame is drawn with the key (rule 5).
const fadeFloor = 0.3

// fadeMsg draws the fade again, unless a later one has taken over.
type fadeMsg struct{ gen int }

// shownKey names what the pane shows: the place, and its filter unless the
// filter is being typed, so a query narrowing as it is typed fades nothing.
func (m *Model) shownKey() string {
	return placeKey(m.at) + "|" + m.at.query + "|" + strconv.FormatBool(m.at.flat)
}

func (m *Model) typingFilter() bool { return m.ask != nil && m.ask.kind == askFilter }

// startFade eases the pane in from the background.
func (m *Model) startFade() {
	if fadeFor == 0 {
		return
	}
	m.fadeAt = time.Now()
	m.fadeGen++
	gen := m.fadeGen
	m.pendingCmd = tea.Batch(m.pendingCmd, tea.Tick(fadeFrame, func(time.Time) tea.Msg { return fadeMsg{gen} }))
}

// stepFade schedules the next frame while the fade runs.
func (m *Model) stepFade(msg fadeMsg) tea.Cmd {
	if msg.gen != m.fadeGen || m.reveal() >= 1 {
		return nil
	}
	return tea.Tick(fadeFrame, func(time.Time) tea.Msg { return msg })
}

// reveal is how far the fade has come, from fadeFloor to 1.
func (m *Model) reveal() float64 {
	if m.fadeAt.IsZero() || fadeFor == 0 {
		return 1
	}
	t := float64(time.Since(m.fadeAt)) / float64(fadeFor)
	if t >= 1 {
		return 1
	}
	u := 1 - max(t, 0)
	return fadeFloor + (1-fadeFloor)*(1-u*u*u) // ease out, cubic
}

var trueColor = regexp.MustCompile(`\x1b\[([34])8;2;(\d+);(\d+);(\d+)m`)

// fadeLines draws lines at reveal of the way from the background to their
// own colours. Text drawn in the terminal's default colour is given the
// palette's, so it fades with the rest. Each line ends reset, so its faded
// colours never carry into the sidebar on the next line or the bottom line.
func (m *Model) fadeLines(lines []string, reveal float64) {
	if reveal >= 1 {
		return
	}
	c := m.colors()
	ground := c.ground
	for i, line := range lines {
		line = c.text + strings.ReplaceAll(line, sgrReset, sgrReset+c.text)
		lines[i] = trueColor.ReplaceAllStringFunc(line, func(sgr string) string {
			p := trueColor.FindStringSubmatch(sgr)
			out := "\x1b[" + p[1] + "8;2"
			for k := range 3 {
				v, _ := strconv.Atoi(p[k+2])
				out += ";" + strconv.Itoa(int(math.Round(ground[k]+(float64(v)-ground[k])*reveal)))
			}
			return out + "m"
		}) + sgrReset
	}
}

// glideFrames is how many frames a jump's scroll is drawn in, glideEvery
// apart. Tests set glideEvery to nothing, as they do a copy's flash, and turn
// it on where they look for it.
const glideFrames = 4

var glideEvery = 16 * time.Millisecond

// glideMin is the fewest rows the pane must move for a jump to glide; a
// shorter move is drawn at once.
const glideMin = 3

// glideMsg draws frame of a glide, unless a later one has taken over.
type glideMsg struct{ gen, frame int }

// startGlide eases the pane toward where a jump leaves it, over a few
// frames, from where it was drawn, so the eye keeps its place: G, gg and
// the paging keys. The cursor is where the jump put it from the first frame
// (rule 5); only the rows drawn around it travel.
func (m *Model) startGlide() {
	if glideEvery == 0 {
		return
	}
	m.glideGen++
	m.glideFrom, m.glideFrame = m.top, 1
	gen := m.glideGen
	cmds := []tea.Cmd{m.pendingCmd}
	for frame := 2; frame <= glideFrames; frame++ {
		cmds = append(cmds, tea.Tick(glideEvery*time.Duration(frame-1), func(time.Time) tea.Msg { return glideMsg{gen, frame} }))
	}
	cmds = append(cmds, tea.Tick(glideEvery*glideFrames, func(time.Time) tea.Msg { return glideMsg{gen, 0} }))
	m.pendingCmd = tea.Batch(cmds...)
}

// glideTop is the row the pane is drawn from while a glide runs, eased out
// from where it was toward top, the row the pane settles on.
func (m *Model) glideTop(top int) int {
	if m.glideFrame == 0 || m.glideFrame > glideFrames {
		return top
	}
	if d := top - m.glideFrom; d < glideMin && d > -glideMin {
		return top
	}
	t := float64(m.glideFrame) / float64(glideFrames+1)
	eased := 1 - math.Pow(1-t, 3)
	return m.glideFrom + int(math.Round(float64(top-m.glideFrom)*eased))
}

// msgRest is how long a message keeps the text colour before it rests in
// dim. Tests set it to nothing, as they do a copy's flash, and turn it on
// where they look for it.
var msgRest = 3 * time.Second

// restMsg draws the status line again once a message has been read.
type restMsg struct{}

// noteMessage notes when the status line's message changed, and asks to be
// drawn again when it is due to rest.
func (m *Model) noteMessage() tea.Cmd {
	if m.msg == m.msgSeen {
		return nil
	}
	m.msgSeen, m.msgSince = m.msg, m.now()
	if m.msg == "" || msgRest == 0 {
		return nil
	}
	return tea.Tick(msgRest, func(time.Time) tea.Msg { return restMsg{} })
}

// msgResting reports a message that has stood long enough to be read. One
// saying something was not written never rests: it is drawn as an alarm.
func (m *Model) msgResting() bool {
	return msgRest > 0 && m.msg != "" && m.msg == m.msgSeen && m.now()-m.msgSince >= msgRest.Milliseconds()
}

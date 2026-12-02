package tui

import (
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// The outline's shape moves as it changes, so the eye follows what a key
// did: a deleted row fades out where it stood before the rows close up, a
// row that appears (unfolded, pasted, brought back by an undo) eases in
// after the one above it, a row indented or outdented slides a column on
// its way, and a row moved settles from the light into place. The key's
// outcome is drawn from the first frame (rule 5): only these are drawn
// around it, after the key. Nothing is stored and no key is added.

// motionEvery is how often a frame of motion is drawn. Tests set it to
// nothing, as they do a copy's flash, and turn it on where they look for it.
var motionEvery = 16 * time.Millisecond

// motionFrames is how many frames the motion of one key lasts, about a
// tenth of a second, and arriveStagger how many frames apart rows that
// appear together begin, at most staggerCap of them apart.
const (
	motionFrames  = 7
	arriveFrames  = 4
	arriveStagger = 1
	staggerCap    = 3
	ghostCap      = 12 // the most deleted rows drawn fading out
)

// motionMsg draws frame of the motion gen started, unless a later one has
// taken over; frame 0 ends it.
type motionMsg struct{ gen, frame int }

// ghost is a deleted row drawn fading out where it stood: before the row
// anchor, or after the last row when anchor is empty.
type ghost struct {
	anchor string
	depth  int
	text   string
	glyph  string
}

// motion is what moves while the pane settles after a key.
type motion struct {
	gen, frame int
	ghosts     []ghost
	arrive     map[string]int // rows easing in, by the frame each begins on
	slide      map[string]int // rows indented (1) or outdented (-1)
	settle     map[string]bool
}

// moving reports a motion being drawn.
func (m *Model) moving() bool { return m.motion.frame > 0 }

// startMotion compares the rows the pane showed before a key with those it
// shows now, and moves what changed. A key that changed nothing in the
// outline, or showed another place, moves nothing.
func (m *Model) startMotion(before []visRow, moved map[string]bool) {
	if motionEvery == 0 || len(before) == 0 {
		return
	}
	now := make(map[string]int, len(m.vis))
	for i, v := range m.vis {
		now[v.id] = i
	}
	mo := motion{arrive: map[string]int{}, slide: map[string]int{}, settle: map[string]bool{}}
	was := make(map[string]int, len(before))
	for i, v := range before {
		was[v.id] = i
		if _, ok := now[v.id]; ok || m.live(v.id) || len(mo.ghosts) == ghostCap {
			continue
		}
		// A row gone because it was deleted fades where it stood, before
		// the first row after it that is still drawn.
		anchor := ""
		for _, w := range before[i+1:] {
			if _, ok := now[w.id]; ok {
				anchor = w.id
				break
			}
		}
		r := m.tree.Row(v.id)
		if r == nil {
			continue
		}
		mo.ghosts = append(mo.ghosts, ghost{anchor, v.depth, sigil.FromFields(r.Fields).Text, m.stateGlyph(r.Fields[sigil.FieldState], 0, false)})
	}
	n := 0
	for _, v := range m.vis {
		old, ok := was[v.id]
		switch {
		case !ok:
			mo.arrive[v.id] = 1 + min(n, staggerCap)*arriveStagger
			n++
		case before[old].depth < v.depth:
			mo.slide[v.id] = 1
		case before[old].depth > v.depth:
			mo.slide[v.id] = -1
		case moved[v.id]:
			mo.settle[v.id] = true
		}
	}
	if len(mo.ghosts) == 0 && len(mo.arrive) == 0 && len(mo.slide) == 0 && len(mo.settle) == 0 {
		return
	}
	mo.gen, mo.frame = m.motion.gen+1, 1
	m.motion = mo
	gen := mo.gen
	cmds := []tea.Cmd{m.pendingCmd}
	for frame := 2; frame <= motionFrames; frame++ {
		cmds = append(cmds, tea.Tick(motionEvery*time.Duration(frame-1), func(time.Time) tea.Msg { return motionMsg{gen, frame} }))
	}
	cmds = append(cmds, tea.Tick(motionEvery*motionFrames, func(time.Time) tea.Msg { return motionMsg{gen, 0} }))
	m.pendingCmd = tea.Batch(cmds...)
}

// stepMotion draws the next frame, or ends the motion.
func (m *Model) stepMotion(msg motionMsg) {
	if msg.gen != m.motion.gen {
		return
	}
	if msg.frame == 0 {
		m.motion = motion{gen: m.motion.gen}
		return
	}
	m.motion.frame = msg.frame
}

// movedRows are the rows an undo step records as moved, read from its
// inverse, which moves each of them back.
func movedRows(inv []outline.Op) map[string]bool {
	moved := map[string]bool{}
	for _, op := range inv {
		if op.Kind == outline.Move {
			moved[op.Row] = true
		}
	}
	return moved
}

// ghostsBefore draws the deleted rows fading out before the row anchor, at
// the frame the motion has reached: from dim toward the pane, gone by the
// motion's middle, so the rows below close up.
func (m *Model) ghostsBefore(anchor string, w int) []string {
	if !m.moving() || len(m.motion.ghosts) == 0 {
		return nil
	}
	fade := float64(m.motion.frame) / float64(motionFrames/2+1)
	if fade >= 1 {
		return nil
	}
	c := m.colors()
	color := towards(rgbOfSGR(c.dim), c.ground, fade)
	var out []string
	for _, g := range m.motion.ghosts {
		if g.anchor != anchor {
			continue
		}
		indent := strings.Repeat(" ", m.numberCols()+2+2*g.depth)
		glyph := ansi.Strip(g.glyph)
		out = append(out, color+ansi.Truncate(indent+glyph+" "+g.text, w, "…")+sgrReset)
	}
	return out
}

// arriving is how far a row easing in has come, from fadeFloor to 1; 1 for
// a row not arriving.
func (m *Model) arriving(id string) float64 {
	from, ok := m.motion.arrive[id]
	if !m.moving() || !ok {
		return 1
	}
	t := float64(m.motion.frame-from+1) / float64(arriveFrames)
	if t >= 1 {
		return 1
	}
	if t <= 0 {
		return fadeFloor
	}
	u := 1 - t
	return fadeFloor + (1-fadeFloor)*(1-u*u*u)
}

// sliding is the column offset a row indented or outdented is drawn at on
// its way: one column back toward where it was, for the motion's first
// frames.
func (m *Model) sliding(id string) int {
	if !m.moving() || m.motion.frame > motionFrames/2 {
		return 0
	}
	return -m.motion.slide[id]
}

// settling is the background a moved row is drawn on while it settles,
// eased from the light back to what it is drawn on at rest, rest being ""
// for the pane.
func (m *Model) settling(id, rest string) string {
	if !m.moving() || !m.motion.settle[id] {
		return rest
	}
	c := m.colors()
	to := c.ground
	if rest != "" {
		to = rgbOfSGR(rest)
	}
	t := float64(m.motion.frame) / float64(motionFrames)
	from := rgbOfSGR(c.flash)
	ch := func(k int) string { return strconv.Itoa(int(math.Round(from[k] + (to[k]-from[k])*t))) }
	return "\x1b[48;2;" + ch(0) + ";" + ch(1) + ";" + ch(2) + "m"
}

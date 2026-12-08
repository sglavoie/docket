package tui

import (
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sglavoie/docket/internal/sigil"
)

// An estimate is a guess, and everyone's guesses run off the clock by a
// share of their own. The log keeps every start and every finish, so it
// knows by how much: each task set doing and done on the same day, with a
// readable #est, is one pair of what was guessed and what it took. Once
// there are enough of them, the outline reads Today's estimates, and the
// size that says a pick is too big, at the user's own pace.
//
// The pairs are read from the log with the picks, away from the keys, and
// added to as each change is saved; a read of the outline written
// elsewhere reads the whole log again, and a pair already known is known
// once, by its row and the moment it was done. Nothing is stored.

const (
	timedFrom = 8    // pairs needed before a pace is said
	timedLast = 20   // the newest pairs the pace is read from
	timedHold = 0.25 // a pace within a quarter of the estimates says nothing
)

// timedRun is what the log has said so far of one row, as it is read in
// order: its last state, the estimate it carried and when it last went
// doing.
type timedRun struct {
	state   string
	est     float64
	sized   bool
	doingAt int64
}

// timedSpan is one task done on the day it went doing: what it was
// estimated at and what it took, in minutes, and when it was done.
type timedSpan struct {
	est, took float64
	done      int64
}

// noteTimed adds one write of the log to what is known of each row's runs.
// A state write is followed by the changed write that stamps it, so the
// moment a row went doing, or done, is the changed after it.
func (m *Model) noteTimed(row, field, value string) {
	switch field {
	case sigil.FieldTags, sigil.FieldState, sigil.FieldChanged:
	default:
		return
	}
	if m.runs == nil {
		m.runs = map[string]*timedRun{}
	}
	r := m.runs[row]
	if r == nil {
		r = &timedRun{}
		m.runs[row] = r
	}
	switch field {
	case sigil.FieldTags:
		r.est, r.sized = estimateOf(sigil.Line{Tags: strings.Fields(value)})
	case sigil.FieldState:
		r.state = value
	case sigil.FieldChanged:
		at, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return
		}
		switch r.state {
		case sigil.Doing:
			r.doingAt = at
			return
		case sigil.Done:
			m.noteLong(row, r, at)
			m.noteSpan(row, r, at)
		}
		r.doingAt = 0
	}
}

// noteSpan keeps a finished run as a pair when it went doing and done on
// one day, took a minute or more and carried a readable estimate. Work
// left doing overnight took the night too, and says nothing of the guess.
func (m *Model) noteSpan(row string, r *timedRun, done int64) {
	if r.doingAt == 0 || !r.sized || r.est <= 0 || done < r.doingAt || m.dayOf(done) != m.dayOf(r.doingAt) {
		return
	}
	took := math.Floor(float64(done-r.doingAt) / 60000)
	if took < 1 {
		return
	}
	key := row + "/" + strconv.FormatInt(done, 10)
	if m.spans == nil {
		m.spans = map[string]timedSpan{}
	}
	if _, ok := m.spans[key]; ok {
		return
	}
	m.spans[key] = timedSpan{est: r.est, took: took, done: done}
	m.ratioRead = false
}

// yourPace is how many minutes a minute of estimate takes: the median of
// took over est in the newest pairs. It is 0 until there are enough of
// them, or while it is within timedHold of the estimates, since then the
// estimates already say it. It is read again only when a pair is added.
func (m *Model) yourPace() float64 {
	if m.ratioRead {
		return m.ratio
	}
	m.ratioRead, m.ratio = true, 0
	if len(m.spans) < timedFrom {
		return 0
	}
	spans := slices.Collect(maps.Values(m.spans))
	sort.Slice(spans, func(i, j int) bool { return spans[i].done < spans[j].done })
	spans = spans[max(len(spans)-timedLast, 0):]
	ratios := make([]float64, len(spans))
	for i, s := range spans {
		ratios[i] = s.took / s.est
	}
	slices.Sort(ratios)
	n := len(ratios)
	ratio := ratios[n/2]
	if n%2 == 0 {
		ratio = (ratios[n/2-1] + ratios[n/2]) / 2
	}
	if ratio > 1-timedHold && ratio < 1+timedHold {
		return 0
	}
	m.ratio = ratio
	return ratio
}

// atYourPace is what an estimate comes to at the user's pace, and whether
// there is a pace to read it at.
func (m *Model) atYourPace(minutes float64) (float64, bool) {
	ratio := m.yourPace()
	if ratio == 0 {
		return minutes, false
	}
	return minutes * ratio, true
}

// todayMinutes is Today's estimate left to do: its sized picks' own, read
// at the user's pace when there is one.
func (m *Model) todayMinutes() float64 {
	m.scan()
	total := 0.0
	for id := range m.inToday {
		r := m.tree.Row(id)
		if r == nil {
			continue
		}
		l := sigil.FromFields(r.Fields)
		if est, ok := estimateOf(l); ok && todo(l) {
			total += est
		}
	}
	total, _ = m.atYourPace(total)
	return total
}

// dayMinutes is a day of work, as a #est of 1d reads it.
const dayMinutes = 8 * 60

// sayFullDay says that a pick has made Today more than a day of work, once,
// on the pick that crosses the line: at the user's pace when there is one.
// It reports whether it said so.
func (m *Model) sayFullDay(before float64) bool {
	if failing(m.msg) {
		return false
	}
	after := m.todayMinutes()
	if before > dayMinutes || after <= dayMinutes {
		return false
	}
	said := "Today holds " + duration(after) + " est, more than a day"
	if _, ok := m.atYourPace(after); ok {
		said = "Today holds ≈ " + duration(after) + " at your pace, more than a day"
	}
	if m.msg != "" {
		said = m.msg + " · " + said
	}
	m.msg = said
	return true
}

// manyPicks is how many usual days of picks Today holds before it says so.
const manyPicks = 2

// sayManyPicks says that a pick has left Today holding more than twice what
// a usual day finishes, once, on the pick that crosses the line. Estimates
// say nothing of picks with none, so a day can be too full by count alone.
func (m *Model) sayManyPicks(before int) {
	m.scan()
	line := manyPicks * m.usualDay
	after := m.picksLeft()
	if failing(m.msg) || m.usualDay == 0 || before > line || after <= line {
		return
	}
	said := "Today holds " + strconv.Itoa(after) + " picks, you usually finish " + strconv.Itoa(m.usualDay) + " a day"
	if m.msg != "" {
		said = m.msg + " · " + said
	}
	m.msg = said
}

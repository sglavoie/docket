package tui

import (
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// A project's header says when the work left in it lands, at the pace it
// has been closing and growing. The pace is read in the scan; the landing
// day is drawn from it only for the project on screen, so no keystroke
// walks the outline twice (rule 5). Nothing here is stored.

const (
	// paceDays is how many days before today a project's pace is read
	// from, and paceFrom how many of them must have closed something under
	// it for a landing day to be said.
	paceDays = 42
	paceFrom = 5
	// paceRuns is how many futures the landing day is drawn from, and
	// paceHorizon the furthest day one is followed to.
	paceRuns    = 400
	paceHorizon = 365
	// paceSure is the share of the futures that have landed by the day
	// said, in hundredths: a busy day sampled once does not make the work
	// look closer than it is.
	paceSure = 85
)

// projectPace is what a project's landing day is read from: the tasks
// closed and added under it on each of the days before today, oldest first,
// from the first day it existed, and the tasks it has left.
type projectPace struct {
	closed, added [paceDays]int
	from          int   // the first day of the window the project existed on
	growsFrom     int64 // the first moment a task added under it grew it
	left          int   // tasks still to do, out of parked work, that do not repeat
}

// paceDay is the place in the pace window of a moment, by its day, or -1
// outside it.
func (s *scanning) paceDay(at int64) int {
	if at < s.paceStart[0] || at >= s.paceStart[paceDays] {
		return -1
	}
	return sort.Search(paceDays, func(i int) bool { return s.paceStart[i+1] > at })
}

// startPace marks where each day of the pace window begins, today's
// midnight last.
func (s *scanning) startPace() {
	y, mo, d := s.asOf.Date()
	midnight := time.Date(y, mo, d, 0, 0, 0, 0, s.asOf.Location())
	for i := range s.paceStart {
		s.paceStart[i] = midnight.AddDate(0, 0, i-paceDays).UnixMilli()
	}
	s.pace = map[string]*projectPace{}
}

// readPace counts a row under a project toward its pace: a task closed in
// the window, a task added after the day the project was made, and a task
// still to do. A repeating row never closes, so it is no part of either.
func (s *scanning) readPace(r *outline.Row, l sigil.Line, hidden bool) {
	if l.State == "" || r.ID == s.project || l.Every != "" {
		return
	}
	p := s.pace[s.project]
	if p == nil {
		// What was written the day the project was made is the plan it
		// started with, already counted as left; only what came after
		// grew it.
		made := s.tree.Row(s.project).Created
		p = &projectPace{growsFrom: s.paceStart[0]}
		switch {
		case made >= s.paceStart[paceDays]:
			p.from = paceDays
		case made >= s.paceStart[0]:
			p.from = s.paceDay(made)
			p.growsFrom = s.paceStart[p.from+1]
		}
		s.pace[s.project] = p
	}
	switch {
	case l.Closed():
		if i := s.paceDay(s.changedAt(r.ID)); i >= 0 {
			p.closed[i]++
		}
	case todo(l) && !hidden:
		p.left++
	}
	if i := s.paceDay(r.Created); i >= 0 && r.Created >= p.growsFrom {
		p.added[i]++
	}
}

// landing is how many days from today, today being the first, the work
// left lands in at the pace read, in paceSure of paceRuns futures each made
// of days drawn from the window; known is false with too little pace to
// say, and lands false when that many futures do not land within a year.
// The draws are seeded by the project, so the same pace says the same day.
func landing(id string, p *projectPace) (days int, known, lands bool) {
	closed, added := p.closed[p.from:], p.added[p.from:]
	worked := 0
	for _, n := range closed {
		if n > 0 {
			worked++
		}
	}
	if worked < paceFrom || p.left == 0 {
		return 0, false, false
	}
	h := fnv.New64a()
	h.Write([]byte(id))
	seed := h.Sum64()
	rng := rand.New(rand.NewPCG(seed, seed>>1|1))
	runs := make([]int, paceRuns)
	for run := range runs {
		left, day := p.left, 0
		for left > 0 && day <= paceHorizon {
			i := rng.IntN(len(closed))
			left += added[i] - closed[i]
			day++
		}
		runs[run] = day
	}
	slices.Sort(runs)
	days = runs[(paceRuns*paceSure+99)/100-1]
	return days, true, days <= paceHorizon
}

// forecastMemo keeps the landing day of the project on screen for as long
// as the scan it was read from.
type forecastMemo struct {
	key        scanKey
	id         string
	text       string
	atRisk     bool
	calculated bool
}

// projectForecast says when the work left in a project lands: `lands by
// Jan 14`, dim; or, when its own deadline is missed at that pace, `due Dec
// 20 · at this pace Jan 14`, or `due Dec 20 · not landing at this pace`,
// which is said in the warning colour. A project closed or parked, with
// nothing left or too little pace, says nothing.
func (m *Model) projectForecast(id string) (string, bool) {
	if f := m.forecast; f.calculated && f.key == m.scanned && f.id == id {
		return f.text, f.atRisk
	}
	text, atRisk := m.readForecast(id)
	m.forecast = forecastMemo{key: m.scanned, id: id, text: text, atRisk: atRisk, calculated: true}
	return text, atRisk
}

func (m *Model) readForecast(id string) (string, bool) {
	r, p := m.tree.Row(id), m.pace[id]
	if r == nil || p == nil {
		return "", false
	}
	switch r.Fields[sigil.FieldState] {
	case sigil.Parked, sigil.Done, sigil.Canceled:
		return "", false
	}
	days, known, lands := landing(id, p)
	if !known {
		return "", false
	}
	today := m.today()
	label := func(day string) string {
		l, _ := sigil.DueLabel(day, today)
		return strings.TrimPrefix(l, "@")
	}
	due := r.Fields[sigil.FieldDue]
	if !lands {
		if due == "" {
			return "", false
		}
		return "due " + label(due) + " · not landing at this pace", true
	}
	day := today.AddDate(0, 0, days-1).Format("2006-01-02")
	if due != "" && day > due {
		return "due " + label(due) + " · at this pace " + label(day), true
	}
	return "lands by " + label(day), false
}

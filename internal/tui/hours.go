package tui

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

// Long work is not finished at every hour alike: a day has hours in which
// it gets done, and they are each person's own. The log keeps every start
// and finish, so it knows them: each task set doing and done on one day,
// taking half an hour or more, is a long run, and the clock hours the
// newest of them ran through are the user's hours. "Start here" reads
// them: in those hours it names long work among Today's picks, and outside
// them a small pick, so neither is spent on the other.
//
// The runs are read from the log with the pairs, away from the keys, and
// added to as each change is saved. Nothing is stored.

const (
	longMinutes = 30 // a run this long is long work, as is a pick sized so
	hoursFrom   = 10 // the long runs needed before the hours are read
	hoursLast   = 30 // the newest long runs they are read from
	hoursMost   = 12 // hours spread over more of the day than this say nothing
)

// longRun is one long run: when it went doing and when it was done.
type longRun struct{ from, done int64 }

// noteLong keeps a finished run as long work when it went doing and done on
// one day and took longMinutes or more, estimated or not.
func (m *Model) noteLong(row string, r *timedRun, done int64) {
	if r.doingAt == 0 || done < r.doingAt || m.dayOf(done) != m.dayOf(r.doingAt) ||
		math.Floor(float64(done-r.doingAt)/60000) < longMinutes {
		return
	}
	key := row + "/" + strconv.FormatInt(done, 10)
	if m.longs == nil {
		m.longs = map[string]longRun{}
	}
	if _, ok := m.longs[key]; ok {
		return
	}
	m.longs[key] = longRun{r.doingAt, done}
	m.hoursRead = false
}

// yourHours is the clock hours long work gets done in: those the newest
// long runs ran through at least half as often as the busiest hour. They
// are not known until there are hoursFrom runs, or when they cover more
// than hoursMost hours, since a day worked evenly has none to name. They
// are read again only when a run is added.
func (m *Model) yourHours() (hours [24]bool, known bool) {
	if m.hoursRead {
		return m.hours, m.hoursKnown
	}
	m.hoursRead, m.hours, m.hoursKnown = true, [24]bool{}, false
	if len(m.longs) < hoursFrom {
		return m.hours, false
	}
	runs := slices.SortedFunc(maps.Values(m.longs), func(a, b longRun) int { return int(a.done - b.done) })
	runs = runs[max(len(runs)-hoursLast, 0):]
	var count [24]int
	zone := m.today().Location()
	for _, r := range runs {
		for h := time.UnixMilli(r.from).In(zone).Hour(); h <= time.UnixMilli(r.done).In(zone).Hour(); h++ {
			count[h]++
		}
	}
	busiest, n := slices.Max(count[:]), 0
	for h, c := range count {
		if c > 0 && 2*c >= busiest {
			m.hours[h] = true
			n++
		}
	}
	m.hoursKnown = n <= hoursMost
	return m.hours, m.hoursKnown
}

// startByHour names the pick in Today that suits the hour: in the user's
// hours the first sized as long work, at their pace, and outside them the
// first small one, as /small reads small. It is "" when the hours are not
// known or no pick suits, and the first pick in Today's order is then named.
func (m *Model) startByHour(open func(id string) bool) string {
	hours, ok := m.yourHours()
	if !ok {
		return ""
	}
	if hours[m.today().Hour()] {
		for _, id := range m.lists[kindToday] {
			if !open(id) {
				continue
			}
			est, sized := estimateOf(sigil.FromFields(m.tree.Row(id).Fields))
			if size, _ := m.atYourPace(est); sized && size >= longMinutes {
				return "start here: " + m.named(id) + ", long work at an hour you finish it"
			}
		}
		return ""
	}
	small := m.found(builtinQuery("small"))
	for _, id := range m.lists[kindToday] {
		if open(id) && slices.Contains(small, id) {
			return "start here: " + m.named(id) + ", a small one outside the hours you finish long work"
		}
	}
	return ""
}

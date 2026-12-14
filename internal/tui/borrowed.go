package tui

import (
	"math"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

// A deadline is written on one task, but every task that task waits on
// shares it: booking movers due Friday, after packing that takes a day,
// after signing the lease, makes the lease due Thursday though nothing says
// so. A borrowed deadline is that day, carried back along links from the
// deadline that sets it, less a day for each day of work the tasks between
// take at the user's pace. It is derived in the scan and nothing is stored.

// borrowed is what the scan knows of one task's borrowed deadline: the day
// it must be done by, and the task whose own deadline sets it.
type borrowed struct {
	due string
	via string
}

// findBorrowed carries each deadline back along the links of the tasks
// still to do, out of parked work, and keeps for each task the earliest day
// it must be done by when that is earlier than its own deadline. A task
// has one link, so each deadline lends along one path: to the task its row
// waits on, less the days its row takes, and on from there. A loop of links
// is followed once round, and ties go to the deadline first in the outline.
// A task borrowed near is a near delivery.
func (s *scanning) findBorrowed() {
	for from := range s.doable {
		due := sigil.FromFields(s.tree.Row(from).Fields).Due
		if due == "" {
			continue
		}
		seen := map[string]bool{from: true}
		for at, day := from, due; ; {
			to := s.tree.Row(at).Fields[fieldLink]
			if !s.doable[to] || seen[to] {
				break
			}
			seen[to] = true
			day = s.daysBefore(day, s.workDays(at))
			if s.lends(to, day, from) {
				s.borrowed[to] = borrowed{day, from}
			}
			at = to
		}
	}
	for id, b := range s.borrowed {
		own := sigil.FromFields(s.tree.Row(id).Fields).Due
		if b.due <= s.nearDay && (own == "" || own > s.nearDay) {
			s.near = append(s.near, id)
		}
	}
}

// lends reports whether a day carried from a deadline is the one a task
// must be done by: earlier than its own deadline and than any it borrows,
// or as early and from a deadline before it in the outline.
func (s *scanning) lends(id, day, via string) bool {
	if own := sigil.FromFields(s.tree.Row(id).Fields).Due; own != "" && own <= day {
		return false
	}
	b, ok := s.borrowed[id]
	return !ok || day < b.due || day == b.due && s.outlineOrder[via] < s.outlineOrder[b.via]
}

// workDays is how many whole days of work a task still takes, at the
// user's pace: its own estimate, or the estimates of the tasks under it. A
// task with none takes no day, so the day it lends is the latest possible.
func (s *scanning) workDays(id string) int {
	minutes, sized := estimateOf(sigil.FromFields(s.tree.Row(id).Fields))
	if under := s.totals[id].under; !sized && under.estimated {
		minutes = under.minutes
	}
	minutes, _ = s.atYourPace(minutes)
	return int(math.Ceil(minutes / dayMinutes))
}

// daysBefore is the day a number of days before another.
func (s *scanning) daysBefore(day string, days int) string {
	if days == 0 {
		return day
	}
	t, err := time.ParseInLocation("2006-01-02", day, s.asOf.Location())
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, -days).Format("2006-01-02")
}

// dueOf is the day a row must be done by: its own deadline, or the one it
// borrows when that is earlier.
func (m *Model) dueOf(id string) string {
	if b, ok := m.borrowed[id]; ok {
		return b.due
	}
	return m.tree.Row(id).Fields[sigil.FieldDue]
}

// dueSays is a delivery's day as a cue says it: `due Wed`, and the task
// it is borrowed from, as `due Wed via Book movers`.
func (m *Model) dueSays(id string) string {
	said := "due " + byDay(m.dueOf(id), m.today())
	if b, ok := m.borrowed[id]; ok {
		said += " via " + m.named(b.via)
	}
	return said
}

// late is what the cursor's line says of a task whose borrowed deadline is
// already past: the work behind it can no longer land on its own deadline.
func (m *Model) late(id string) string {
	b, ok := m.borrowed[id]
	if !ok || b.due >= m.today().Format("2006-01-02") {
		return ""
	}
	said := "can't land " + m.named(b.via) + " by " + byDay(m.tree.Row(b.via).Fields[sigil.FieldDue], m.today())
	if m.yourPace() != 0 {
		said += " at your pace"
	}
	return said
}

// startsAfter is the start day of a task that may not start until after
// the day it borrows, still to come: it cannot be done in time, and says so
// while there is time to move either day. A follow-up's start is a day to
// check in, not a day before which nothing can be done, so it says none.
func (m *Model) startsAfter(id string) string {
	b, ok := m.borrowed[id]
	l := sigil.FromFields(m.tree.Row(id).Fields)
	if !ok || l.FollowsUp() || l.Start <= b.due || b.due < m.today().Format("2006-01-02") {
		return ""
	}
	return l.Start
}

// startsLate is what the cursor's line says of a task that starts after the
// day it borrows: when it starts, when it is needed, and what it holds up.
func (m *Model) startsLate(id string) string {
	start := m.startsAfter(id)
	if start == "" {
		return ""
	}
	b := m.borrowed[id]
	today := m.today()
	said := "starts " + byDay(start, today) + ", needed " + byDay(b.due, today) + " so " + m.named(b.via) + " lands by " + byDay(m.tree.Row(b.via).Fields[sigil.FieldDue], today)
	if m.yourPace() != 0 {
		said += " at your pace"
	}
	return said
}

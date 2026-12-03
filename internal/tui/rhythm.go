package tui

import (
	"slices"
	"strconv"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

// Rhythm: a task typed again and again at a steady pace is a habit nobody
// set up. When a task still to do is typed or captured and the same words
// were done on three days or more, each the same interval after the last,
// the key says so and names the stamp that brings the row back by itself.
// Nothing is asked and nothing is changed (rule 1): the stamp is the
// ordinary * (rule 3).

// rhythmFrom is how many days the same words must have been done on before
// their pace is said.
const rhythmFrom = 3

// paces are the intervals a rhythm is read as, each with its length in days
// and how it is said. A gap fits one when it is within a quarter of it, so a
// month of 28 to 31 days is a month and no gap fits two.
var paces = []struct {
	every string
	days  int
	said  string
}{
	{"1w", 7, "weekly"},
	{"2w", 14, "every two weeks"},
	{"1m", 30, "monthly"},
	{"3m", 91, "every three months"},
	{"1y", 365, "yearly"},
}

// paceOf is the interval every gap fits, or -1 when they fit none.
func paceOf(gaps []int) int {
	for i, p := range paces {
		if !slices.ContainsFunc(gaps, func(g int) bool { return 4*abs(g-p.days) > p.days }) {
			return i
		}
	}
	return -1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// rhythmSaid is the pace a task still to do keeps, as `done 4 times, about
// monthly since July: *1m repeats it`, or "" when it keeps
// none: it repeats already, its words were done on fewer than rhythmFrom
// days, the days between them fit no one interval, or the last of them is
// more than two intervals before today, so the habit has lapsed. Only a row
// with the very same words counts, and not one above or below the task. It
// walks the outline, so it is asked only when a row is kept (rule 5).
func (m *Model) rhythmSaid(id string) string {
	r := m.tree.Row(id)
	if r == nil {
		return ""
	}
	l := sigil.FromFields(r.Fields)
	if !todo(l) || l.Every != "" {
		return ""
	}
	mine := wordsOf(r.Text())
	if len(mine) == 0 {
		return ""
	}
	seen := map[string]bool{}
	for _, e := range m.rowNames {
		if e.id == id || m.tree.Contains(e.id, id) || m.tree.Contains(id, e.id) {
			continue
		}
		if alike(mine, m.wordsOfRow(e)) != 2 || m.tree.Row(e.id).Fields[sigil.FieldState] != sigil.Done {
			continue
		}
		seen[m.dayOf(m.changedAt(e.id))] = true
	}
	if len(seen) < rhythmFrom {
		return ""
	}
	var days []time.Time
	for d := range seen {
		t, _ := time.Parse(isoDay, d)
		days = append(days, t)
	}
	slices.SortFunc(days, func(a, b time.Time) int { return a.Compare(b) })
	gaps := make([]int, len(days)-1)
	for i := range gaps {
		gaps[i] = wholeDays(days[i], days[i+1])
	}
	p := paceOf(gaps)
	if p < 0 {
		return ""
	}
	today, _ := time.Parse(isoDay, m.dayOf(m.now()))
	if wholeDays(days[len(days)-1], today) > 2*paces[p].days {
		return ""
	}
	since := days[0].Format("January")
	if days[0].Year() != today.Year() {
		since = days[0].Format("January 2006")
	}
	return "done " + strconv.Itoa(len(days)) + " times, about " + paces[p].said + " since " + since +
		keysIn(": `*"+paces[p].every+"` repeats it")
}

// isoDay is how a day is written.
const isoDay = "2006-01-02"

// wholeDays counts the calendar days from one day to another, both read at
// midnight UTC so no change of clocks shifts the count.
func wholeDays(from, to time.Time) int {
	return int(to.Sub(from).Hours()+12) / 24
}

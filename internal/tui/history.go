package tui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
)

// The log keeps every change ever made, so a row can say what it has been
// through: how often it was picked and started, and how long it took. It is
// read when a task is opened, away from the keys, and said once on the
// status line when nothing else is; nothing is stored.

// Historian is a backend that can read one row's operations back from the
// log. The store is one; a backend that is not says nothing of a row's past.
type Historian interface {
	History(row string) ([]store.Event, error)
}

// historyMsg is a row's operations, read from the log.
type historyMsg struct {
	row    string
	events []store.Event
}

// askHistory reads the log for the task the pane has just opened.
func (m *Model) askHistory() {
	id := m.at.root
	if m.help || m.at.list != "" || m.at.query != "" || id == "" || id == inboxID || m.msg != "" {
		return
	}
	r := m.tree.Row(id)
	if r == nil || r.Parent == "" || r.Fields[sigil.FieldState] == "" {
		return
	}
	h, ok := m.backend.(Historian)
	if !ok {
		return
	}
	m.historyIO, m.historySent = func() tea.Msg {
		events, err := h.History(id)
		if err != nil {
			return historyMsg{row: id}
		}
		return historyMsg{id, events}
	}, false
}

// historyCmd hands the program a read of the log that has begun, once.
func (m *Model) historyCmd() tea.Cmd {
	if m.historyIO == nil || m.historySent {
		return nil
	}
	m.historySent = true
	return m.historyIO
}

// historyDone says what the row has been through, if the pane still shows
// it and nothing else has been said since.
func (m *Model) historyDone(msg historyMsg) {
	m.historyIO, m.historySent = nil, false
	if msg.row != m.at.root || m.msg != "" || m.edit != nil || m.ask != nil {
		return
	}
	m.msg = m.rowHistory(msg.row, msg.events)
}

// rowHistory reads a task's operations as what it has been through, as
// `added Oct 3 · picked 4 times · started twice`, or `added Oct 3 · done
// after 12 days`. A row picked and started once, and still open, has
// nothing worth saying, and says nothing.
func (m *Model) rowHistory(id string, events []store.Event) string {
	r := m.tree.Row(id)
	if r == nil {
		return ""
	}
	if said := m.repeatHistory(r, events); said != "" {
		return said
	}
	picks, starts := map[string]bool{}, 0
	for _, e := range events {
		if e.Kind != outline.Set {
			continue
		}
		switch {
		case e.Field == sigil.FieldToday && e.Value != "":
			picks[e.Value] = true
		case e.Field == sigil.FieldState && e.Value == sigil.Doing:
			starts++
		}
	}
	var said []string
	if n := len(picks); n > 1 {
		said = append(said, "picked "+times(n))
	}
	if starts > 1 {
		said = append(said, "started "+times(starts))
	}
	l := sigil.FromFields(r.Fields)
	if l.State == sigil.Done && r.Created > 0 {
		if days := m.daysBetween(r.Created, m.changedAt(id)); days > 0 {
			said = append(said, "done after "+plural(days, "day"))
		}
	}
	if len(said) == 0 {
		return ""
	}
	if r.Created > 0 {
		said = append([]string{"added " + dayWords(m.dayOf(r.Created), m.today())}, said...)
	}
	return strings.Join(said, " · ")
}

// fieldDonePrefix names a day a repeating row was closed on, as
// done/2026-12-12; closing it moves its dates on, so these are what say it
// was done.
const fieldDonePrefix = "done/"

// repeatHistory says how a repeating row has been kept up: the last day it
// was done, in how many of its recent periods, and when it is next, as
// `last done Dec 12 · 11 of 12 weeks · next Dec 19`. A row with no
// completion recorded says "".
func (m *Model) repeatHistory(r *outline.Row, events []store.Event) string {
	every := r.Fields[sigil.FieldRepeat]
	var days []string
	for f := range r.Fields {
		if day, ok := strings.CutPrefix(f, fieldDonePrefix); ok {
			days = append(days, day)
		}
	}
	if every == "" || len(days) == 0 {
		return ""
	}
	slices.Sort(days)
	said := []string{"last done " + dayWords(days[len(days)-1], m.today())}
	if kept := m.keptUp(every, days, events); kept != "" {
		said = append(said, kept)
	}
	next := r.Fields[sigil.FieldDue]
	if next == "" {
		next = r.Fields[sigil.FieldStart]
	}
	if next != "" {
		said = append(said, "next "+dayWords(next, m.today()))
	}
	return strings.Join(said, " · ")
}

// keptUp counts the recent periods of a repeat that hold a completion, as
// `11 of 12 weeks`. A period is the interval in calendar days, Monday weeks,
// months or years, counted back from the one today is in. Only the interval
// as it stands is read: from the first completion recorded, or from the day
// the interval was last changed if later. A partial period, the current one
// or the first, counts only when it holds a completion. Up to 12 are
// counted; fewer than 4 would mislead, and say nothing.
func (m *Model) keptUp(every string, days []string, events []store.Event) string {
	n, _ := strconv.Atoi(every[:len(every)-1])
	if n < 1 {
		return ""
	}
	unit := every[len(every)-1]
	index := func(day string) int {
		t, _ := time.Parse("2006-01-02", day)
		switch unit {
		case 'w':
			return int(t.Unix()/86400+3) / 7 // day 0 is a Thursday: +3 starts weeks on Monday
		case 'm':
			return t.Year()*12 + int(t.Month())
		case 'y':
			return t.Year()
		}
		return int(t.Unix() / 86400)
	}
	now := index(m.today().Format("2006-01-02"))
	period := func(day string) int { return (now - index(day)) / n }
	from := days[0]
	for _, e := range events {
		if e.Kind == outline.Set && e.Field == sigil.FieldRepeat && m.dayOf(e.At) > from {
			from = m.dayOf(e.At)
		}
	}
	first := period(from)
	hit := map[int]bool{}
	for _, d := range days {
		if d >= from {
			hit[period(d)] = true
		}
	}
	kept, of := 0, 0
	for k := 0; k <= first && of < 12; k++ {
		if (k == 0 || k == first) && !hit[k] {
			continue
		}
		of++
		if hit[k] {
			kept++
		}
	}
	if of < 4 {
		return ""
	}
	name := map[byte]string{'d': "day", 'w': "week", 'm': "month", 'y': "year"}[unit]
	if n == 1 {
		return strconv.Itoa(kept) + " of " + plural(of, name)
	}
	return strconv.Itoa(kept) + " of " + strconv.Itoa(of) + " spans of " + plural(n, name)
}

// times says how many times something happened, in words up to twice.
func times(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return strconv.Itoa(n) + " times"
}

// plural counts a noun.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// daysBetween is how many calendar days lie between two moments, by the
// local days they fall on.
func (m *Model) daysBetween(from, to int64) int {
	loc := m.today().Location()
	a, _ := time.ParseInLocation("2006-01-02", m.dayOf(from), loc)
	b, _ := time.ParseInLocation("2006-01-02", m.dayOf(to), loc)
	return int(math.Round(b.Sub(a).Hours() / 24))
}

// sayProjectDone marks a project closed as done as the end it is: what it
// finished, over how long, and its busiest month when it ran for months,
// as `tax-2026 done · 81 tasks over 4 months · busiest in March`. It leads
// whatever else the key said; an alarm is left alone.
func (m *Model) sayProjectDone() {
	if !m.recorded || len(m.closing.rows) == 0 || failing(m.msg) {
		return
	}
	project := ""
	for id := range m.closing.rows {
		if r := m.tree.Row(id); r != nil && r.Parent == "" && id != inboxID {
			if project != "" {
				return // several projects closed at once are each their own end
			}
			project = id
		}
	}
	if project == "" {
		return
	}
	r := m.tree.Row(project)
	said := []string{sigil.FromFields(r.Fields).Text + " done"}
	days := m.daysBetween(r.Created, m.now())
	n := m.totals[project].under.done
	switch {
	case n > 0 && days > 0:
		said[0] += " · " + plural(n, "task") + " over " + spanWords(days)
	case n > 0:
		said[0] += " · " + plural(n, "task")
	case days > 0:
		said[0] += " after " + spanWords(days)
	}
	if days >= 60 {
		if month := m.busiestMonth(project); month != "" {
			said = append(said, "busiest in "+month)
		}
	}
	if m.msg != "" {
		said = append(said, m.msg)
	}
	m.msg = strings.Join(said, " · ")
}

// spanWords says a number of days as the unit a person would: days, then
// weeks, months and years.
func spanWords(days int) string {
	switch {
	case days < 14:
		return plural(days, "day")
	case days < 60:
		return plural(days/7, "week")
	case days < 730:
		return plural(days/30, "month")
	}
	return plural(days/365, "year")
}

// busiestMonth is the month the most tasks under a row were done in, by the
// day each closed, ties to the earlier; "" when none was. A month of
// another year says it.
func (m *Model) busiestMonth(id string) string {
	count := map[string]int{}
	var walk func(string)
	walk = func(id string) {
		for _, kid := range m.tree.Children(id) {
			if m.tree.Row(kid).Fields[sigil.FieldState] == sigil.Done {
				count[m.dayOf(m.changedAt(kid))[:7]]++
			}
			walk(kid)
		}
	}
	walk(id)
	best := ""
	for month, n := range count {
		if n > count[best] || n == count[best] && month < best {
			best = month
		}
	}
	if best == "" {
		return ""
	}
	t, _ := time.Parse("2006-01", best)
	if t.Year() != m.today().Year() {
		return t.Format("January 2006")
	}
	return t.Format("January")
}

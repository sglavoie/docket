package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"time"
)

// The fields a focus is kept in: the first day of the week or the month the
// row was picked for.
const (
	fieldWeek  = "week"
	fieldMonth = "month"
)

// focusLists are Today's rule over a longer span: a row is in one while its
// pick is of the current span, or of an earlier one and still to do.
var focusLists = []string{kindWeek, kindMonth}

func focusList(list string) bool { return slices.Contains(focusLists, list) }

// pickField is the field a pick for the list is kept in, "" for a list no
// pick fills.
func pickField(list string) string {
	switch list {
	case kindToday:
		return sigil.FieldToday
	case kindWeek:
		return fieldWeek
	case kindMonth:
		return fieldMonth
	}
	return ""
}

// pickWords names the span a list is for, as a sentence would.
func pickWords(list string) string {
	switch list {
	case kindWeek:
		return "this week"
	case kindMonth:
		return "this month"
	}
	return "Today"
}

func mondayOf(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

// pickDay is what a pick made now holds: the first day of the list's span.
func (m *Model) pickDay(list string) string {
	day := m.today()
	switch list {
	case kindWeek:
		day = mondayOf(day)
	case kindMonth:
		day = day.AddDate(0, 0, 1-day.Day())
	}
	return day.Format("2006-01-02")
}

// spanWords names the span a pick was made for: a month by its name, a week
// or a day by its date.
func (m *Model) spanWords(list, day string) string {
	today := m.today()
	t, err := time.ParseInLocation("2006-01-02", day, today.Location())
	switch {
	case list != kindMonth || err != nil:
		return dayWords(day, today)
	case t.Year() != today.Year():
		return t.Format("January 2006")
	}
	return t.Format("January")
}

// pickedIn reports whether a row is in a list by its pick.
func (m *Model) pickedIn(list string, r *outline.Row) bool {
	return isPicked(r.Fields, sigil.FromFields(r.Fields), pickField(list), m.pickDay(list))
}

// carriedIn names the rows a list carries from an earlier span.
func (m *Model) carriedIn(list string, rows []string) map[string]bool {
	field, day := pickField(list), m.pickDay(list)
	out := map[string]bool{}
	for _, id := range rows {
		if r := m.tree.Row(id); r != nil && carried(r.Fields, sigil.FromFields(r.Fields), field, day) {
			out[id] = true
		}
	}
	return out
}

// holdPicks reads which rows of a picked list are carried and which are
// closed, as it is opened or read again.
func (m *Model) holdPicks() {
	if pickField(m.at.list) != "" {
		m.at.carried = m.carriedIn(m.at.list, m.at.rows)
		m.at.sunk = m.closedOf(m.at.rows)
	}
}

// unpicked reports a row its list still holds though its pick is gone.
func (m *Model) unpicked(id string) bool {
	if m.at.list == kindToday {
		return !m.inToday[id]
	}
	return focusList(m.at.list) && !m.pickedIn(m.at.list, m.tree.Row(id))
}

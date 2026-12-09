package sigil

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const isoDay = "2006-01-02"

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// civil is today's calendar day, at midnight UTC so day arithmetic never
// meets a daylight-saving change.
func civil(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
}

// ParseDate reads a deadline: today, tomorrow, a weekday (the next one, never
// today), +3d, +2w, MM-DD (the next such day), or YYYY-MM-DD. It also reads a
// day as the row shows it, by the month's name: dec4 or dec-4 (the next
// such day), jan5-2027 in a named year, eow, the end of this week (Sunday), and eom,
// the last day of this month.
func ParseDate(s string, today time.Time) (string, bool) {
	s = strings.ToLower(s)
	day := civil(today)
	switch s {
	case "today", "tod":
		return day.Format(isoDay), true
	case "tomorrow", "tom":
		return day.AddDate(0, 0, 1).Format(isoDay), true
	}
	if wd, ok := weekdays[s]; ok {
		n := (int(wd) - int(day.Weekday()) + 7) % 7
		if n == 0 {
			n = 7
		}
		return day.AddDate(0, 0, n).Format(isoDay), true
	}
	if len(s) > 2 && s[0] == '+' {
		n, err := strconv.Atoi(s[1 : len(s)-1])
		if err != nil || n < 0 || n > 3650 {
			return "", false
		}
		switch s[len(s)-1] {
		case 'd':
			return day.AddDate(0, 0, n).Format(isoDay), true
		case 'w':
			return day.AddDate(0, 0, 7*n).Format(isoDay), true
		}
		return "", false
	}
	if s == "eow" {
		// The end of this week: Sunday, today when it is one.
		return day.AddDate(0, 0, (7-int(day.Weekday()))%7).Format(isoDay), true
	}
	if s == "eom" {
		// The last day of this month.
		return time.Date(day.Year(), day.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format(isoDay), true
	}
	if d, ok := monthDay(s, day); ok {
		return d, true
	}
	if t, err := time.Parse(isoDay, s); err == nil {
		return t.Format(isoDay), true
	}
	if t, err := time.Parse("01-02", s); err == nil {
		// The next such day; a leap day waits for a leap year.
		for year := day.Year(); year < day.Year()+9; year++ {
			d := time.Date(year, t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			if d.Month() == t.Month() && !d.Before(day) {
				return d.Format(isoDay), true
			}
		}
	}
	return "", false
}

// DueLabel is how a deadline reads on a row, and how many days away it is.
func DueLabel(due string, today time.Time) (string, int) {
	t, err := time.Parse(isoDay, due)
	if err != nil {
		return "@" + due, 0
	}
	day := civil(today)
	days := int(t.Sub(day).Hours() / 24)
	switch {
	case t.Year() != day.Year():
		return fmt.Sprintf("@%s %d %d", t.Month().String()[:3], t.Day(), t.Year()), days
	case days == 0:
		return "@today", days
	case days == 1:
		return "@tomorrow", days
	case days > 1 && days < 7:
		return "@" + strings.ToLower(t.Weekday().String()[:3]), days
	case t.Year() == day.Year():
		return fmt.Sprintf("@%s %d", t.Month().String()[:3], t.Day()), days
	}
	return "@" + due, days
}

var repeatWords = map[string]string{"daily": "1d", "weekly": "1w", "monthly": "1m", "yearly": "1y"}

// ParseRepeat reads an interval: a count and d, w, m or y, or one of daily,
// weekly, monthly, yearly.
func ParseRepeat(s string) (string, bool) {
	s = strings.ToLower(s)
	if every, ok := repeatWords[s]; ok {
		return every, true
	}
	if len(s) < 2 || !strings.ContainsRune("dwmy", rune(s[len(s)-1])) {
		return "", false
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 1 || n > 999 || s[0] == '+' {
		return "", false
	}
	return strconv.Itoa(n) + s[len(s)-1:], true
}

// ColorNames are the words a ~ sigil accepts, in the order they are offered.
// Each is drawn in a shade of its own in either palette, so a name reads on
// a dark and a light background alike; a hex value is drawn as it is.
var ColorNames = []string{
	"red", "orange", "yellow", "lime", "green", "teal", "cyan",
	"blue", "indigo", "purple", "magenta", "pink", "brown", "gray",
}

// ParseColor reads a colour: one of ColorNames, or a hex value as #rgb or
// #rrggbb, kept as #rrggbb in small letters.
func ParseColor(s string) (string, bool) {
	s = strings.ToLower(s)
	if slices.Contains(ColorNames, s) {
		return s, true
	}
	hex, ok := strings.CutPrefix(s, "#")
	if !ok || (len(hex) != 3 && len(hex) != 6) {
		return "", false
	}
	for _, r := range hex {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return "", false
		}
	}
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	return "#" + hex, true
}

// NextDate is the first day after today reached by stepping from a day by
// an interval. With no day to step from, it steps once from today. A month
// step that overshoots a short month lands on its last day.
func NextDate(from, every string, today time.Time) string {
	day := civil(today)
	at := day
	if t, err := time.Parse(isoDay, from); err == nil {
		at = t
	}
	n, _ := strconv.Atoi(every[:len(every)-1])
	step := func(t time.Time, k int) time.Time {
		switch every[len(every)-1] {
		case 'd':
			return t.AddDate(0, 0, k*n)
		case 'w':
			return t.AddDate(0, 0, 7*k*n)
		case 'y':
			k *= 12
		}
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, k*n, 0)
		last := first.AddDate(0, 1, -1).Day()
		return first.AddDate(0, 0, min(t.Day(), last)-1)
	}
	if n < 1 {
		return from
	}
	// Steps are counted from the original day, so the 31st stays the 31st
	// in the months that have one.
	for k := 1; ; k++ {
		if next := step(at, k); next.After(day) {
			return next.Format(isoDay)
		}
	}
}

// ParseShift reads how far a stamp moves a day a row already has: ++3d or
// --2w, a count and d, w, m or y. The count is negative for an earlier day.
func ParseShift(s string) (n int, unit byte, ok bool) {
	if len(s) < 4 || (s[:2] != "++" && s[:2] != "--") {
		return 0, 0, false
	}
	unit = s[len(s)-1] | 0x20
	n, err := strconv.Atoi(s[2 : len(s)-1])
	if err != nil || n < 1 || n > 3650 || !strings.ContainsRune("dwmy", rune(unit)) {
		return 0, 0, false
	}
	if s[0] == '-' {
		n = -n
	}
	return n, unit, true
}

// ShiftDate moves a day by a count of days, weeks, months or years. A month
// step keeps the day, landing on the last day of a shorter month. A day it
// cannot read is returned as it is.
func ShiftDate(day string, n int, unit byte) string {
	t, err := time.Parse(isoDay, day)
	if err != nil {
		return day
	}
	switch unit {
	case 'd':
		return t.AddDate(0, 0, n).Format(isoDay)
	case 'w':
		return t.AddDate(0, 0, 7*n).Format(isoDay)
	case 'y':
		n *= 12
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1).Format(isoDay)
}

var months = map[string]time.Month{
	"jan": time.January, "january": time.January,
	"feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March,
	"apr": time.April, "april": time.April,
	"may": time.May,
	"jun": time.June, "june": time.June,
	"jul": time.July, "july": time.July,
	"aug": time.August, "august": time.August,
	"sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October,
	"nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}

// monthDay reads a month's name and a day, as dec4 or dec-4, which is the
// next such day from today, or with a year after it, as jan5-2027.
func monthDay(s string, day time.Time) (string, bool) {
	i := strings.IndexFunc(s, func(r rune) bool { return r < 'a' || r > 'z' })
	if i <= 0 {
		return "", false
	}
	month, ok := months[s[:i]]
	if !ok {
		return "", false
	}
	rest := strings.TrimPrefix(s[i:], "-")
	year := 0
	if d, y, found := strings.Cut(rest, "-"); found {
		n, err := strconv.Atoi(y)
		if err != nil || len(y) != 4 {
			return "", false
		}
		rest, year = d, n
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 1 || n > 31 || len(rest) > 2 {
		return "", false
	}
	if year != 0 {
		d := time.Date(year, month, n, 0, 0, 0, 0, time.UTC)
		if d.Month() != month {
			return "", false
		}
		return d.Format(isoDay), true
	}
	// The next such day; a leap day waits for a leap year.
	for y := day.Year(); y < day.Year()+9; y++ {
		d := time.Date(y, month, n, 0, 0, 0, 0, time.UTC)
		if d.Month() == month && !d.Before(day) {
			return d.Format(isoDay), true
		}
	}
	return "", false
}

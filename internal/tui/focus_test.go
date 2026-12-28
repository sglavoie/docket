package tui

import (
	"strings"
	"testing"
	"time"
)

// focused is an outcome with steps under it and a task in another project,
// on Sunday Nov 15: its week began on Nov 9.
func focused(t *testing.T) *harness {
	h := start(t).wide()
	h.pasteText("Docket\n\tShip sync\n\t\tWrite $done\n\t\tRead $open\n\tName it\nBlog\n\tDraft")
	return h.press("f", `"Docket"`, "enter", "g", "g")
}

func TestAFocusIsListedWithItsProgress(t *testing.T) {
	h := focused(t)
	h.press("g", "w", "g", "m")
	if got := h.rowLine("Ship sync"); !strings.Contains(got, "· this week · this month") {
		t.Fatalf("the outcome does not say its focus: %q", got)
	}
	h.wantSideHas("This week 1", "This month 1")
	h.press("f", `"This week"`, "enter")
	if got := h.header(); got != "This week  · 1 to do" {
		t.Fatalf("header = %q", got)
	}
	h.want(h.edge("▌ ○ Ship sync ━━━── 1/2", "this month · Docket"))
	// Closed, it stays where it is and the list is finished.
	h.press("x")
	h.wantSideHas("▌ This week ✓", "This month ✓")
	// The key again takes it out: it recedes where it sits, and the list,
	// empty, leaves the sidebar.
	h.press("x", "g", "w")
	if got := h.field("Ship sync", fieldWeek); got != "" {
		t.Fatalf("still in the week of %q", got)
	}
	if strings.Contains(h.side(), "This week") {
		t.Fatalf("an empty list is still in the sidebar:\n%s", h.side())
	}
	h.press(":", `"e"`, "enter")
	if got := h.rows(); !strings.Contains(got, "Nothing in focus this week.") {
		t.Fatalf("empty list says %q", got)
	}
	// One undo step, as any act on rows.
	h.press("u")
	h.wantSideHas("▌ This week 1")
}

func TestAFocusLeftUndoneIsCarried(t *testing.T) {
	h := focused(t)
	h.press("g", "w", "g", "m")
	// On Monday the week turns and nothing is written; the month has not.
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("}", "g", "w", "f", `"This week"`, "enter")
	h.want(
		h.edge("▌ ○ Name it", "Docket"),
		todayRule(h, "Nov 9"),
		h.edge("  ○ Ship sync ━━━── 1/2", "this month · Docket"),
	)
	// A pick for Today is not a pick for the week: the row stays carried.
	h.press("j", "t")
	h.want(
		h.edge("  ○ Name it", "Docket"),
		todayRule(h, "Nov 9"),
		h.edge("▌ ○ Ship sync ━━━── 1/2 ★", "this month · Docket"),
	)
	// Off and on again, it joins this week's own rows.
	h.press("g", "w", "g", "w")
	h.want(
		h.edge("▌ ○ Ship sync ━━━── 1/2 ★", "this month · Docket"),
		h.edge("  ○ Name it", "Docket"),
	)
	// A month is carried by its name, and closed it leaves when read again.
	h.clock = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	h.tick()
	h.press("f", `"This month"`, "enter")
	h.want(h.edge("▌ ○ Ship sync ━━━── 1/2 ★", "this week · picked November · Docket"))
	h.press("x", ":", `"e"`, "enter")
	if got := h.rows(); !strings.Contains(got, "Nothing in focus this month.") {
		t.Fatalf("a carried focus closed is still listed: %q", got)
	}
}

func TestFocusKeysTakeRowsAndCapture(t *testing.T) {
	h := focused(t)
	// A count takes shown rows, and . does it again as its own step.
	h.press("2", "g", "w")
	if h.field("Ship sync", fieldWeek) != "2026-11-09" || h.field("Write", fieldWeek) != "2026-11-09" || h.field("Read", fieldWeek) != "" {
		t.Fatal("2gw did not take two rows")
	}
	h.press("u", ".")
	if h.field("Write", fieldWeek) != "2026-11-09" {
		t.Fatal(". did not repeat the focus")
	}
	h.press("u", "v", "v", "g", "m", "esc")
	if h.field("Ship sync", fieldMonth) != "2026-11-01" || h.field("Write", fieldMonth) != "2026-11-01" {
		t.Fatal("gm did not take the selection")
	}
	// Captured from the list, a line is in focus and joins it.
	h.press("f", `"This month"`, "enter", "a", `"Learn to sail"`, "enter")
	if got := h.msg(); got != "added to Inbox · picked for this month" {
		t.Fatalf("capture said %q", got)
	}
	h.press("esc")
	if h.field("Learn to sail", fieldMonth) != "2026-11-01" || !strings.Contains(h.rows(), "Learn to sail") {
		t.Fatalf("the captured line is not in the list:\n%s", h.rows())
	}
}

func TestAWeekRunsMondayToSundayAcrossTheYear(t *testing.T) {
	h := start(t)
	for _, c := range []struct{ day, week, month string }{
		{"2026-12-27", "2026-12-21", "2026-12-01"},
		{"2026-12-28", "2026-12-28", "2026-12-01"},
		{"2027-01-03", "2026-12-28", "2027-01-01"},
		{"2027-01-04", "2027-01-04", "2027-01-01"},
	} {
		day, err := time.Parse("2006-01-02", c.day)
		if err != nil {
			t.Fatal(err)
		}
		h.clock = day.Add(12 * time.Hour)
		if week, month := h.m.pickDay(kindWeek), h.m.pickDay(kindMonth); week != c.week || month != c.month {
			t.Errorf("%s is in the week of %s and the month of %s", c.day, week, month)
		}
	}
	if got := h.m.spanWords(kindMonth, "2026-12-01"); got != "December 2026" {
		t.Errorf("last year's month reads %q", got)
	}
}

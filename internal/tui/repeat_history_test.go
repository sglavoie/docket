package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// doneDays lists the days a row's completions name.
func (h *harness) doneDays(text string) []string {
	h.t.Helper()
	h.field(text, "text")
	var days []string
	for _, e := range h.m.rowNames {
		if e.label == text {
			for f := range h.m.tree.Row(e.id).Fields {
				if day, ok := strings.CutPrefix(f, fieldDonePrefix); ok {
					days = append(days, day)
				}
			}
		}
	}
	slices.Sort(days)
	return days
}

// A weekly row closed most Fridays, missed once and finished late once,
// says when it was last done, in how many recent weeks, and when it is next.
func TestARepeatingRowSaysHowItHasBeenKeptUp(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Review @fri *weekly"`, "esc")
	friday := h.clock.AddDate(0, 0, 5) // Nov 20 2026
	for week := range 12 {
		if week == 4 {
			continue // Dec 18 missed: the next close, Dec 25, moves past it once
		}
		h.clock = friday.AddDate(0, 0, 7*week)
		h.press("x")
	}
	if got := h.field("Review", "due"); got != "2027-02-12" {
		t.Fatalf("due = %s", got)
	}
	// Finished on Sunday: done that day, still due on Friday.
	h.clock = friday.AddDate(0, 0, 7*12+2)
	h.press("x")
	if got := h.field("Review", "due"); got != "2027-02-19" {
		t.Fatalf("due = %s", got)
	}
	days := h.doneDays("Review")
	if len(days) != 12 || days[3] != "2026-12-11" || days[4] != "2026-12-25" || days[11] != "2027-02-14" {
		t.Fatalf("done = %v", days)
	}

	// On Monday this week holds nothing yet and is not counted against it.
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("enter")
	h.wantStatus("last done Feb 14 · 11 of 12 weeks · next fri")
	h.press("esc")

	// Moving the deadline is not a completion: only next changes.
	h.press("@", `"mon"`, "enter", "esc", "enter")
	h.wantStatus("last done Feb 14 · 11 of 12 weeks · next Feb 22")
	h.press("esc")
	if got := h.doneDays("Review"); len(got) != 12 {
		t.Fatalf("done = %v", got)
	}

	// A new interval starts its count again: too short a count says none.
	h.press("*", `"2w"`, "enter", "esc", "enter")
	h.wantStatus("last done Feb 14 · next Feb 22")
	if got := h.doneDays("Review"); len(got) != 12 {
		t.Fatalf("done = %v", got)
	}

	// The history is the row's own and outlasts a restart.
	again := reopen(t, h)
	if got := again.doneDays("Review"); len(got) != 12 {
		t.Fatalf("after a restart done = %v", got)
	}
}

// keptUp reads periods from the interval: months for a monthly row, and
// spans of the count for one that repeats every few days.
func TestKeptUpCountsThePeriodsOfTheInterval(t *testing.T) {
	h := start(t)
	h.clock = time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)
	monthly := []string{"2026-06-03", "2026-07-01", "2026-09-02", "2026-10-30", "2026-11-01", "2026-12-01"}
	if got := h.m.keptUp("1m", monthly, nil); got != "6 of 7 months" {
		t.Fatalf("monthly = %q", got)
	}
	// This month not yet done, the count ends with the last one.
	if got := h.m.keptUp("1m", monthly[:5], nil); got != "5 of 6 months" {
		t.Fatalf("monthly, this month open = %q", got)
	}
	threeDays := []string{"2026-11-30", "2026-12-03", "2026-12-08", "2026-12-12"}
	if got := h.m.keptUp("3d", threeDays, nil); got != "4 of 5 spans of 3 days" {
		t.Fatalf("3d = %q", got)
	}
	if got := h.m.keptUp("1w", []string{"2026-12-01", "2026-12-08"}, nil); got != "" {
		t.Fatalf("two weeks of history = %q", got)
	}
}

// Undo takes the completion back with the dates; redo restores it once,
// with the day the work was done.
func TestUndoAndRedoACompletion(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Review @fri *weekly"`, "esc", "x")
	if got := h.doneDays("Review"); !slices.Equal(got, []string{"2026-11-15"}) {
		t.Fatalf("done = %v", got)
	}
	h.clock = h.clock.Add(48 * time.Hour)
	h.press("u")
	if got := h.doneDays("Review"); len(got) != 0 || h.field("Review", "due") != "2026-11-20" {
		t.Fatalf("undo left done = %v, due %s", got, h.field("Review", "due"))
	}
	h.press("ctrl+r", "ctrl+r")
	if got := h.doneDays("Review"); !slices.Equal(got, []string{"2026-11-15"}) || h.field("Review", "due") != "2026-11-27" {
		t.Fatalf("redo done = %v, due %s", got, h.field("Review", "due"))
	}

	// Closed twice in a day, it is one day done, and undoing the second
	// close keeps it.
	h.press("x", "x", "u")
	if got := h.doneDays("Review"); !slices.Equal(got, []string{"2026-11-15", "2026-11-17"}) {
		t.Fatalf("done = %v", got)
	}

	// Closing and reopening a row under it and editing its interval do not count.
	h.press("o", "tab", `"Step $done"`, "esc", "x", "k", "*", `"3d"`, "enter")
	if got := h.doneDays("Review"); len(got) != 2 {
		t.Fatalf("done = %v", got)
	}

	again := reopen(t, h)
	again.press("u", "u", "u", "u")
	if got := again.doneDays("Review"); !slices.Equal(got, []string{"2026-11-15"}) {
		t.Fatalf("undo after a restart left done = %v", got)
	}
}

// A follow-up closes for good, so it records no completion.
func TestClosingAFollowUpRecordsNoCompletion(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Chase Ann $waiting *3d @@mon"`, "esc", "x")
	if got := h.field("Chase Ann", "state"); got != "done" {
		t.Fatalf("state = %s", got)
	}
	if got := h.doneDays("Chase Ann"); len(got) != 0 {
		t.Fatalf("done = %v", got)
	}
}

// Completions made on two machines meet, each on its own day.
func TestCompletionsSyncByDay(t *testing.T) {
	shared := t.TempDir()
	desk := open(t, filepath.Join(t.TempDir(), "desk.db")).wide()
	lap := open(t, filepath.Join(t.TempDir(), "lap.db")).wide()
	desk.press(":", `"sync `+shared+`"`, "enter", "o", `"Home"`, "enter", "tab", `"Water plants *3d"`, "esc", "x")
	desk.tick()
	lap.clock = lap.clock.Add(24 * time.Hour)
	lap.press(":", `"sync `+shared+`"`, "enter", "j", "x")
	lap.tick()
	desk.tick()
	for _, h := range []*harness{desk, lap} {
		if got := h.doneDays("Water plants"); !slices.Equal(got, []string{"2026-11-15", "2026-11-16"}) {
			t.Fatalf("done = %v", got)
		}
	}
}

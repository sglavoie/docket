package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// timed writes a task under the cursor's row estimated at est, sets it
// doing at nine on a day of its own and done took later, so each pair
// falls inside one local day whatever the zone.
func (h *harness) timed(est string, took time.Duration) {
	h.t.Helper()
	day := h.clock.Local().AddDate(0, 0, 1)
	h.clock = time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, time.Local)
	h.tick()
	n := len(h.m.spans)
	h.press("o", fmt.Sprintf(`"Timed %c%c #est=%s"`, 'a'+n/26, 'a'+n%26, est), "esc", "$", `"doing"`, "enter")
	h.clock = h.clock.Add(took)
	h.press("$", `"done"`, "enter")
}

// paced is the project with n tasks done, each taking twice its estimate.
func paced(t *testing.T, n int) *harness {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 16})
	for range n {
		h.timed("30m", time.Hour)
	}
	return h
}

// Once eight tasks have been timed against their estimates, Today reads
// its estimate at the user's own pace beside the estimate as typed.
func TestTodayReadsItsEstimateAtYourPace(t *testing.T) {
	h := paced(t, timedFrom-1)
	h.press("o", `"Write the report #est=1h"`, "esc", "t", "f", `"Today"`, "enter")
	if got := h.header(); !strings.Contains(got, "· 1h") || strings.Contains(got, "pace") {
		t.Fatalf("seven pairs said a pace: %q", got)
	}
	h.press("f", `"Projects"`, "enter")
	h.timed("30m", time.Hour)
	h.press("f", `"Today"`, "enter")
	if got := h.header(); !strings.Contains(got, "· 1h · ≈ 2h at your pace") {
		t.Fatalf("header = %q", got)
	}
}

// Estimates that hold within a quarter say nothing more, and a task left
// doing overnight is no pair, since it took the night too.
func TestYourPaceIsSaidOnlyWhenTheEstimatesRunOff(t *testing.T) {
	h := project(t)
	for range timedFrom {
		h.timed("1h", 70*time.Minute)
	}
	if got := h.m.yourPace(); got != 0 {
		t.Fatalf("estimates within a quarter read a pace of %v", got)
	}

	h = project(t)
	for range timedFrom - 1 {
		h.timed("30m", time.Hour)
	}
	h.press("o", `"Overnight #est=30m"`, "esc", "$", `"doing"`, "enter")
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("$", `"done"`, "enter")
	if got := h.m.yourPace(); got != 0 {
		t.Fatalf("a task done the next day counted: pace %v from %d pairs", got, len(h.m.spans))
	}
	// Work quicker than its estimate is a pace too.
	h.timed("1h", 20*time.Minute)
	h.timed("1h", 20*time.Minute)
	for range timedFrom {
		h.timed("1h", 20*time.Minute)
	}
	if got := h.m.yourPace(); got < 0.3 || got > 0.4 {
		t.Fatalf("the newest pairs read a pace of %v", got)
	}
}

// The pace is read from the log, so it holds across a restart.
func TestYourPaceIsReadFromTheLog(t *testing.T) {
	h := paced(t, timedFrom)
	again := reopen(t, h)
	if got := again.m.yourPace(); got != 2 {
		t.Fatalf("after a restart the pace is %v", got)
	}
}

// A pick is too big by what it will take, so the size that asks for a
// smaller first step is read at the user's pace.
func TestATaskTooBigAtYourPaceNamesASmallerStep(t *testing.T) {
	h := paced(t, timedFrom)
	h.press("o", `"Draft the plan #est=90m"`, "esc", "t", "k", "j")
	h.wantStatus("est 1h30m, ≈ 3h at your pace, and no step under it: Enter, then o writes a smaller first step")
}

// The pick that makes Today more than a day of work says so, once.
func TestAPickThatFillsTheDaySaysSo(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Migrate the data #est=9h"`, "esc", "t")
	if got := h.msg(); !strings.HasSuffix(got, "Today holds 9h est, more than a day") {
		t.Fatalf("msg = %q", got)
	}
	h.press("k", "A", `" #est=1h"`, "esc", "t")
	if got := h.msg(); strings.Contains(got, "more than a day") {
		t.Fatalf("a day already full said it again: %q", got)
	}

	h = paced(t, timedFrom)
	h.press("o", `"Plan the move #est=5h"`, "esc", "t")
	if got := h.msg(); !strings.HasSuffix(got, "Today holds ≈ 10h at your pace, more than a day") {
		t.Fatalf("msg = %q", got)
	}
}

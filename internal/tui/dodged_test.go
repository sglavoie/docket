package tui

import (
	"strings"
	"testing"
	"time"
)

// dodging picks Second for Today on three days without starting it: t on
// the first day, then each later day t takes the carried pick out and t
// picks it again for the day.
func dodging(t *testing.T) *harness {
	t.Helper()
	h := project(t).wide()
	h.press("t")
	for range 2 {
		h.clock = h.clock.Add(24 * time.Hour)
		h.tick()
		h.press("t", "t")
	}
	return h
}

// A task picked on three days and never started is dodged: the pick that
// makes it so says so, and names the first step that would make it
// startable.
func TestATaskPickedOnThreeDaysAndNeverStartedIsDodged(t *testing.T) {
	h := project(t).wide()
	h.press("t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("t", "t")
	if strings.Contains(h.msg(), "never started") {
		t.Fatalf("two days is no dodge: %q", h.msg())
	}
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("t", "t")
	if got := h.msg(); !strings.HasSuffix(got, "picked on 3 days, never started: Enter, then o writes a smaller first step") {
		t.Fatalf("msg = %q", got)
	}
	// Picking it again on the same day is no fresh day.
	h.press("t", "t")
	if got := h.msg(); !strings.Contains(got, "picked on 3 days") {
		t.Fatalf("msg = %q", got)
	}
	// The cursor's line says it whenever nothing else is said.
	h.press("k", "j")
	if got := h.status(); !strings.Contains(got, "picked on 3 days, never started") {
		t.Fatalf("status = %q", got)
	}
	h.press("k")
	if strings.Contains(h.status(), "never started") {
		t.Fatalf("First is no dodge: %q", h.status())
	}
}

// $dodged and the built-in /dodged find dodged tasks, and each way of
// taking a row up takes it off the list: starting it, or writing a task
// under it to start on.
func TestDodgedListsThePicksThatNeverStarted(t *testing.T) {
	h := dodging(t)
	h.press("/", `"$dodged"`, "enter")
	if got := h.shown(); got != "Project, Second" {
		t.Fatalf("$dodged = %q", got)
	}
	h.press("esc", "F", `"dodged"`, "enter")
	if got := h.shown(); got != "Second" || !h.m.at.flat {
		t.Fatalf("/dodged = %q, flat %t", got, h.m.at.flat)
	}

	// A first step under it is what was missing.
	h.press("esc", "esc", "j", "enter", "o", `"Find the receipt"`, "esc", "esc")
	h.press("/", `"$dodged"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("a row with a step under it is still dodged: %q", got)
	}
	h.press("esc", "u")
	h.press("/", `"$dodged"`, "enter")
	if got := h.shown(); !strings.HasSuffix(got, "Second") {
		t.Fatalf("after undo $dodged = %q", got)
	}

	// Started once, it was never dodged; and undoing the start does not
	// take the start back out of the log.
	h.press("esc", "$", `"doing"`, "enter", "$", `"open"`, "enter")
	h.press("/", `"$dodged"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("a row once started is dodged: %q", got)
	}
}

// What is dodged is read from the log, so it holds across a restart and
// from a shell.
func TestDodgedIsReadFromTheLog(t *testing.T) {
	h := dodging(t)
	again := reopen(t, h).wide()
	again.press("F", `"dodged"`, "enter")
	if got := again.shown(); got != "Second" {
		t.Fatalf("after a restart /dodged = %q", got)
	}
	tree, err := again.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	got := List(tree, again.st, "$dodged", again.now)
	if len(got) != 1 || !strings.HasPrefix(got[0], "Second") {
		t.Fatalf("docket ls $dodged = %q", got)
	}
}

// Picking several dodged rows at once counts them and names the list.
func TestPickingSeveralDodgedRowsNamesTheList(t *testing.T) {
	h := project(t).wide()
	h.press("k", "V", "j", "t", "esc")
	for range 2 {
		h.clock = h.clock.Add(24 * time.Hour)
		h.tick()
		h.press("k", "V", "j", "t", "t", "esc")
	}
	h.press("k", "V", "j", "t", "t")
	if got := h.msg(); !strings.Contains(got, "2 rows picked on 3 days or more, never started: /dodged lists them") {
		t.Fatalf("msg = %q", got)
	}
}

// The tutorial has a row with a past to try it on.
func TestTheTutorHasADodgedRow(t *testing.T) {
	h := start(t).wide()
	h.press(":", `"tutor"`, "enter")
	h.press("F", `"dodged"`, "enter")
	if got := h.shown(); len(h.m.vis) != 1 || !strings.HasPrefix(got, tutorDodged) {
		t.Fatalf("/dodged in the tutorial = %q", got)
	}
	if got := h.status(); !strings.Contains(got, "picked on 3 days, never started") {
		t.Fatalf("status = %q", got)
	}
	h.press("t")
	if got := h.msg(); !strings.Contains(got, "picked on 4 days, never started") {
		t.Fatalf("msg = %q", got)
	}
	// Its past is part of the tutorial's own step: one u takes it all.
	h.press("esc", "u", "u")
	for _, e := range h.m.rowNames {
		if strings.HasPrefix(e.label, tutorDodged) {
			t.Fatal("the tutorial outlived its undo")
		}
	}
}

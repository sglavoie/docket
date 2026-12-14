package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// fitRows are tasks of every kind fit must tell apart, each named by its
// first word.
const fitRows = "Errands\n" +
	"\tFifteen #est=15m #home $open\n" +
	"\tTwenty #est=20m $open\n" +
	"\tExact #est=25m $open\n" +
	"\tOver #est=26m $open\n" +
	"\tStarted #est=20m $doing\n" +
	"\tHeld #est=5m $waiting\n" +
	"\tFinished #est=5m $done\n" +
	"\tLater #est=5m @@+1w $open\n" +
	"\tQuick #quick $open\n" +
	"\tVague #est=soon #quick $open\n" +
	"\tJotted #est=5m $note\n" +
	"\tGym fit check $open\n" +
	"\tRead fit 25m notes $open"

// fitHarness is fitRows under a project, timed n times at a pace of 1.5.
func fitHarness(t *testing.T, n int) *harness {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	for range n {
		h.timed("20m", 30*time.Minute)
	}
	h.pasteText(fitRows)
	return h
}

// fitFilter types a filter key by key, so quotes reach the line.
func (h *harness) fitFilter(query string) string {
	h.press("esc", "esc", "/")
	for _, r := range query {
		h.press(string(r))
	}
	return strings.TrimPrefix(h.shown(), "Project, Errands, ")
}

// listed is what docket ls finds for a filter, by each row's first word.
func (h *harness) listed(query string) string {
	var got []string
	for _, line := range List(h.m.tree, h.st, query, h.now) {
		got = append(got, strings.Fields(line)[0])
	}
	return strings.Join(got, ", ")
}

// With no pace, fit reads each ready task's own estimate against the length,
// a match exactly on it included; a doing task counts its whole estimate.
// A task not ready, or with no readable estimate, never fits.
func TestFitReadsReadyEstimatesWithoutAPace(t *testing.T) {
	h := fitHarness(t, 0)
	if h.m.yourPace() != 0 {
		t.Fatal("no timed work read a pace")
	}
	if got := h.fitFilter("fit 25m"); got != "Fifteen, Twenty, Exact, Started" {
		t.Fatalf("fit 25m = %q", got)
	}
	if got := h.fitFilter("fit 19m"); got != "Fifteen" {
		t.Fatalf("fit 19m = %q", got)
	}
}

// At a pace of 1.5 a 15-minute task takes 22.5 and fits 25 minutes, and a
// 20-minute one takes 30 and does not, unless 30 are free.
func TestFitReadsEstimatesAtYourPace(t *testing.T) {
	h := fitHarness(t, timedFrom)
	if got := h.m.yourPace(); got != 1.5 {
		t.Fatalf("pace = %v", got)
	}
	if got := h.fitFilter("fit 25m"); got != "Fifteen" {
		t.Fatalf("fit 25m = %q", got)
	}
	if got := h.fitFilter("FIT 0.5h"); got != "Fifteen, Twenty, Started" {
		t.Fatalf("FIT 0.5h = %q", got)
	}
	if got := h.listed("fit 30m"); got != "Fifteen, Twenty, Started" {
		t.Fatalf("ls fit 30m = %q", got)
	}
}

// fit and its length are one term among others: with tags, text, a minus
// and groups. fit alone, or with no unit, and a quoted phrase stay text.
func TestFitCombinesAndLeavesTextAlone(t *testing.T) {
	h := fitHarness(t, 0)
	for query, want := range map[string]string{
		"fit 25m #home":        "Fifteen",
		"twenty fit 25m":       "Twenty",
		"fit 25m -#home $open": "Twenty, Exact",
		"-fit 25m $open #est":  "Over, Later, Vague",
		"( fit 10m | #quick )": "Quick, Vague",
		"fit":                  "Gym, Read",
		"fit check":            "Gym",
		"fit 25":               "Read",
		`"fit 25m"`:            "Read",
		"#est<15m":             "Fifteen, Held, Later, Jotted, Finished",
	} {
		if got := h.listed(query); got != want {
			t.Errorf("ls %q = %q, want %q", query, got, want)
		}
	}
	if got := readBack("fit 25m #home", h.m.today()); got != "ready, and its #est fits 25m at your pace and #home" {
		t.Fatalf("read back = %q", got)
	}
}

// A saved fit filter finds what the line did, after a restart too, and
// docket ls finds the same rows over the same scope.
func TestASavedFitFilterMatchesTheShell(t *testing.T) {
	h := fitHarness(t, timedFrom)
	if got := h.fitFilter("fit 25m #home"); got != "Fifteen" {
		t.Fatalf("fit 25m #home = %q", got)
	}
	h.press("enter")
	h.command("save window")
	again := reopen(t, h)
	again.press("F", `"/window"`, "enter")
	if got := strings.TrimPrefix(again.shown(), "Project, Errands, "); got != "Fifteen" {
		t.Fatalf("saved /window = %q", got)
	}
	if got := again.listed("fit 25m #home"); got != "Fifteen" {
		t.Fatalf("ls = %q", got)
	}
	if got := again.listed("fit 30m"); got != "Fifteen, Twenty, Started" {
		t.Fatalf("ls after restart = %q", got)
	}
}

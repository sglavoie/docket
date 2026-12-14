package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Once ten long runs are in the log, "start here" names the pick that
// suits the hour: long work in the hours it gets finished in, and a small
// pick outside them.
func TestStartHereNamesThePickThatSuitsTheHour(t *testing.T) {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 180, Height: 16})
	// Each run is from nine to twenty to ten, on a day of its own.
	for range hoursFrom - 1 {
		h.timed("40m", 40*time.Minute)
	}
	h.press("o", `"Email Ana #quick"`, "esc", "t", "o", `"Draft report #est=1h"`, "esc", "t")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Email Ana, first in Today" {
		t.Fatalf("nine long runs named hours: %q", got)
	}
	h.timed("40m", 40*time.Minute)
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Draft report, long work at an hour you finish it" {
		t.Fatalf("at twenty to ten: %q", got)
	}
	if got := picksSay(h.m, false); !slices.Equal(got, []string{"Draft report, long work at an hour you finish it", "Email Ana, first in Today", "First · /suggest lists more"}) {
		t.Fatalf("candidates at twenty to ten: %q", got)
	}
	h.clock = h.clock.Add(5 * time.Hour)
	h.tick()
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Email Ana, a small one outside the hours you finish long work" {
		t.Fatalf("in the afternoon: %q", got)
	}
	if got := picksSay(h.m, false); !slices.Equal(got, []string{"Email Ana, a small one outside the hours you finish long work", "Draft report, next in Today", "First · /suggest lists more"}) {
		t.Fatalf("candidates in the afternoon: %q", got)
	}
	// With no pick that suits the hour, the first in Today's order is named.
	h.press("f", `"Today"`, "enter", "gg", "x")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Draft report, first in Today" {
		t.Fatalf("no small pick left: %q", got)
	}
}

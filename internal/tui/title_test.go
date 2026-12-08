package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestTheWindowTitleAndProgressCountWhatWaits(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tFirst\n\tSecond\n\tLate @2026-11-01")
	v := h.m.View()
	if v.WindowTitle != "Docket · overdue 1" {
		t.Fatalf("title = %q", v.WindowTitle)
	}
	if v.ProgressBar == nil || v.ProgressBar.State != tea.ProgressBarNone {
		t.Fatalf("progress with nothing picked = %+v", v.ProgressBar)
	}
	h.press("a", `"Buy milk"`, "enter", "esc")
	h.press("g", "g", "j", "t", "j", "t")
	v = h.m.View()
	if v.WindowTitle != "Docket · inbox 1 · today 2 · overdue 1" {
		t.Fatalf("title = %q", v.WindowTitle)
	}
	if p := v.ProgressBar; p == nil || p.State != tea.ProgressBarWarning || p.Value != 0 {
		t.Fatalf("progress = %+v", p)
	}
	// Closing a pick fills the bar; with nothing overdue it is no warning.
	h.press("x")
	h.press("j", `"@"`, "backspace", `"-@"`, "enter")
	v = h.m.View()
	if v.WindowTitle != "Docket · inbox 1 · today 1" {
		t.Fatalf("title = %q", v.WindowTitle)
	}
	if p := v.ProgressBar; p == nil || p.State != tea.ProgressBarDefault || p.Value != 50 {
		t.Fatalf("progress = %+v", p)
	}
}

// The terminal's title names the row in hand and how long it has been in
// hand, so it is seen from behind other windows.
func TestTheTitleNamesTheRowInHand(t *testing.T) {
	h := project(t).wide()
	h.press("$", `"doing"`, "enter")
	h.clock = h.clock.Add(25 * time.Minute)
	h.tick()
	if got := h.m.View().WindowTitle; got != "Docket · doing Second 25m" {
		t.Fatalf("title = %q", got)
	}
	h.press("k", "$", `"doing"`, "enter")
	if got := h.m.View().WindowTitle; got != "Docket · 2 doing" {
		t.Fatalf("title = %q", got)
	}
	h.press("x", "j", "x")
	if got := h.m.View().WindowTitle; got != "Docket" {
		t.Fatalf("title = %q", got)
	}
}

// Inside Docket.app the pane tells the title bar the project's colour, once
// each time it changes, and gives the palette entry back on quitting.
func TestDocketAppIsToldTheProjectsColour(t *testing.T) {
	h := project(t).wide()
	h.m.Tint = true
	h.press("k", "k", "~", `"#ff8800"`, "enter", "enter")
	if want := "\x1b]4;255;rgb:ff/88/00\x1b\\"; h.m.tinted != want {
		t.Fatalf("tinted = %q, want %q", h.m.tinted, want)
	}
	if _, cmd := h.m.Update(restMsg{}); cmd != nil {
		if msg := cmd(); msg != nil {
			t.Fatalf("the same tint is told again: %#v", msg)
		}
	}
	h.press("esc")
	g := h.m.colors().ground
	if want := "\x1b]4;255;rgb:" + hex2(g[0]) + "/" + hex2(g[1]) + "/" + hex2(g[2]) + "\x1b\\"; h.m.tinted != want {
		t.Fatalf("outside a project, tinted = %q, want the pane's %q", h.m.tinted, want)
	}
	if h.m.untint() == nil {
		t.Fatal("quitting keeps the palette entry")
	}
}

func hex2(v float64) string {
	const digits = "0123456789abcdef"
	n := int(v)
	return string([]byte{digits[n/16], digits[n%16]})
}

// Past its estimate, the title says so in a part of its own, since a title
// has no colour: Docket.app reads the part to colour the menu bar.
func TestTheTitleSaysTheRowInHandIsPastItsEstimate(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Write $doing #est=20m"`, "esc")
	h.clock = h.clock.Add(20 * time.Minute)
	h.tick()
	if got := h.m.View().WindowTitle; got != "Docket · doing Write 20m" {
		t.Fatalf("title at its estimate = %q", got)
	}
	h.clock = h.clock.Add(5 * time.Minute)
	h.tick()
	if got := h.m.View().WindowTitle; got != "Docket · doing Write 25m · past est 20m" {
		t.Fatalf("title past its estimate = %q", got)
	}
}

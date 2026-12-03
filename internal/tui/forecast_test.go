package tui

import (
	"strings"
	"testing"

	"github.com/sglavoie/docket/internal/sigil"
)

// steady makes a project of ten tasks five days ago and closes one on each
// day since, so five are left and every day of its pace closed one: the
// work lands on the fifth day from today, today being the first.
func steady(t *testing.T) (*harness, string) {
	t.Helper()
	h := start(t).wide()
	now := h.clock
	h.clock = now.AddDate(0, 0, -5)
	h.press("o", `"Project"`, "enter", "tab")
	for i := 1; i <= 10; i++ {
		h.press(`"Task `+string(rune('0'+i%10))+`"`, "enter")
	}
	h.press("esc")
	for d := 5; d >= 1; d-- {
		h.clock = now.AddDate(0, 0, -d)
		h.tick()
		h.press("x", "k")
	}
	h.clock = now
	h.tick()
	day := now.AddDate(0, 0, 4).Format("2006-01-02")
	label, _ := sigil.DueLabel(day, now)
	return h, strings.TrimPrefix(label, "@")
}

func TestAProjectHeaderSaysWhenItsWorkLands(t *testing.T) {
	h, day := steady(t)
	h.press("gf")
	if got := h.header(); !strings.Contains(got, "5 to do · lands by "+day) {
		t.Fatalf("header = %q, want it to land by %s", got, day)
	}
	// A task added today is not yet part of the pace, but it is left.
	h.press("o", `"Another"`, "esc")
	if got := h.header(); !strings.Contains(got, "6 to do · lands by ") || strings.Contains(got, "lands by "+day) {
		t.Fatalf("one more task lands as soon: %q", got)
	}
}

func TestAProjectHeaderWarnsWhenItsPaceMissesItsDeadline(t *testing.T) {
	h, day := steady(t)
	h.press("gg", "@", `"+2d"`, "enter", "j", "gf")
	due, _ := sigil.DueLabel(h.clock.AddDate(0, 0, 2).Format("2006-01-02"), h.clock)
	want := "due " + strings.TrimPrefix(due, "@") + " · at this pace " + day
	if got := h.header(); !strings.Contains(got, want) {
		t.Fatalf("header = %q, want %q", got, want)
	}
	if raw := h.raw(); !strings.Contains(raw, h.m.colors().warn+want) {
		t.Fatalf("the missed deadline is not in the warning colour: %q", raw)
	}
	// A deadline the pace makes is no warning.
	h.press("ctrl+o", "gg", "@", `"+9d"`, "enter", "j", "gf")
	if got := h.header(); !strings.Contains(got, "lands by "+day) {
		t.Fatalf("header = %q", got)
	}
}

func TestAProjectWithLittlePaceSaysNoLandingDay(t *testing.T) {
	h := project(t).wide()
	h.press("x", "gf")
	if got := h.header(); strings.Contains(got, "lands") {
		t.Fatalf("a day's pace says a landing day: %q", got)
	}
}

// A project that grows as fast as it closes never lands, which is said only
// against a deadline.
func TestLandingNeedsWorkThatShrinks(t *testing.T) {
	p := &projectPace{left: 3}
	for i := range paceDays {
		p.closed[i], p.added[i] = 1, 1
	}
	if _, known, lands := landing("p", p); !known || lands {
		t.Fatalf("known %v, lands %v", known, lands)
	}
	p.added = [paceDays]int{}
	if days, _, lands := landing("p", p); !lands || days != 3 {
		t.Fatalf("days %d, lands %v", days, lands)
	}
	// The same pace says the same day.
	p.closed[0], p.closed[1] = 0, 4
	first, _, _ := landing("p", p)
	for range 5 {
		if again, _, _ := landing("p", p); again != first {
			t.Fatalf("%d then %d", first, again)
		}
	}
}

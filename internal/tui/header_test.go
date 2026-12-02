package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestHeaderCountsAndSums(t *testing.T) {
	t.Run("held rows count themselves, not subtrees or context", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Parent #est=1 $open\n\tChild #est=30m $open")
		h.press("g", "g", "t", "f", `"Today"`, "enter")
		if got := h.header(); got != "Today  · 1 ready · 1h" {
			t.Fatalf("list counted descendants: %q", got)
		}
		h.press("f", `"Projects"`, "enter", "/", `"Child"`, "enter")
		if got := h.header(); got != "Projects  · 1 to do · 30m  / Child" {
			t.Fatalf("filter counted context ancestor: %q", got)
		}
		h.press("esc", "/", `"#est"`, "enter")
		if got := h.header(); got != "Projects  · 2 to do · 1h30m  / #est" {
			t.Fatalf("filter counted descendants twice: %q", got)
		}
		h.press("esc", "g", "g", "enter")
		if got := h.header(); got != "Parent  · 1 to do · 30m" {
			t.Fatalf("outline counted its root: %q", got)
		}
		h.press("#", `"est=2"`, "enter")
		if got := h.header(); got != "Parent  · 1 to do · 2h" {
			t.Fatalf("estimate edit left stale totals: %q", got)
		}
		h.press("u")
		if got := h.header(); got != "Parent  · 1 to do · 30m" {
			t.Fatalf("undo left stale totals: %q", got)
		}
	})
	h := start(t).wide()
	h.pasteText("Project\n\tStorage:\n\t\tBuild #est=1.5h $doing\n\t\tWait #est=30m $waiting\n\t\tReview #est=2d $open\n\t\tBare #est=2 $open\n\t\tUnreadable #est=oops $open\n\t\tDone #est=99h $done\n\t\tCanceled #est=99h $canceled\n\t\tParked #est=99h $parked\n\t\tNote #est=99h $note\n\tOutside $open")
	wantHeader := func(want string) {
		t.Helper()
		if got := h.header(); got != want {
			t.Fatalf("header = %q, want %q", got, want)
		}
	}
	wantHeader("Projects  · 6 to do · 20h")
	h.press("g", "g", "enter", "h")
	wantHeader("Project  · 6 to do · 20h")
	if !strings.Contains(h.rows(), "▸ Storage: ━──── 1/6") || strings.Contains(h.rows(), "Build") {
		t.Fatalf("folded outline =\n%s", h.rows())
	}
	h.press("enter")
	wantHeader("Project › Storage  · 5 to do · 20h")
	h.press("g", "g", "t", "j", "t", "f", `"Today"`, "enter")
	wantHeader("Today  · 1 ready · 1 waiting · 2h")
	h.press("g", "g", "x")
	wantHeader("Today  · 1 waiting · 1 done")
	h.press("j", "x")
	wantHeader("Today  · all 2 done") // Held closed rows add no estimate; Today counts them as done.
	h.press("f", `"Projects"`, "enter", "/", `"#est"`, "enter")
	wantHeader("Projects  · 3 to do · 18h  / #est")
	h.press("/", `" "`, "ctrl+t", "enter") // after a space Tab completes nothing
	wantHeader("Projects  · 3 to do · 18h  / #est  (flat)")
	h.press("esc", "/", `"Unreadable"`, "enter")
	wantHeader("Projects  · 1 to do  / Unreadable  (flat)")
	h.press("x")
	wantHeader("Projects  / Unreadable  (flat)")

	for _, tc := range []struct{ value, sum string }{
		{"30m", "30m"}, {"1.5h", "1h30m"}, {"2d", "16h"}, {"2", "2h"},
		{"0", "0m"}, {"0.01h", "1m"}, {"oops", ""}, {"NaN", ""}, {"Inf", ""}, {"-2h", ""},
	} {
		t.Run(tc.value, func(t *testing.T) {
			h := start(t).wide()
			h.pasteText("Work #est=" + tc.value + " $open\nOther $note")
			want := "Projects  · 1 to do"
			if tc.sum != "" {
				want += " · " + tc.sum
			}
			if got := h.header(); got != want {
				t.Fatalf("header = %q, want %q", got, want)
			}
		})
	}
}

// The focused pane shades its header, so focus shows in a pane with no rows.
func TestFocusedPaneShadesItsHeader(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Empty")
	h.press("g", "g", "enter")
	if len(h.m.vis) != 0 {
		t.Fatalf("rows = %q", h.rows())
	}
	shaded := func() bool {
		lines, _, _ := h.m.paneLines(60, 10)
		return strings.HasPrefix(lines[0], h.m.colors().text+h.m.colors().header)
	}
	if !shaded() {
		t.Fatal("the focused pane's header is not shaded")
	}
	h.press("tab")
	if shaded() {
		t.Fatal("the header is shaded while the sidebar has focus")
	}
	h.press("tab")
	if !shaded() {
		t.Fatal("the header is not shaded once focus returns")
	}
}

func TestTodayDrawsTheWeek(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Pick $open")
	h.doneOn(1, 4)
	h.doneOn(2, 2)
	h.doneOn(4, 1)
	h.doneOn(10, 1)
	h.press("gg", "t", "f", `"Today"`, "enter")
	// Four days in the reckoning are too few for a usual day, so the week
	// is not drawn either.
	if got := h.header(); strings.Contains(got, "7d") {
		t.Fatalf("too little history: %q", got)
	}
	h.press("f", `"Projects"`, "enter")
	h.doneOn(20, 1)
	h.press("f", `"Today"`, "enter")
	// Six days ago, five, four, three, two, yesterday, today: a blank is a
	// day that finished nothing, and the busiest day is the full bar.
	if got := h.header(); !strings.HasSuffix(got, "usually 1 a day · 7d   ▂ ▄█") {
		t.Fatalf("the week: %q", got)
	}
	// Today's bar grows as the day is finished, in the text colour.
	h.press("x")
	if got := h.header(); !strings.HasSuffix(got, "7d   ▂ ▄█▂") {
		t.Fatalf("today's bar: %q", got)
	}
	if raw := h.raw(); !strings.Contains(raw, darkPalette.dim+"7d   ▂ ▄█"+sgrReset) {
		t.Fatalf("today's bar is not in the text colour:\n%q", raw)
	}
	// A narrow line gives the week up before anything else.
	h.m.Update(tea.WindowSizeMsg{Width: 76, Height: 16})
	if got := h.header(); strings.Contains(got, "7d") || !strings.Contains(got, "usually 1 a day") {
		t.Fatalf("narrow: %q", got)
	}
}

// Closing the last pick of the day stands the week's bars up one day after
// another, today last, and then leaves them at their heights.
func TestAFinishedDayRaisesTheWeek(t *testing.T) {
	riseEvery = time.Millisecond
	t.Cleanup(func() { riseEvery = 0 })
	h := start(t).wide()
	h.pasteText("Pick $open")
	for _, d := range []int{1, 2, 4, 10, 20} {
		h.doneOn(d, 1)
	}
	h.press("gg", "t", "f", `"Today"`, "enter", "x")
	if h.m.riseFrame != 1 || !strings.HasSuffix(h.header(), "7d") {
		t.Fatalf("the rise does not start with no bars: %q", h.header())
	}
	// Six days ago, five, four, three, two, yesterday, today: each stands
	// up from the lowest bar in its turn.
	steps := map[int]string{3: "7d   ▁", 4: "7d   █", 5: "7d   █ ▁", 6: "7d   █ █▁", 7: "7d   █ ██▁", 8: "7d   █ ███"}
	for frame := 3; frame <= 8; frame++ {
		h.m.Update(riseMsg{h.m.riseGen, frame})
		if got := h.header(); !strings.HasSuffix(got, steps[frame]) {
			t.Fatalf("frame %d: %q, want it to end %q", frame, got, steps[frame])
		}
	}
	h.m.Update(riseMsg{h.m.riseGen, 0})
	if got := h.header(); !strings.HasSuffix(got, "7d   █ ███") {
		t.Fatalf("after the rise: %q", got)
	}
}

// The header says where the pane is among its rows once they overflow it,
// and nothing while every row is on screen.
func TestHeaderRulesTheOverflowingPane(t *testing.T) {
	h := work(t)
	if h.header() != "Projects  · 4 to do" {
		t.Fatalf("header = %q", h.header())
	}
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 5})
	for _, step := range []struct{ keys, want string }{
		{"gg", "Top"}, {"j", "Top"}, {"jj", "33%"}, {"G", "Bot"},
	} {
		h.press(`"` + step.keys + `"`)
		if got := h.header(); !strings.HasPrefix(got, "Projects  · 4 to do  ") || !strings.HasSuffix(got, " "+step.want) {
			t.Fatalf("after %s header = %q, want it to end in %s", step.keys, got, step.want)
		}
	}
	// Too narrow for both, the place keeps the line.
	h.m.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
	if got := strings.TrimRight(h.lines()[0], " "); got != "Projects  · 4 to do" {
		t.Fatalf("narrow header = %q", got)
	}
}

// The header reads in three weights: the place, what is said about it, and a
// held filter, which hides rows. A standing hint is dimmer than a message.
func TestHeaderAndHintsCarryTheirWeight(t *testing.T) {
	h := work(t)
	c := h.m.colors()
	raw := func(n int) string {
		lines := strings.Split(h.m.View().Content, "\n")
		return lines[(n+len(lines))%len(lines)]
	}
	// The place is the last name; the way to it is dim.
	at := h.m.at
	h.m.at.root = h.m.vis[h.m.cursor].id
	if got := h.m.paneHeader(80, ""); !strings.HasPrefix(got, c.dim+"Beta › "+sgrReset+"Fix cache") {
		t.Fatalf("header = %q", got)
	}
	h.m.at = at
	h.press("/", `"#bug"`, "enter")
	if got := raw(0); !strings.Contains(got, c.accent+"/ #bug"+sgrReset) || !strings.Contains(got, c.dim+"  · 3 to do"+sgrReset) {
		t.Fatalf("filtered header = %q", got)
	}
	h.press("esc", "g", "g", "A")
	if got := raw(-1); !strings.Contains(got, c.dim+"Enter next row") {
		t.Fatalf("hint = %q", got)
	}
	h.press("esc", "g", "p")
	if got := raw(-1); h.msg() == "" || strings.Contains(got, c.dim+h.msg()) {
		t.Fatalf("message = %q, drawn %q", h.msg(), got)
	}
}

// A header too narrow for its whole path gives up the rows above the place,
// from the project down, and keeps the place; a heading drops its colon
// there as it does in the pickers.
func TestANarrowHeaderKeepsThePlace(t *testing.T) {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"Storage:"`, "enter", "tab",
		`"Decide op-log format"`, "enter", "tab", `"// per field"`, "esc", "k", "enter")
	for width, want := range map[int]string{
		60: "Project › Storage › Decide op-log format",
		36: "… › Storage › Decide op-log format",
		30: "… › Decide op-log format",
		20: "… › Decide op-log f…",
	} {
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: 12})
		if h.header() != want {
			t.Fatalf("at %d columns header = %q, want %q", width, h.header(), want)
		}
	}
}

// A project's header draws its own last seven days once two of them have
// finished something under it.
func TestAProjectHeaderDrawsItsWeek(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x", "k", "enter")
	if strings.Contains(h.header(), "7d") || !strings.HasPrefix(h.header(), "Project") {
		t.Fatalf("one day draws bars: %q", h.header())
	}
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("j", "x")
	if got := h.header(); !strings.HasSuffix(got, "Project  · 7d      ██") {
		t.Fatalf("header = %q", got)
	}
}

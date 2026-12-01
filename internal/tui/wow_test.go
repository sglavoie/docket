package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Each ancestor the pane shows draws a faint guide under its glyph, and the
// guide of the cursor's own siblings is a step brighter.
func TestIndentGuidesShowTheOutlinesShape(t *testing.T) {
	h := project(t)
	h.press("o", "tab", `"Deep"`, "esc", "k")
	if got, want := h.guideRows(), strings.Join([]string{
		"  ▾ Project",
		"  │ ○ First",
		"▌ │ ○ Second",
		"  │ │ ○ Deep",
	}, "\n"); got != want {
		t.Fatalf("guides:\n%s\n\nwant:\n%s", got, want)
	}
	c := darkPalette
	raw := h.m.View().Content
	if strings.Count(raw, c.dim+guideMark) != 3 {
		t.Fatalf("the cursor's group is not drawn brighter on its three rows:\n%q", raw)
	}
	if strings.Count(raw, c.guide+guideMark) != 1 {
		t.Fatalf("the guide outside the cursor's group is not faint:\n%q", raw)
	}
}

// A closed row recedes toward the pane day by day after it closed, so a
// project reads as the work it has left. The cursor's row keeps dim.
func TestClosedRowsRecedeWithAge(t *testing.T) {
	h := project(t)
	h.press("k", "x", "j") // First is done today; the cursor rests on Second
	c := darkPalette
	if raw := h.m.View().Content; !strings.Contains(raw, c.dim+"✓") {
		t.Fatalf("a row done today is not dim:\n%q", raw)
	}
	h.clock = h.clock.Add(14 * 24 * time.Hour)
	half := towards(rgbOfSGR(c.dim), c.ground, closedFadeMax/2)
	if raw := h.m.View().Content; !strings.Contains(raw, half+"✓") || !strings.Contains(raw, half+"First") {
		t.Fatalf("a row done two weeks ago has not receded halfway:\n%q", raw)
	}
	h.clock = h.clock.Add(60 * 24 * time.Hour)
	full := towards(rgbOfSGR(c.dim), c.ground, closedFadeMax)
	if raw := h.m.View().Content; !strings.Contains(raw, full+"✓") {
		t.Fatalf("a row done long ago has not receded fully:\n%q", raw)
	}
	h.press("k")
	if raw := h.m.View().Content; strings.Contains(raw, full+"✓") {
		t.Fatalf("the cursor's row has receded:\n%q", raw)
	}
}

// A heading draws its progress as a bar before its count, and while a row
// under it is lit as done, the bar's filled edge is lit in the accent.
func TestHeadingProgressBarLightsAsARowCloses(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Plan:\n\tOne\n\tTwo\n\tThree\n\tFour")
	h.press("g", "g")
	if !strings.Contains(h.rows(), "Plan: ───── 0/4") {
		t.Fatalf("no empty bar:\n%s", h.rows())
	}
	closeFlashFor = time.Second
	t.Cleanup(func() { closeFlashFor = 0 })
	h.press("j", "x")
	if !strings.Contains(h.rows(), "Plan: ━──── 1/4") {
		t.Fatalf("bar does not fill:\n%s", h.rows())
	}
	c := darkPalette
	if raw := h.m.View().Content; !strings.Contains(raw, c.accent+"━"+c.guide+"────") {
		t.Fatalf("the bar's edge is not lit while the row is:\n%q", raw)
	}
	h.m.Update(flashMsg{h.m.flashGen})
	if raw := h.m.View().Content; !strings.Contains(raw, c.dim+c.dim+"━"+c.guide+"────") {
		t.Fatalf("the bar's edge stays lit after the light:\n%q", raw)
	}
	h.press("j", "x", "j", "x", "j", "x")
	if !strings.Contains(h.rows(), "Plan: ━━━━━ 4/4") {
		t.Fatalf("a finished heading's bar is not full:\n%s", h.rows())
	}
}

// While a day is typed, its weeks are drawn above or below it, the day
// reversed and each day coloured by the deliveries already due on it; the
// status line still names the day and says how many are due then.
func TestTypingADayShowsItsWeeks(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Work"`, "enter", "tab", `"Report @fri"`, "enter", `"Slides @fri"`, "enter", `"Taxes @fri"`, "esc")
	h.press("o", `"Draft @fri"`)
	screen := strings.Join(h.lines(), "\n")
	for _, want := range []string{"Mo Tu We Th Fr Sa Su Nov 2026", "16 17 18 19 20 21 22", "23 24 25 26 27 28 29"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q:\n%s", want, screen)
		}
	}
	if got := h.status(); !strings.Contains(got, "@fri is Fri Nov 20 · in 5 days · 3 due then") {
		t.Fatalf("status = %q", got)
	}
	c := darkPalette
	if raw := h.m.View().Content; !strings.Contains(raw, c.alert+sgrBold+sgrReverse+sgrBold+"20") {
		t.Fatalf("the chosen, full day is not drawn reversed in the alert colour:\n%q", raw)
	}
	h.press("esc")
	if strings.Contains(strings.Join(h.lines(), "\n"), "Mo Tu We") {
		t.Fatal("the weeks stay after typing ends")
	}
}

// The one row doing breathes: its glyph eases from the accent toward the
// pane and back, frame by frame, while the window has focus. Two rows
// doing, or a window behind others, hold still.
func TestTheOneDoingRowPulses(t *testing.T) {
	pulseEvery = time.Millisecond
	t.Cleanup(func() { pulseEvery = 0 })
	h := project(t)
	h.press("$", `"doing"`, "enter")
	c := darkPalette
	h.clock = time.UnixMilli(h.clock.UnixMilli() - h.clock.UnixMilli()%pulsePeriod.Milliseconds())
	if raw := h.m.View().Content; !strings.Contains(raw, c.accent+"●") {
		t.Fatalf("the top of a breath is not the accent:\n%q", raw)
	}
	h.clock = h.clock.Add(pulsePeriod / 2)
	foot := towards(rgbOfSGR(c.accent), c.ground, pulseDepth) + "●"
	if raw := h.m.View().Content; !strings.Contains(raw, foot) {
		t.Fatalf("the foot of a breath has not eased toward the pane:\n%q", raw)
	}
	if _, cmd := h.m.Update(pulseMsg{}); cmd == nil {
		t.Fatal("the pulse asks for no next frame")
	}
	h.m.Update(tea.BlurMsg{})
	h.m.Update(pulseMsg{})
	if h.m.pulseOn() {
		t.Fatal("the pulse goes on behind other windows")
	}
	h.m.Update(tea.FocusMsg{})
	h.press("k", "$", `"doing"`, "enter")
	if h.m.pulseOn() {
		t.Fatal("two rows doing pulse")
	}
}

// An undo lights the rows it brought back, as a copy lights what it took,
// so what came back is seen.
func TestUndoLightsWhatCameBack(t *testing.T) {
	flashFor = time.Second
	t.Cleanup(func() { flashFor = 0 })
	h := project(t)
	h.press("d", "d", "u")
	if !h.m.flashed[h.m.vis[h.m.cursor].id] {
		t.Fatalf("the row brought back is not lit: %v", h.m.flashed)
	}
	if raw := h.m.View().Content; !strings.Contains(raw, darkPalette.flash) {
		t.Fatalf("no row is drawn lit:\n%q", raw)
	}
	h.m.Update(flashMsg{h.m.flashGen})
	if len(h.m.flashed) != 0 {
		t.Fatal("the light stays")
	}
}

// A jump eases the pane toward where it lands over a few frames, the cursor
// already there from the first, and a short move is drawn at once.
func TestAJumpGlides(t *testing.T) {
	glideEvery = time.Millisecond
	t.Cleanup(func() { glideEvery = 0 })
	h := start(t)
	var rows []string
	for i := range 40 {
		rows = append(rows, "Row "+strconv.Itoa(i))
	}
	h.pasteText(strings.Join(rows, "\n"))
	h.press("g", "g")
	h.m.Update(glideMsg{h.m.glideGen, 0})
	first := func() string { return strings.TrimSpace(strings.Split(h.rows(), "\n")[0]) }
	if got := first(); got != "▌ · Row 0" {
		t.Fatalf("top: %q", got)
	}
	h.press("G")
	if h.m.cursor != 39 {
		t.Fatalf("the cursor is not where G put it: %d", h.m.cursor)
	}
	mid := first()
	if mid == "· Row 0" || strings.Contains(h.rows(), "Row 39") {
		t.Fatalf("the first frame does not stand between:\n%s", h.rows())
	}
	for frame := 2; frame <= glideFrames; frame++ {
		h.m.Update(glideMsg{h.m.glideGen, frame})
	}
	h.m.Update(glideMsg{h.m.glideGen, 0})
	if !strings.Contains(h.rows(), "▌ · Row 39") {
		t.Fatalf("the glide does not settle on the cursor:\n%s", h.rows())
	}
}

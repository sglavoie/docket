package tui

import (
	"strings"
	"testing"
	"time"
)

func TestNumbersCountFromTheCursor(t *testing.T) {
	h := countOutline(t, 4)
	h.command("numbers")
	h.want("1  ▌ ○ Task 00", " 1   ○ Task 01", " 2   ○ Task 02", " 3   ○ Task 03")
	h.press("2", "j")
	h.want(" 2   ○ Task 00", " 1   ○ Task 01", "3  ▌ ○ Task 02", " 1   ○ Task 03")
	// The cursor's own number is its place, which a count before G names.
	h.press("1", "G")
	h.want("1  ▌ ○ Task 00", " 1   ○ Task 01", " 2   ○ Task 02", " 3   ○ Task 03")
	h.press("4", "g", "g")
	h.want(" 3   ○ Task 00", " 2   ○ Task 01", " 1   ○ Task 02", "4  ▌ ○ Task 03")
	h.press("2", "G")
	h.want(" 1   ○ Task 00", "2  ▌ ○ Task 01", " 1   ○ Task 02", " 2   ○ Task 03")
	h.press("j")
	// The number is the count: d2k takes the cursor's row and two above.
	h.press("d", "2", "k")
	h.want("1  ▌ ○ Task 03")
	h.press("u")
	// Typing keeps its place beside the numbers.
	h.press("A")
	if c := h.m.View().Cursor; c == nil || c.X != h.m.numberCols()+4+len("Task 00") {
		t.Fatalf("caret = %+v", c)
	}
	h.press("esc")
	h = open(t, h.path)
	h.press("enter")
	h.want("1  ▌ ○ Task 00", " 1   ○ Task 01", " 2   ○ Task 02", " 3   ○ Task 03")
	h.command("numbers")
	h.want("▌ ○ Task 00", "  ○ Task 01", "  ○ Task 02", "  ○ Task 03")
}

func TestClosedRowsCanBeLeftOut(t *testing.T) {
	h := work(t)
	h.press("x", ":", `"closed"`, "enter")
	if h.msg() != "closed rows hidden" || h.header() != "Projects  · 3 to do  · closed hidden" {
		t.Fatalf("msg = %q, header = %q", h.msg(), h.header())
	}
	h.want(
		"  ▾ Beta",
		"▌ ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	// A row closed here stays until the place is left.
	h.press("j", "x", "j")
	h.want(
		"  ▾ Beta",
		"  ▾ Alpha",
		"    ✓ Fix login ! #bug",
		"▌   ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	h.press("f", `"beta"`, "enter")
	h.want("  Nothing open here. :closed shows the closed rows.")
	h.press("f", `"proj"`, "enter")
	h.want(
		"  ▾ Beta",
		"  ▾ Alpha",
		"▌   ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)

	// Lists and filters name what they show, so they still show it; and
	// the setting outlives the session.
	h.press("/", `"fix"`, "enter")
	h.want(
		"  ▾ Beta",
		h.edge("▌   ✓ Fix cache", "#bug"),
		"  ▾ Alpha",
		h.edge("    ✓ Fix login !", "#bug"),
	)
	again := reopen(t, h)
	again.want(
		"▌ ▾ Beta",
		"  ▾ Alpha",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	again.press(":", `"closed"`, "enter")
	again.want(
		"▌ ▾ Beta",
		"    ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ✓ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

// The row being typed shows the glyph of what its line makes it so far, so
// what Enter will keep is seen before it is pressed.
func TestTheTypedRowShowsWhatItWillBe(t *testing.T) {
	h := work(t)
	h.press("g", "g", "j", "o", `"Call"`)
	h.want("  ▾ Beta", "    ○ Fix cache #bug", "▌   ○ Call", "  ▾ Alpha", "    ○ Fix login ! #bug", "    ○ Write docs @fri #docs", "    ○ Refactor auth #bug")
	h.press(`" $w"`)
	if got := strings.Split(h.rows(), "\n")[2]; got != "▌   ◔ Call $w" {
		t.Fatalf("typed state = %q", got)
	}
	h.press("ctrl+u", `"Later:"`)
	if got := strings.Split(h.rows(), "\n")[2]; got != "▌   · Later:" {
		t.Fatalf("typed heading = %q", got)
	}
	h.press("esc")
	if got := strings.Split(h.rows(), "\n")[2]; got != "▌   · Later:" {
		t.Fatalf("kept heading = %q", got)
	}
	// Retyping an existing row previews it the same way.
	h.press("k", "A", `" $done"`)
	if got := strings.Split(h.rows(), "\n")[1]; got != "▌   ✓ Fix cache #bug $done" {
		t.Fatalf("retyped = %q", got)
	}
}

// An overdue project is told by weight as well as colour, and Today says
// how much of it is done.
func TestOverdueIsBoldAndTodayCountsWhatIsDone(t *testing.T) {
	h := work(t).wide()
	h.press("g", "g", "j", "@", `"2020-01-01"`, "enter", "t", "j", "j", "t")
	if raw := h.m.View().Content; !strings.Contains(raw, darkPalette.alert+sgrBold+"@"+sgrReset) {
		t.Fatalf("overdue mark is not bold:\n%q", raw)
	}
	h.press("f", `"Today"`, "enter")
	if h.header() != "Today  · 2 ready · 1 overdue" {
		t.Fatalf("header = %q", h.header())
	}
	h.press("x")
	if h.header() != "Today  · 1 ready · 1 done · 1 unsized" {
		t.Fatalf("header = %q", h.header())
	}
	h.press("j", "x")
	if h.header() != "Today  · all 2 done" {
		t.Fatalf("header = %q", h.header())
	}
}

// A heading with every task under it done keeps its weight and gives up its
// colour, so the eye passes over what is finished.
func TestAFinishedHeadingGivesUpItsColour(t *testing.T) {
	h := project(t)
	h.press("o", `"Later:"`, "enter", "tab", `"Idea"`, "esc")
	c := h.m.colors()
	if raw := h.m.View().Content; !strings.Contains(raw, c.accent+sgrBold+"Later:") {
		t.Fatalf("a heading with work left is not in the accent colour:\n%q", raw)
	}
	h.press("x")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ▾ Later: ━━━━━ 1/1",
		"▌     ✓ Idea",
	)
	if raw := h.m.View().Content; strings.Contains(raw, c.accent+sgrBold+"Later:") || !strings.Contains(raw, c.dim+sgrBold+"Later:") {
		t.Fatalf("a finished heading keeps its colour:\n%q", raw)
	}
}

// t toggles a pick, so the row says which way the key will go: a mark
// wherever it is drawn but in Today, where an unpicked row recedes instead.
func TestAPickForTodayIsSeenOnItsRow(t *testing.T) {
	h := work(t)
	c := h.m.colors()
	h.press("t")
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache ★ #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	if got := h.m.View().Content; !strings.Contains(got, c.accent+"★") {
		t.Fatal("the mark is not in the accent colour")
	}
	h.press("f", `"today"`, "enter")
	h.want(h.edge("▌ ○ Fix cache", "#bug · Beta"))
	if strings.Contains(h.m.View().Content, c.dim+"Fix") {
		t.Fatal("a picked row is dim in Today")
	}
	h.press("t")
	h.want(h.edge("▌ ○ Fix cache", "#bug · Beta"))
	if got := h.m.View().Content; !strings.Contains(got, c.dim+"Fix") {
		t.Fatalf("an unpicked row did not recede: %q", got)
	}
	h.press("f", `"beta"`, "enter")
	h.want("▌ ○ Fix cache #bug")
}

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

// A title's words up to and including the first that ends in :: are its
// trigger: drawn in italic, the :: as one colon, on a task and a note alike.
func TestATriggerIsDrawnInItalicWithOneColon(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"after lunch:: call Ana"`, "enter", `"a note:: of it $note"`, "enter", `"Bug: crash on save"`, "enter", `"no words after::"`, "esc")
	if got := h.rowLine("call Ana"); !strings.HasSuffix(got, "○ after lunch: call Ana") {
		t.Fatalf("trigger row = %q", got)
	}
	raw := h.m.View().Content
	for _, w := range []string{"after", "lunch:", "note:"} {
		if !strings.Contains(raw, sgrItalic+w+sgrReset) {
			t.Fatalf("%q is not in italic:\n%q", w, raw)
		}
	}
	// One colon is a title's own, and a :: with nothing after it is text.
	if strings.Count(raw, sgrItalic) != 4 {
		t.Fatalf("italic words = %d, want 4:\n%q", strings.Count(raw, sgrItalic), raw)
	}
	if got := h.rowLine("no words"); !strings.HasSuffix(got, "no words after::") {
		t.Fatalf("a row ending in :: = %q", got)
	}
	// The text keeps what was typed, and a cue names it as its row reads.
	h.press("k", "k", "k")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "after lunch:: call Ana" {
		t.Fatalf("text = %q", got)
	}
	if got := h.m.named(h.m.current()); got != "after lunch: call Ana" {
		t.Fatalf("named = %q", got)
	}
}

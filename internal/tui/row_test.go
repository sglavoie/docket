package tui

import (
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestHeadingProgress(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tStorage:\n\t\tBuild $open\n\t\tNested:\n\t\t\tDone $done\n\t\t\tWait $waiting\n\t\t\tCanceled $canceled\n\t\t\tParked $parked\n\tEmpty:\n\t\tNote $note")
	h.press("g", "g", "enter")
	wantProgress := func(storage, nested string) {
		t.Helper()
		rows := h.rows()
		withBar := func(count string) string {
			var d, t int
			fmt.Sscanf(count, "%d/%d", &d, &t)
			return ansi.Strip(h.m.progressBar("", d, t)) + " " + count
		}
		for _, want := range []string{"Storage: " + withBar(storage), "Nested: " + withBar(nested), "Empty:"} {
			if !strings.Contains(rows, want) {
				t.Fatalf("missing %q in\n%s", want, rows)
			}
		}
		if strings.Contains(rows, "Empty: 0/") {
			t.Fatalf("empty heading has progress:\n%s", rows)
		}
	}
	wantProgress("1/3", "1/2")
	if !strings.Contains(h.m.View().Content, darkPalette.dim+"1/3"+sgrReset) {
		t.Fatal("heading progress must be dimmed")
	}
	h.press("j", "x")
	wantProgress("2/3", "1/2")
	h.press("j", "j", "x")
	wantProgress("1/3", "0/2")
	h.press("u")
	wantProgress("2/3", "1/2")
	h.press("g", "g", "h")
	if rows := h.rows(); !strings.Contains(rows, "▸ Storage: ━━━── 2/3") || strings.Contains(rows, "Nested:") {
		t.Fatalf("folded progress:\n%s", rows)
	}
	h.press("l")
	wantProgress("2/3", "1/2")
}

func TestCursorRowTint(t *testing.T) {
	for _, light := range []bool{false, true} {
		t.Run(strconv.FormatBool(light), func(t *testing.T) {
			h := start(t).wide()
			if light {
				h.m.Update(tea.BackgroundColorMsg{Color: color.White})
			}
			h.pasteText("Project\n\tA long task with styled fields and enough words to wrap across several drawn lines ! #work @today $doing\n\tOther $open")
			h.press("g", "g", "enter")
			h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
			width := 80 - sidebarCols - 3
			check := func(want string) int {
				t.Helper()
				lines, _, _ := h.m.paneLines(width, 15)
				var background color.Color
				if want != "" {
					background = uv.NewStyledString(want + " ").Lines(ansi.WcWidth)[0][0].Style.Bg
				}
				count := 0
				for _, line := range lines[1:] { // the header is TestFocusedPaneShadesItsHeader's
					if !strings.Contains(line, "▌") {
						if strings.Contains(line, h.m.colors().cursor) || strings.Contains(line, h.m.colors().selection) {
							t.Fatal("background leaked to another row")
						}
						continue
					}
					count++
					cells := uv.NewStyledString(line).Lines(ansi.WcWidth)[0]
					if want != "" && len(cells) != width {
						t.Fatalf("tinted line width = %d, want %d", len(cells), width)
					}
					for x, cell := range cells {
						if !reflect.DeepEqual(cell.Style.Bg, background) {
							t.Fatalf("line %d column %d background = %v, want %v", count, x, cell.Style.Bg, background)
						}
					}
				}
				return count
			}
			if n := check(h.m.colors().cursor); n < 2 {
				t.Fatalf("expected wrapped cursor row, got %d lines", n)
			}
			h.press("v", "k")
			check(h.m.colors().selection)
			if !strings.Contains(h.rows(), "┃") {
				t.Fatal("selection lost its mark")
			}
			h.press("esc", "tab")
			check("")
			lines, _ := h.m.sideView(sidebarCols, 15)
			for _, line := range lines {
				if strings.Contains(line, "▌") {
					cells := uv.NewStyledString(line).Lines(ansi.WcWidth)[0]
					for _, cell := range cells {
						if cell.Style.Bg == nil {
							t.Fatal("focused sidebar background has a gap")
						}
					}
				}
			}
			h.press("tab", "A")
			check(h.m.colors().cursor) // Canonical fields and text selection reset styles too.
		})
	}
}

func TestHeadingsAndProjectsCarryWeight(t *testing.T) {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"Storage:"`, "enter", "tab", `"Task"`, "esc")
	view := h.m.View().Content
	for _, want := range []string{
		darkPalette.accent + sgrBold + "Storage:",
		sgrBold + "Project",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("no %q in %q", want, view)
		}
	}
	// Closed, a heading is dimmed like any closed row.
	h.press("k", "$", `"done"`, "enter")
	if strings.Contains(h.m.View().Content, darkPalette.accent+sgrBold+"Storage:") {
		t.Fatal("a closed heading keeps its weight")
	}
}

func TestTheTypedRowWraps(t *testing.T) {
	const prose = "alpha beta gamma delta epsilon"
	caret := func(t *testing.T, h *harness, x, y int) {
		t.Helper()
		v := h.m.View()
		if v.Cursor == nil || v.Cursor.X != x || v.Cursor.Y != y {
			t.Fatalf("caret = %+v, want (%d,%d) in\n%s", v.Cursor, x, y, ansi.Strip(v.Content))
		}
	}
	t.Run("prose and up across rows", func(t *testing.T) {
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 8})
		h.press("o", `"above row with room"`, "enter", `"`+prose+`"`)
		id := h.m.edit.row
		h.want("  · above row with room", "▌ · alpha beta gamma", "▌   delta epsilon")
		caret(t, h, 17, 3)
		before := h.rows()
		h.press("esc")
		if h.rows() != before {
			t.Fatalf("kept prose wraps differently: %q / %q", before, h.rows())
		}
		h.press("A", "up")
		caret(t, h, 17, 2)
		h.press("X")
		if h.m.edit.row != id || string(h.m.edit.buf) != "alpha beta gaXmma delta epsilon" {
			t.Fatalf("Up inserted in wrong position: %+v", h.m.edit)
		}
		h.press("up", "Y")
		if h.m.edit.row == id || string(h.m.edit.buf) != "above row withY room" {
			t.Fatalf("Up did not continue in previous row: %+v", h.m.edit)
		}
	})
	t.Run("down within and across rows", func(t *testing.T) {
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 8})
		h.press("o", `"`+prose+`"`, "enter", `"below row with room"`, "esc")
		next := h.m.current()
		h.press("k", "I")
		id := h.m.edit.row
		for range 8 {
			h.press("right")
		}
		h.press("down")
		caret(t, h, 12, 2)
		h.press("Z")
		if h.m.edit.row != id || string(h.m.edit.buf) != "alpha beta gamma delta epZsilon" {
			t.Fatalf("Down inserted in wrong position: %+v", h.m.edit)
		}
		h.press("down", "Q")
		if h.m.edit.row != next || string(h.m.edit.buf) != "below rowQ with room" {
			t.Fatalf("Down did not continue in next row: %+v", h.m.edit)
		}
		if h.m.tree.Row(id).Fields[sigil.FieldText] != "alpha beta gamma delta epZsilon" {
			t.Fatal("leaving the row did not keep the edit")
		}
	})
	t.Run("child indentation and row marks", func(t *testing.T) {
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 8})
		h.press("o", `"Parent"`, "enter", `"`+prose+`"`, "tab", "esc", "A")
		h.m.picked[h.m.edit.row] = true
		h.want("  ▾ Parent", "▌┃  ○ alpha beta gamma", "▌┃    delta epsilon")
		caret(t, h, 19, 3)
		before := h.rows()
		h.press("esc")
		if h.rows() != before {
			t.Fatalf("child changed its wrapping after Esc: %q / %q", before, h.rows())
		}
	})
	t.Run("scroll inside tall row and keep fitting row whole", func(t *testing.T) {
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: 16, Height: 5})
		text := "FIRST " + strings.Repeat("middle ", 12) + "LAST tail"
		h.press("o", `"before"`, "enter", `"`+text+`"`)
		check := func(want string, offset int) {
			t.Helper()
			v := h.m.View()
			if v.Cursor == nil || v.Cursor.X < 4 || v.Cursor.X >= 16 || v.Cursor.Y < 1 || v.Cursor.Y >= 4 {
				t.Fatalf("caret outside content: %+v", v.Cursor)
			}
			line := []rune(strings.Split(ansi.Strip(v.Content), "\n")[v.Cursor.Y])
			x := v.Cursor.X + offset
			if x < 4 || x+len([]rune(want)) > len(line) || string(line[x:x+len([]rune(want))]) != want {
				t.Fatalf("caret is not at %q (offset %d): %+v, %q", want, offset, v.Cursor, string(line))
			}
		}
		h.press("ctrl+a")
		check("FIRST", 0)
		if h.m.edit.caret != 0 || h.m.edit.top != 0 {
			t.Fatal("Ctrl+A did not return to the whole buffer start")
		}
		h.press("ctrl+e")
		check("tail", -4)
		if h.m.edit.caret != len([]rune(text)) || h.m.edit.top == 0 || strings.Contains(h.rows(), "FIRST") {
			t.Fatal("Ctrl+E did not scroll to the whole buffer end")
		}
		for range 4 {
			h.press("left")
		}
		check("tail", 0)
		h.press("ctrl+a")
		check("FIRST", 0)
		// Home and End have the same whole-buffer meaning as readline keys.
		h.m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
		check("tail", -4)
		h.m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
		check("FIRST", 0)

		// Once the row fits, every one of its drawn lines stays visible.
		h.press("ctrl+k", `"alpha beta gamma"`)
		h.want("  · before", "▌ · alpha beta", "▌   gamma")
		caret(t, h, 9, 3)
		h.press("ctrl+a")
		h.want("  · before", "▌ · alpha beta", "▌   gamma")
		caret(t, h, 4, 2)
	})
	t.Run("every space is a cell", func(t *testing.T) {
		for _, tc := range []struct {
			text  string
			lines []string
			x, y  int
		}{
			{"ab  cd   ef  ", []string{"▌ · ab  cd  ", "▌    ef  "}, 9, 2},
			{"ab      ", []string{"▌ · ab      ", "▌   "}, 4, 2},
			{"ab       ", []string{"▌ · ab      ", "▌    "}, 5, 2},
		} {
			t.Run(fmt.Sprintf("%q", tc.text), func(t *testing.T) {
				h := start(t)
				h.m.Update(tea.WindowSizeMsg{Width: 12, Height: 8})
				h.press("o", `"`+tc.text+`"`)
				assertLines := func(want []string) {
					t.Helper()
					lines, _, _ := h.m.paneLines(12, 7)
					for i, expected := range want {
						expected += strings.Repeat(" ", max(12-ansi.StringWidth(expected), 0))
						if got := ansi.Strip(lines[i+1]); got != expected {
							t.Fatalf("line %d = %q, want %q", i, got, expected)
						}
					}
				}
				if string(h.m.edit.buf) != tc.text {
					t.Fatalf("buffer = %q, want %q", string(h.m.edit.buf), tc.text)
				}
				assertLines(tc.lines)
				caret(t, h, tc.x, tc.y)
				h.press("Z")
				if string(h.m.edit.buf) != tc.text+"Z" {
					t.Fatal("trailing spaces lost before marker")
				}
				want := slices.Clone(tc.lines)
				want[len(want)-1] += "Z"
				assertLines(want)
				caret(t, h, tc.x+1, tc.y)
			})
		}
	})
	t.Run("wide word sigil colours and completion", func(t *testing.T) {
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 8})
		h.press("o", `"abcdefghijklmnopqrstuvwxyz #tag @to"`)
		h.want("▌ · abcdefghijklmnopqrst", "▌   uvwxyz #tag @to", "               today", "               tomorrow")
		v := h.m.View()
		if !strings.Contains(v.Content, darkPalette.accent+"#tag"+sgrReset) || !strings.Contains(v.Content, darkPalette.warn+"@to"+sgrReset) {
			t.Fatalf("missing sigil or completion styles: %q", v.Content)
		}
		h.press("right")
		if string(h.m.edit.buf) != "abcdefghijklmnopqrstuvwxyz #tag @today" {
			t.Fatal("right arrow did not accept completion")
		}
		h.press("left")
		h.want("▌ · abcdefghijklmnopqrst", "▌   uvwxyz #tag @today")
	})
}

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
		"▌   ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ✓ Fix login ! #bug",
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
	h.want("▌ ○ Fix cache · Beta #bug")
	if strings.Contains(h.m.View().Content, c.dim+"Fix") {
		t.Fatal("a picked row is dim in Today")
	}
	h.press("t")
	h.want("▌ ○ Fix cache · Beta #bug")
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

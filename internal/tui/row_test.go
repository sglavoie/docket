package tui

import (
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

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

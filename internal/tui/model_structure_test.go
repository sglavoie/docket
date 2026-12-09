package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestStructureKeysMoveASelectedBlock(t *testing.T) {
	block := func(t *testing.T) *harness {
		h := start(t)
		h.press("o", `"Before"`, "enter", "tab", `"Existing"`, "enter", "shift+tab",
			`"One"`, "enter", `"Two"`, "enter", `"Three"`, "enter", `"After"`, "enter", `"Tail"`, "esc",
			"g", "g", "h", "j", "v", "v", "v", "k", "k")
		h.want("  ▸ Before +1", " ┃· One", "▌┃· Two", " ┃· Three", "  · After", "  · Tail")
		return h
	}
	for _, tc := range []struct {
		key  string
		want []string
	}{
		{">", []string{"  ▾ Before", "    ○ Existing", " ┃  · One", "▌┃  · Two", " ┃  · Three", "  · After", "  · Tail"}},
		{"<", []string{"  ▾ Before", "    ○ Existing", " ┃· One", "▌┃· Two", " ┃· Three", "  · After", "  · Tail"}},
		{"J", []string{"  ▸ Before +1", "  · After", " ┃· One", "▌┃· Two", " ┃· Three", "  · Tail"}},
		{"K", []string{" ┃· One", "▌┃· Two", " ┃· Three", "  ▸ Before +1", "  · After", "  · Tail"}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			h := block(t)
			if tc.key == "<" {
				h.press(">")
			}
			before, cur, steps := h.rows(), h.m.current(), len(h.m.undo)
			ids := h.m.acting()
			h.press(tc.key) // On a selection one key shifts.
			h.want(tc.want...)
			if h.m.current() != cur || len(h.m.picked) != 3 || len(h.m.undo) != steps+1 {
				t.Fatal("move lost the cursor or selection, or was not one undo step")
			}
			for _, id := range ids {
				if !h.m.picked[id] {
					t.Fatal("move changed selected rows")
				}
			}
			h.press("u", "j") // Undo seeks the first moved row; return to Two.
			if tc.key == ">" {
				// Folds are view state and are not undone.
				h.press("g", "g", "h", "j", "j")
			}
			if got := h.rows(); got != before || len(h.m.undo) != steps {
				t.Fatalf("one undo did not restore the block:\n%s\nwant:\n%s", got, before)
			}
		})
	}

	t.Run("repeat and edges", func(t *testing.T) {
		h := block(t)
		h.press("J", "J")
		h.want("  ▸ Before +1", "  · After", "  · Tail", " ┃· One", "▌┃· Two", " ┃· Three")
		before, steps := h.rows(), len(h.m.undo)
		h.press("J")
		if h.rows() != before || len(h.m.undo) != steps {
			t.Fatal("moved beyond the last sibling")
		}
		h.press("K", "K", "K")
		h.want(" ┃· One", "▌┃· Two", " ┃· Three", "  ▸ Before +1", "  · After", "  · Tail")
		before, steps = h.rows(), len(h.m.undo)
		for _, key := range []string{"K", ">", "<"} {
			h.act(key)
			if h.rows() != before || len(h.m.undo) != steps {
				t.Fatalf("%s moved beyond the first sibling or top level", key)
			}
		}
	})

	for _, shape := range []string{"gap", "different parents"} {
		t.Run(shape, func(t *testing.T) {
			h := block(t)
			h.press("esc", "g", "g", "j", "v", "j", "v") // One and Three.
			if shape == "different parents" {
				h.press("esc", "g", "g", "l", "j", "v", "v") // Existing and One.
			}
			before, steps := h.rows(), len(h.m.undo)
			for _, key := range []string{">", "<", "J", "K"} {
				h.act(key)
				if h.msg() != "select rows that sit together to move them" || h.rows() != before || len(h.m.undo) != steps {
					t.Fatalf("%s did not refuse the selection unchanged: %q\n%s", key, h.msg(), h.rows())
				}
			}
		})
	}

	t.Run("selected parent and child", func(t *testing.T) {
		h := start(t)
		h.press("o", `"Above"`, "enter", `"Parent"`, "enter", "tab", `"Child"`, "enter", "shift+tab", `"Below"`, "esc",
			"g", "g", "j", "v", "v", "k")
		for _, key := range []string{">", "<", "J", "K"} {
			if key == "<" {
				h.press(">", ">")
			}
			before, cur, steps := h.rows(), h.m.current(), len(h.m.undo)
			h.act(key)
			if len(h.m.undo) != steps+1 || len(h.m.undo[steps]) != 1 || len(h.m.picked) != 2 || h.m.current() != cur {
				t.Fatalf("%s did not move the parent exactly once with the cursor on its child", key)
			}
			h.press("u", "j")
			if h.rows() != before {
				t.Fatalf("%s did not restore parent and child:\n%s\nwant:\n%s", key, h.rows(), before)
			}
			if key == "<" {
				h.press("u", "j")
			}
		}
	})

	t.Run("hidden selection follows sibling order", func(t *testing.T) {
		h := block(t)
		h.press("esc", "g", "g", "l", "j", "o", `"Later"`, "esc", "K")
		// Later was created last, but now sits before Existing.
		h.press("v", "v", "g", "g", "h")
		cur := h.m.current() // The unselected folded parent stays under the cursor.
		h.press("<", "<")
		h.want("▌ · Before", " ┃○ Later", " ┃○ Existing", "  · One", "  · Two", "  · Three", "  · After", "  · Tail")
		if h.m.current() != cur {
			t.Fatal("moving hidden rows changed the cursor's row")
		}
	})

	for _, place := range []string{"filter", "list"} {
		t.Run(place, func(t *testing.T) {
			h := block(t)
			h.press("esc")
			if place == "filter" {
				h.press("/", `"o"`, "enter", "v")
			} else {
				h.press("t", "f", `"today"`, "enter", "v")
			}
			before, steps := h.rows(), len(h.m.undo)
			for _, key := range []string{">", "<", "J", "K"} {
				h.act(key)
				if h.msg() == "" || h.rows() != before || len(h.m.undo) != steps {
					t.Fatalf("%s was not refused in a %s", key, place)
				}
			}
		})
	}

	t.Run("failed save", func(t *testing.T) {
		h := block(t)
		h.m.backend = &flaky{Backend: h.m.backend, fail: true}
		before, steps := h.rows(), len(h.m.undo)
		for _, key := range []string{">", "J", "K"} {
			h.act(key)
			if !strings.Contains(h.msg(), "disk full") || h.rows() != before || len(h.m.undo) != steps {
				t.Fatalf("%s left a failed block move behind: %q", key, h.msg())
			}
		}
	})
}

func TestNewRowUnderAnOpenParentIsItsFirstChild(t *testing.T) {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"Child"`, "esc", "k", "o", `"Top"`, "esc")
	h.want(
		"  ▾ Project",
		"▌   ○ Top",
		"    ○ Child",
	)
	h.press("k", "h", "o", `"Sibling"`, "esc")
	h.want(
		"  ▸ Project +2",
		"▌ · Sibling",
	)
}

func TestFoldZoomAndBackOut(t *testing.T) {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"Child"`, "esc")
	h.press("h")
	h.want(
		"▌ ▾ Project",
		"    ○ Child",
	)
	h.press("h")
	h.want("▌ ▸ Project +1")
	h.press("l", "l")
	h.want(
		"  ▾ Project",
		"▌   ○ Child",
	)
	h.press("k", "enter")
	h.want("▌ ○ Child")
	if got := strings.TrimRight(ansi.Strip(strings.SplitN(h.m.View().Content, "\n", 2)[0]), " "); got != "Project  · 1 to do" {
		t.Fatalf("breadcrumb = %q", got)
	}
	h.press("esc")
	h.want(
		"▌ ▾ Project",
		"    ○ Child",
	)
}

func TestDeleteUndoRedo(t *testing.T) {
	h := outlineOfThree(t)
	h.press("k", "d", "d")
	h.want(
		"  · Alpha",
		"▌ · Gamma",
	)
	h.press("u")
	h.want(
		"  · Alpha",
		"▌ · Beta",
		"  · Gamma",
	)
	h.press("ctrl+r")
	h.want(
		"  · Alpha",
		"▌ · Gamma",
	)
	// An edit is one undo step, text and indent together, and indenting a
	// note while typing leaves it a note.
	h.press("u", "A", `" two"`, "tab", "esc")
	h.want(
		"  ▾ Alpha",
		"▌   · Beta two",
		"  · Gamma",
	)
	h.press("u")
	h.want(
		"  · Alpha",
		"▌ · Beta",
		"  · Gamma",
	)
}

func TestEverythingSurvivesARestart(t *testing.T) {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"Child ! @fri #api $doing"`, "enter", `"Gone"`, "esc", "d", "d")
	h.press("g", "g", "o", "esc", "O", `"Above"`, "esc", "j", "h")
	want := []string{
		"  · Above",
		"▌ ▸ Project +1",
	}
	h.want(want...)
	h.st.Close()

	again := open(t, h.path)
	again.press("j")
	again.want(want...)
	again.press("l")
	again.want(
		"  · Above",
		"▌ ▾ Project",
		"    ● Child ! @fri #api",
	)
}

func TestLongRowWrapsWhileTypingAndWhenRead(t *testing.T) {
	h := start(t)
	long := strings.Repeat("word ", 12) + "end"
	h.press("o", `"`+long+`"`)
	v := h.m.View()
	if v.Cursor == nil || v.Cursor.X != 32 || v.Cursor.Y != 2 {
		t.Fatalf("caret = %+v, want column 32 on line 2", v.Cursor)
	}
	if !strings.HasSuffix(h.rows(), "end") {
		t.Fatalf("typed row does not follow the caret:\n%s", h.rows())
	}
	// Read back, nothing is cut: the row wraps under its own text, and the
	// cursor mark runs its height.
	h.press("enter", `"next"`, "esc")
	h.want(
		"  · word word word word word word word",
		"    word word word word word end",
		"▌ · next",
	)
	h.press("k")
	h.want(
		"▌ · word word word word word word word",
		"▌   word word word word word end",
		"  · next",
	)
	for _, line := range h.lines() {
		if ansi.StringWidth(line) > 40 {
			t.Fatalf("line wider than the terminal: %q", line)
		}
	}
}

func TestAWordWiderThanThePaneIsCutAcrossLines(t *testing.T) {
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 12})
	h.press("o", `"see https://example.com/a/very/long/path/indeed ok #x"`, "esc")
	h.want(
		"▌ · see https://example.",
		"▌   com/a/very/long/path",
		"▌   /indeed ok #x",
	)
}

func TestScrollingKeepsTheCursorRowWhole(t *testing.T) {
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 6}) // four list lines
	long := "alpha beta gamma delta epsilon zeta"
	h.press("o", `"one"`, "enter", `"two"`, "enter", `"`+long+`"`, "enter", `"four"`, "esc", "k")
	h.want(
		"  · two",
		"▌ · alpha beta gamma",
		"▌   delta epsilon zeta",
		"  · four",
	)
	h.press("g", "g")
	h.want(
		"▌ · one",
		"  · two",
		"  · alpha beta gamma",
		"    delta epsilon zeta",
	)
	h.press("G")
	h.want(
		"  · two",
		"  · alpha beta gamma",
		"    delta epsilon zeta",
		"▌ · four",
	)
}

func TestAWrappedRowKeepsItsStyleOnEveryLine(t *testing.T) {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 12})
	h.press("o", `"alpha beta gamma delta epsilon zeta"`, "esc", "x", "k")
	lines := strings.Split(h.m.View().Content, "\n")
	for _, n := range []int{4, 5} {
		if !strings.Contains(lines[n], darkPalette.dim+"alpha") && !strings.Contains(lines[n], darkPalette.dim+"delta") {
			t.Fatalf("line %d of a done row is not dimmed: %q", n, lines[n])
		}
	}
}

func TestSigilsBecomeFieldsAndTheLineRoundTrips(t *testing.T) {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 70, Height: 12})
	h.press("o", `"Ship it ! @fri #Release $wait"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ◔ Ship it ! @fri #release",
	)
	// Editing shows the canonical line: a fixed date, since a weekday would
	// drift, and the state because it is not the default.
	h.press("A")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ◔ Ship it ! @2026-11-20 #release $waiting",
	)
	// Deleting a sigil from the line clears its field.
	h.press("ctrl+u", `"Ship it #release"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ○ Ship it #release",
	)
	h.press("u")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ◔ Ship it ! @fri #release",
	)
}

func TestProseThatLooksLikeSigilsStaysProse(t *testing.T) {
	h := project(t)
	h.m.Update(tea.WindowSizeMsg{Width: 70, Height: 12})
	h.press("o", `"Fix #123 for @alice in R&D \#api"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ○ Fix #123 for @alice in R&D #api",
	)
	h.press("A")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ○ Fix #123 for @alice in R&D \\#api",
	)
}

func TestDoneAndFlagKeys(t *testing.T) {
	h := project(t)
	h.press("x", "k", "!")
	h.want(
		"  ▾ Project",
		"▌   ○ First !",
		"    ✓ Second",
	)
	changed := h.m.tree.Row(h.m.vis[2].id).Fields["changed"]
	if changed != "1794744000000" {
		t.Fatalf("state clock = %q", changed)
	}
	// Done rows stay where they are, and x takes them back.
	h.press("!", "j", "x")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"▌   ○ Second",
	)
	h.press("u")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"▌   ✓ Second",
	)
	h.press("g", "g", "x")
	if !strings.Contains(h.msg(), "a note has no state") {
		t.Fatalf("msg = %q", h.msg())
	}
}

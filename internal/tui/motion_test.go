package tui

import (
	"fmt"
	"strings"
	"testing"
)

// branches is a project of headings and tasks, the cursor on its first row:
//
//	Alpha:
//	  a1
//	  a2
//	    deep
//	  a3
//	Beta:
//	  b1 milk
//	Gamma
//	Delta milk:
func branches(t *testing.T) *harness {
	t.Helper()
	h := start(t)
	h.press("o", `"Project"`, "esc", "enter")
	h.pasteText("Alpha:\n\ta1\n\ta2\n\t\t// deep\n\ta3\nBeta:\n\tb1 milk\nGamma\nDelta milk:\n")
	h.press("g", "g")
	if len(h.m.vis) != 9 {
		t.Fatalf("fixture has %d rows:\n%s", len(h.m.vis), h.rows())
	}
	return h
}

func (h *harness) on() string { return h.m.tree.Row(h.m.current()).Text() }

func TestStructuralMotions(t *testing.T) {
	h := branches(t)
	for _, step := range []struct {
		keys string
		row  string
	}{
		{"}", "Beta:"}, {"}", "Gamma"}, {"9}", "Delta milk:"}, {"}", "Delta milk:"},
		{"{", "Gamma"}, {"2{", "Alpha:"}, {"{", "Alpha:"},
		{")", "Delta milk:"}, {"(", "Alpha:"},
		{"j}", "a2"}, {"}", "a3"}, {"}", "a3"}, {"(", "a1"}, {")", "a3"},
		{"{j", "deep"}, {"}", "deep"}, {"{", "deep"}, {")", "deep"},
		{"H", "a2"}, {"H", "Alpha:"}, {"H", "Alpha:"},
		{"3j", "deep"}, {"2H", "Alpha:"}, {"3j9H", "Alpha:"},
		{"]", "Beta:"}, {"]", "Delta milk:"}, {"]", "Delta milk:"}, {"[", "Beta:"},
		{"j[", "Beta:"}, {"gg2]", "Delta milk:"}, {"9[", "Alpha:"},
	} {
		for _, r := range step.keys {
			h.press(string(r))
		}
		if got := h.on(); got != step.row || h.m.count != 0 {
			t.Fatalf("%s landed on %q (count %d), want %q", step.keys, got, h.m.count, step.row)
		}
	}
	if len(h.m.folded) != 0 {
		t.Fatal("a motion changed a fold")
	}
}

func TestStructuralMotionsComposeWithOperatorsAndSweeps(t *testing.T) {
	t.Run("d with a sibling motion takes both branches", func(t *testing.T) {
		h := branches(t)
		h.press("d", "}")
		h.want("▌ ○ Gamma", "  · Delta milk:")
		if h.m.register != "Alpha:\n\ta1\n\ta2\n\t\t// deep\n\ta3\nBeta:\n\tb1 milk\n" {
			t.Fatalf("register = %q", h.m.register)
		}
		h.press("u")
		if len(h.m.vis) != 9 {
			t.Fatal("one undo did not restore both branches")
		}
	})
	t.Run("y to the last sibling and d to the parent", func(t *testing.T) {
		h := branches(t)
		h.press("j", "y", ")")
		if h.m.register != "a1\na2\n\t// deep\na3\n" || h.status() != "copied 4 rows" {
			t.Fatalf("register = %q, status = %q", h.m.register, h.status())
		}
		h.press("d", "H")
		h.want("  ▾ Beta: ───── 0/1", "▌   ○ b1 milk", "  ○ Gamma", "  · Delta milk:")
	})
	t.Run("a sweep follows the motions", func(t *testing.T) {
		h := branches(t)
		h.press("j", "V", "}")
		if len(h.m.picked) != 2 {
			t.Fatalf("V} picked %d rows", len(h.m.picked))
		}
		h.press(")")
		if len(h.m.picked) != 4 || h.m.sweep == "" {
			t.Fatalf("V}) picked %d rows", len(h.m.picked))
		}
		h.press("(")
		if len(h.m.picked) != 1 {
			t.Fatalf("sweeping back kept %d rows", len(h.m.picked))
		}
		h.press("]", "x", "esc")
		h.want(
			"  ▾ Alpha: ━━━━━ 3/3", "    ✓ a1", "    ✓ a2", "      · deep", "    ✓ a3",
			"▌ ▾ Beta: ───── 0/1", "    ○ b1 milk", "  ○ Gamma", "  · Delta milk:",
		)
	})
	t.Run("lists step row by row and an empty place does nothing", func(t *testing.T) {
		h := branches(t)
		h.press("j", "t", "j", "t", "f", `"today"`, "enter")
		h.press("}")
		if h.m.cursor != 1 {
			t.Fatal("} did not step in a list")
		}
		h.press("H", "(")
		if h.m.cursor != 0 {
			t.Fatal("( did not reach the first row of a list")
		}
		e := start(t)
		for _, k := range []string{"}", "{", ")", "(", "H", "]", "[", "n", "N", "d", "}"} {
			e.press(k)
		}
		if e.m.cursor != 0 {
			t.Fatal("a motion moved in an empty place")
		}
	})
}

func TestFindMotions(t *testing.T) {
	t.Run("nothing remembered", func(t *testing.T) {
		h := branches(t)
		h.press("n")
		if h.on() != "Alpha:" || !strings.Contains(h.status(), "nothing to find") {
			t.Fatalf("n without a filter: %q, %q", h.on(), h.status())
		}
	})
	t.Run("a kept filter is found again in the whole outline", func(t *testing.T) {
		h := branches(t)
		h.press("/", `"milk"`, "enter")
		h.want("  ▾ Beta: ───── 0/1", "▌   ○ b1 milk", "  · Delta milk:")
		// Under the filter n passes over the dimmed ancestor.
		h.press("k", "n")
		if h.on() != "b1 milk" {
			t.Fatalf("n under a filter landed on %q", h.on())
		}
		h.press("n", "n")
		if h.on() != "Delta milk:" || !strings.Contains(h.status(), "no match further on") {
			t.Fatalf("n at the last match: %q, %q", h.on(), h.status())
		}
		h.press("N", "esc")
		if len(h.m.vis) != 9 || h.on() != "b1 milk" {
			t.Fatalf("Esc left %d rows on %q", len(h.m.vis), h.on())
		}
		h.press("n")
		if h.on() != "Delta milk:" {
			t.Fatalf("n landed on %q", h.on())
		}
		h.press("g", "g", "2", "n")
		if h.on() != "Delta milk:" {
			t.Fatalf("2n landed on %q", h.on())
		}
		h.press("2", "N")
		if h.on() != "b1 milk" {
			t.Fatalf("2N stopped on %q", h.on())
		}
		h.press("N")
		if h.on() != "b1 milk" || !strings.Contains(h.status(), "no match further on") {
			t.Fatal("N passed the first match")
		}
	})
	t.Run("a filter dropped while typing is not remembered", func(t *testing.T) {
		h := branches(t)
		h.press("/", `"milk"`, "esc", "n")
		if !strings.Contains(h.status(), "nothing to find") {
			t.Fatalf("status = %q", h.status())
		}
	})
	t.Run("sigils, ancestors and operators", func(t *testing.T) {
		h := branches(t)
		h.press("/", `"^alpha $open"`, "enter", "esc", "g", "g")
		h.press("n")
		if h.on() != "a1" {
			t.Fatalf("n landed on %q", h.on())
		}
		h.press("9", "n")
		if h.on() != "a3" {
			t.Fatalf("9n landed on %q", h.on())
		}
		h.press("g", "g", "j", "V", "n", "n", "!")
		h.press("esc", "g", "g", "j", "d", "n")
		h.want("  ▾ Alpha: ───── 0/1", "▌   ○ a3 !", "  ▾ Beta: ───── 0/1", "    ○ b1 milk", "  ○ Gamma", "  · Delta milk:")
	})
}

func TestPlacingTheRowInThePane(t *testing.T) {
	h := countOutline(t, 40) // the pane shows ten rows
	h.press("2", "0", "j")
	if h.m.top != 11 {
		t.Fatalf("top = %d", h.m.top)
	}
	for _, tc := range []struct {
		key string
		top int
	}{{"t", 20}, {"z", 16}, {"b", 11}, {"t", 20}} {
		h.press("z", tc.key)
		if h.m.top != tc.top || h.m.cursor != 20 {
			t.Fatalf("z%s: top %d cursor %d, want top %d", tc.key, h.m.top, h.m.cursor, tc.top)
		}
	}
	// The row stays where it was put while the cursor moves inside the pane.
	h.press("j")
	if h.m.top != 20 {
		t.Fatalf("top after j = %d", h.m.top)
	}
	// At either end there is only so far to go, and a sweep is not ended.
	h.press("G", "z", "t")
	if h.m.top != 30 {
		t.Fatalf("top at the end = %d", h.m.top)
	}
	h.press("g", "g", "V", "j", "z", "z", "j")
	if h.m.top != 0 || len(h.m.picked) != 3 {
		t.Fatalf("top %d, picked %d", h.m.top, len(h.m.picked))
	}
}

func TestScrollThePaneUnderTheCursor(t *testing.T) {
	h := countOutline(t, 40)
	_, ph := h.m.paneSize()
	rows := ph - 1
	h.press("j")
	h.press("ctrl+e")
	if h.m.top != 1 || h.on() != "Task 01" {
		t.Fatalf("Ctrl+E: top %d on %q", h.m.top, h.on())
	}
	// The cursor stays on its row until the row leaves the pane.
	h.press("3", "ctrl+e")
	if h.m.top != 4 || h.on() != "Task 04" {
		t.Fatalf("3 Ctrl+E: top %d on %q", h.m.top, h.on())
	}
	h.press("2", "ctrl+y")
	if h.m.top != 2 || h.on() != "Task 04" {
		t.Fatalf("2 Ctrl+Y: top %d on %q", h.m.top, h.on())
	}
	h.press("G")
	h.press("ctrl+y")
	if last := h.m.top + rows - 1; h.m.cursor != last {
		t.Fatalf("Ctrl+Y at the end: cursor %d, want the last row drawn, %d", h.m.cursor, last)
	}
	// Past the ends nothing moves further.
	top := h.m.top
	h.press("9", "9", "ctrl+e")
	if h.m.top != top+1 || h.m.cursor != 38 {
		t.Fatalf("99 Ctrl+E: top %d cursor %d", h.m.top, h.m.cursor)
	}
	h.press("9", "9", "ctrl+y")
	if h.m.top != 0 || h.m.cursor != rows-1 {
		t.Fatalf("99 Ctrl+Y: top %d cursor %d", h.m.top, h.m.cursor)
	}
	// A sweep follows the cursor it moves, and changes no rows.
	steps := len(h.m.undo)
	h.press("V", "ctrl+e")
	if h.m.sweep == "" || len(h.m.picked) != 1 || len(h.m.undo) != steps {
		t.Fatalf("sweep %q picked %d", h.m.sweep, len(h.m.picked))
	}
	h.press("esc")
}

func TestACountBeforeGNamesTheRow(t *testing.T) {
	h := countOutline(t, 6)
	h.press("4", "G")
	if h.on() != "Task 03" {
		t.Fatalf("4G on %q", h.on())
	}
	h.press("9", "g", "g")
	if h.on() != "Task 05" {
		t.Fatalf("9gg on %q", h.on())
	}
	// As a motion it takes the rows between.
	h.press("d", "3", "G")
	h.want("  ○ Task 00", "▌ ○ Task 01")
}

// Inside a row the caret goes on into the row a paging key, gg or G lands
// on, as j and k carry it; Ctrl+E and Ctrl+Y take it along only when its row
// leaves the pane, and zt zz zb place its row.
func TestBlockMotionsCarryTheCaretIntoOtherRows(t *testing.T) {
	h := countOutline(t, 40)
	_, ph := h.m.paneSize()
	rows := ph - 1
	h.press("w")
	in := func(key, want string) {
		t.Helper()
		if h.m.edit == nil || !h.m.edit.normal || h.on() != want {
			t.Fatalf("after %s: editing %v on %q, want inside %q", key, h.m.edit != nil, h.on(), want)
		}
	}
	h.press("ctrl+d")
	in("Ctrl+D", fmt.Sprintf("Task %02d", max((ph-1)/2, 1)))
	h.press("ctrl+u")
	in("Ctrl+U", "Task 00")
	h.press("G")
	in("G", "Task 39")
	h.press("g", "g")
	in("gg", "Task 00")
	h.press("5", "g", "g")
	in("5gg", "Task 04")
	h.press("1", "2", "G")
	in("12G", "Task 11")
	h.press("z", "t")
	h.lines()
	if h.m.top != 11 {
		t.Fatalf("zt: top %d", h.m.top)
	}
	in("zt", "Task 11")
	h.press("ctrl+e")
	h.lines()
	in("Ctrl+E", "Task 12")
	h.press("ctrl+y")
	h.lines()
	in("Ctrl+Y", "Task 12")
	if h.m.top != 11 {
		t.Fatalf("Ctrl+Y: top %d", h.m.top)
	}
	h.press("pgdown")
	in("PgDn", fmt.Sprintf("Task %02d", 12+rows))
	// A selection keeps to its row.
	h.press("v", "ctrl+d", "esc")
	in("v Ctrl+D", fmt.Sprintf("Task %02d", 12+rows))
	h.press("esc")
	if h.m.edit != nil {
		t.Fatal("Esc should leave the row")
	}
}

package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestFoldingABranchAllTheWayDown(t *testing.T) {
	h := branches(t)
	h.press("z", "c")
	if got := h.shown(); got != "Alpha:, Beta:, b1 milk, Gamma, Delta milk:" {
		t.Fatalf("folded = %q", got)
	}
	// Every level under it was folded, not only the first.
	h.press("l")
	if got := h.shown(); got != "Alpha:, a1, a2, a3, Beta:, b1 milk, Gamma, Delta milk:" {
		t.Fatalf("one level = %q", got)
	}
	h.press("z", "o")
	if len(h.m.vis) != 9 {
		t.Fatalf("unfolded:\n%s", h.rows())
	}
	// A count and a selection take several branches; the cursor stays shown.
	h.press("}", "v", "g", "g", "v", "z", "c")
	if got := h.shown(); got != "Alpha:, Beta:, Gamma, Delta milk:" {
		t.Fatalf("selection = %q", got)
	}
	h.press("esc", "g", "g", "9", "z", "o")
	if len(h.m.vis) != 9 {
		t.Fatalf("counted:\n%s", h.rows())
	}
	h.press("G", "z", "c")
	if !strings.HasPrefix(h.status(), "no rows under this one") {
		t.Fatalf("status = %q", h.status())
	}
	// Folds survive a restart, as every fold does.
	h.press("g", "g", "z", "c")
	if folds, _ := h.st.Folds(); len(folds) != 2 {
		t.Fatalf("stored folds = %v", folds)
	}
	// A filter in context folds on its own, saving nothing; a flat one
	// has nothing to fold.
	h.press("/", `"a"`, "enter", "z", "o")
	if folds, _ := h.st.Folds(); len(folds) != 2 || len(h.m.at.folds) != 0 {
		t.Fatalf("stored folds = %v, filter folds = %v", folds, h.m.at.folds)
	}
	h.press("g", "g", "z", "c")
	if folds, _ := h.st.Folds(); len(folds) != 2 || len(h.m.at.folds) == 0 {
		t.Fatalf("stored folds = %v, filter folds = %v", folds, h.m.at.folds)
	}
	h.press("esc", "/", `"a"`, "ctrl+t", "enter", "z", "c")
	if !strings.HasPrefix(h.status(), "nothing to fold") {
		t.Fatalf("status = %q", h.status())
	}
}

func TestFoldCommandsAndHalfPages(t *testing.T) {
	command := func(h *harness, text string) { h.press(":", `"`+text+`"`, "enter") }
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Alpha:\n\tBranch:\n\t\tLeaf #match\n\tOther\nBeta:\n\tOutside\n")
		return h
	}
	t.Run("whole pane and restart", func(t *testing.T) {
		h := fixture(t)
		h.press("g", "g", "j", "j")
		steps, generation := len(h.m.undo), h.m.tree.Gen()
		h.press("z", "M")
		h.want("▌ ▸ Alpha: ───── 0/2", "  ▸ Beta: ───── 0/1")
		h.press("z", "R")
		h.want("▌ ▾ Alpha: ───── 0/2", "    ▾ Branch: ───── 0/1", "      ○ Leaf #match", "    ○ Other", "  ▾ Beta: ───── 0/1", "    ○ Outside")
		h.press("j", "j", "3", "z", "M")
		h.want("▌ ▸ Alpha: ───── 0/2", "  ▸ Beta: ───── 0/1")
		if len(h.m.folded) != 3 || len(h.m.undo) != steps || h.m.tree.Gen() != generation {
			t.Fatal("fold-all must cover hidden descendants without changing tree or undo")
		}
		again := reopen(t, h)
		again.want("▌ ▸ Alpha: ───── 0/2", "  ▸ Beta: ───── 0/1")
		again.press("z", "R")
		if len(again.m.folded) != 0 || len(again.m.vis) != 6 {
			t.Fatal("zR did not restore every level")
		}
		again = reopen(t, again)
		if len(again.m.folded) != 0 || len(again.m.vis) != 6 {
			t.Fatal("zR did not survive restart")
		}
	})
	t.Run("failed saves", func(t *testing.T) {
		h := fixture(t)
		before := h.rows()
		for _, stray := range []string{"fold", "unfold"} {
			command(h, stray)
			if !strings.Contains(h.bottom(), "zR opens every fold") || len(h.m.folded) != 0 {
				t.Fatalf("%s: %s", stray, h.bottom())
			}
		}
		h.m.backend = &flaky{Backend: h.m.backend, fail: true}
		h.press("z", "M")
		if h.rows() != before || len(h.m.folded) != 0 || !strings.Contains(h.bottom(), "disk full") {
			t.Fatal("failed batch changed view state")
		}
	})
	t.Run("pane root and context filter", func(t *testing.T) {
		h := fixture(t)
		h.press("g", "g", "enter", "j", "v", "k")
		if len(h.m.picked) == 0 {
			t.Fatal("fixture: no selection")
		}
		// zM takes the whole pane, whatever is selected.
		h.press("z", "M")
		h.want("▌ ▸ Branch: ───── 0/1", "  ○ Other")
		if len(h.m.folded) != 1 {
			t.Fatal("zM escaped the pane root")
		}
		h.press("esc", "z", "R")
		// A filter in context takes folds of its own and saves none; a flat
		// one has nothing to fold.
		h.press("/", `"#match"`, "enter")
		shown := len(h.m.vis)
		h.press("z", "M")
		if len(h.m.vis) >= shown || len(h.m.folded) != 0 || len(h.m.at.folds) == 0 {
			t.Fatalf("filter fold: %s", h.rows())
		}
		h.press("z", "R")
		if len(h.m.vis) != shown || len(h.m.folded) != 0 || len(h.m.at.folds) != 0 {
			t.Fatalf("filter unfold: %s", h.rows())
		}
		h.press("/", "ctrl+t", "enter")
		before := h.rows()
		for _, keys := range [][]string{{"z", "M"}, {"z", "R"}} {
			h.press(keys...)
			if !strings.Contains(h.bottom(), "nothing to fold") || h.rows() != before || len(h.m.folded) != 0 {
				t.Fatal("flat filter accepted folds")
			}
		}
	})
	for _, place := range []string{"outline", "list", "filter", "flat filter"} {
		t.Run("paging "+place, func(t *testing.T) {
			h := start(t)
			h.pasteText("Alpha:\n")
			h.press("g", "g", "enter")
			var lines strings.Builder
			for i := 0; i < 30; i++ {
				fmt.Fprintf(&lines, "Item %02d\n", i)
			}
			h.pasteText(lines.String())
			switch place {
			case "list":
				h.press("g", "g")
				for range 30 {
					h.press("v")
				}
				h.press("t", "esc", "f", `"Today"`, "enter")
			case "filter", "flat filter":
				h.press("/", `"Item"`)
				if place == "flat filter" {
					h.press("ctrl+t")
				}
				h.press("enter")
			}
			// Height 12 means ten usable row lines and exactly five rows per step.
			if h.m.height != 12 || len(h.m.vis) != 30 {
				t.Fatal("paging fixture size")
			}
			before := append([]visRow(nil), h.m.vis...)
			list := append([]string(nil), h.m.at.rows...)
			if place == "list" {
				for _, keys := range [][]string{{"z", "M"}, {"z", "R"}} {
					h.press(keys...)
					if !strings.Contains(h.bottom(), "nothing to fold") || len(h.m.folded) != 0 {
						t.Fatal("list accepted folds")
					}
				}
			}
			check := func(k string, want int) {
				t.Helper()
				h.press(k)
				if h.m.cursor != want {
					t.Fatalf("%s: cursor %d, want %d", k, h.m.cursor, want)
				}
				if !strings.Contains(h.rows(), "▌ ○ "+h.m.tree.Row(h.m.current()).Text()) {
					t.Fatalf("cursor hidden: %s", h.rows())
				}
				if !slices.Equal(h.m.vis, before) || !slices.Equal(h.m.at.rows, list) {
					t.Fatal("paging changed rows or order")
				}
			}
			h.press("g", "g")
			for range 10 {
				h.press("j")
			}
			check("ctrl+d", 15)
			check("ctrl+u", 10)
			h.press("G", "k")
			check("ctrl+d", 29)
			check("ctrl+d", 29)
			h.press("g", "g", "j")
			check("ctrl+u", 0)
			check("ctrl+u", 0)
			check("ctrl+f", 10)
			check("pgdown", 20)
			check("ctrl+f", 29)
			check("ctrl+b", 19)
			check("pgup", 9)
			check("ctrl+b", 0)
			check("end", 29)
			check("home", 0)
		})
	}
	t.Run("typing retains controls", func(t *testing.T) {
		h := fixture(t)
		h.press("g", "g", "A", "ctrl+a", "right", "ctrl+u")
		if string(h.m.edit.buf) != "lpha:" || h.m.edit.caret != 0 {
			t.Fatal("Ctrl+U stopped cutting the line")
		}
		cursor := h.m.cursor
		h.press("ctrl+d")
		if h.m.cursor != cursor || string(h.m.edit.buf) != "lpha:" {
			t.Fatal("Ctrl+D paged while typing")
		}
		h.press("esc", ":", `"export"`, "ctrl+u")
		if len(h.m.ask.ed.buf) != 0 {
			t.Fatal("Ctrl+U stopped cutting the prompt")
		}
	})
}

func TestFoldMotions(t *testing.T) {
	t.Run("zj and zk go to the next and previous row with rows under it", func(t *testing.T) {
		h := branches(t)
		for _, step := range []struct{ keys, row string }{
			{"zj", "a2"}, {"zj", "Beta:"}, {"zj", "Beta:"}, {"zk", "a2"}, {"9zk", "Alpha:"}, {"2zj", "Beta:"},
		} {
			for _, r := range step.keys {
				h.press(string(r))
			}
			if got := h.on(); got != step.row {
				t.Fatalf("%s landed on %q, want %q", step.keys, got, step.row)
			}
		}
		if len(h.m.folded) != 0 {
			t.Fatal("a motion changed a fold")
		}
	})
	t.Run("they sweep and complete an operator", func(t *testing.T) {
		h := branches(t)
		h.press("V", "z", "j")
		if len(h.m.picked) != 3 {
			t.Fatalf("Vzj selected %d rows, want Alpha: a1 a2", len(h.m.picked))
		}
		h.press("esc", "g", "g", "d", "z", "j")
		if len(h.m.vis) != 4 || h.on() != "Beta:" {
			t.Fatalf("dzj left %d rows on %q:\n%s", len(h.m.vis), h.on(), h.rows())
		}
	})
}

func TestFoldALevelAtATime(t *testing.T) {
	h := branches(t)
	steps := len(h.m.undo)
	for _, step := range []struct {
		keys string
		rows int
		says string
	}{
		{"zm", 8, ""}, {"zm", 4, ""}, {"zm", 4, "every row here is folded"},
		{"zr", 8, ""}, {"zr", 9, ""}, {"zr", 9, "nothing is folded here"},
		{"2zm", 4, ""}, {"5zr", 9, ""},
	} {
		h.m.msg = ""
		for _, r := range step.keys {
			h.press(string(r))
		}
		if len(h.m.vis) != step.rows || !strings.Contains(h.status(), step.says) {
			t.Fatalf("%s shows %d rows, status %q; want %d rows saying %q", step.keys, len(h.m.vis), h.status(), step.rows, step.says)
		}
	}
	if len(h.m.undo) != steps {
		t.Fatal("folding made an undo step")
	}
}

package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/sigil"
	"maps"
	"strings"
	"testing"
)

func TestPPutsTheRegister(t *testing.T) {
	t.Run("delete move put and two undos", func(t *testing.T) {
		h := countOutline(t, 4)
		original, steps := h.m.current(), len(h.m.undo)
		h.press("d", "d", "j", "p")
		h.want("  ○ Task 01", "  ○ Task 02", "▌ ○ Task 00", "  ○ Task 03")
		if h.m.current() == original || h.status() != "put 1 row" || len(h.m.undo) != steps+2 {
			t.Fatal("put must create a fresh row and its own undo step")
		}
		register := h.m.register
		h.press("u")
		h.want("  ○ Task 01", "  ○ Task 02", "▌ ○ Task 03")
		h.press("u")
		h.want("▌ ○ Task 00", "  ○ Task 01", "  ○ Task 02", "  ○ Task 03")
		if h.m.current() != original || h.m.register != register {
			t.Fatal("undo must restore the original identity and keep the register")
		}
	})
	t.Run("ddp swaps neighbours", func(t *testing.T) {
		h := countOutline(t, 3)
		h.press("d", "d", "p")
		h.want("  ○ Task 01", "▌ ○ Task 00", "  ○ Task 02")
	})
	t.Run("copy a subtree at its level with fields", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Alpha\n\tHeading:\n\t\tTask ! #tag @2026-12-01\n\t\t\tDetail\n\tOther")
		h.press("f", `"Alpha"`, "enter", "j", "y", "y")
		original, register, steps := h.m.current(), h.m.register, len(h.m.undo)
		h.press("p")
		h.want("  ▾ Heading: ───── 0/4", "    ○ Task ! @Dec 1 #tag", "      ○ Detail", "    ○ Task ! @Dec 1 #tag", "▌     ○ Detail", "  ○ Other")
		copy := h.m.tree.Row(h.m.current()).Parent
		if copy == original || h.m.tree.Row(copy).Parent != h.m.tree.Row(original).Parent ||
			h.m.register != register || h.status() != "put 2 rows" || len(h.m.undo) != steps+1 {
			t.Fatal("subtree put lost level, identity, register, status or undo grouping")
		}
		h.press("u")
		h.want("  ▾ Heading: ───── 0/2", "    ○ Task ! @Dec 1 #tag", "      ○ Detail", "▌ ○ Other")
	})
	t.Run("before keeps multiple roots and children in order", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Alpha\n\tFirst\n\t\tChild\n\tSecond\n\tTarget")
		h.press("f", `"Alpha"`, "enter", "3", "y", "y", "G")
		register, steps := h.m.register, len(h.m.undo)
		h.press("P")
		h.want("  ○ First", "    ○ Child", "  ○ Second", "  ○ First", "    ○ Child", "▌ ○ Second", "  ○ Target")
		if h.status() != "put 3 rows" || h.m.register != register || len(h.m.undo) != steps+1 {
			t.Fatal("P lost row count, register or undo grouping")
		}
		h.press("u")
		h.want("  ○ First", "    ○ Child", "  ○ Second", "▌ ○ Target")
	})
	t.Run("each put creates fresh rows and drops a count", func(t *testing.T) {
		h := countOutline(t, 1)
		h.press("y", "y")
		register := h.m.register
		h.press("3", "p", "2", "p", "4", "P")
		h.want("  ○ Task 00", "  ○ Task 00", "▌ ○ Task 00", "  ○ Task 00")
		if len(h.m.tree.Children(h.m.at.root)) != 4 || h.m.register != register || h.m.count != 0 {
			t.Fatal("put did not create exactly one fresh row per press or retain the register")
		}
	})
	t.Run("done task stays done", func(t *testing.T) {
		h := countOutline(t, 1)
		h.command("closed")
		h.press("x", "y", "y", "p")
		h.want("  ✓ Task 00", "▌ ✓ Task 00")
	})
	for _, put := range []string{"p", "P"} {
		t.Run(put+" empty register", func(t *testing.T) {
			h := start(t)
			gen, steps := h.m.tree.Gen(), len(h.m.undo)
			h.press(put)
			if h.msg() != "nothing to put: yy copies rows, dd deletes them into the register" || h.m.ask != nil || h.m.tree.Gen() != gen || len(h.m.undo) != steps {
				t.Fatal("empty register changed rows or opened a picker")
			}
		})
		t.Run(put+" empty place", func(t *testing.T) {
			h := countOutline(t, 1)
			h.press("d", "d", put)
			h.want("▌ ○ Task 00")
			if h.m.tree.Row(h.m.current()).Parent != h.m.at.root || h.status() != "put 1 row" {
				t.Fatal("empty place did not receive a child")
			}
		})
		for _, place := range []string{"Today", "filter", "flat filter", "selection", "sweep", "sidebar"} {
			t.Run(put+" refused in "+place, func(t *testing.T) {
				h := countOutline(t, 3).wide()
				h.press("y", "y")
				message := "nothing selected"
				switch place {
				case "Today":
					h.press("t", "f", `"Today"`, "enter")
					message = "a list has no order"
				case "filter", "flat filter":
					h.press("/", `"Task"`)
					if place == "flat filter" {
						h.press("ctrl+t")
					}
					h.press("enter")
					message = "clear the filter first"
				case "selection":
					h.press("v")
				case "sweep":
					h.press("V", "j")
				case "sidebar":
					h.press("tab")
					message = ""
				}
				before, gen, steps, register := h.rows(), h.m.tree.Gen(), len(h.m.undo), h.m.register
				h.press(put)
				if !strings.Contains(h.status(), message) || h.rows() != before || h.m.tree.Gen() != gen || len(h.m.undo) != steps || h.m.register != register || h.m.ask != nil {
					t.Fatalf("put refusal changed state or had wrong message: %q", h.status())
				}
			})
		}
	}
	t.Run("failed put keeps rows register and history", func(t *testing.T) {
		h := countOutline(t, 2).wide()
		h.press("2", "y", "y")
		before, register, steps := h.rows(), h.m.register, len(h.m.undo)
		h.m.backend = &failCountedMove{Backend: h.m.backend}
		h.press("P")
		if h.rows() != before || h.m.register != register || len(h.m.undo) != steps || h.msg() != "not saved, nothing changed: disk full" {
			t.Fatalf("failed put changed state or overwrote the error: %q", h.msg())
		}
	})
	t.Run("f opens Go to, Ctrl+O returns, and the sidebar jumps too", func(t *testing.T) {
		h := countOutline(t, 3)
		h.press("j")
		before := h.rows()
		h.press("f")
		if h.m.ask == nil || h.m.ask.kind != askJump || !strings.HasPrefix(h.bottom(), "Go to ›") {
			t.Fatal("f did not open Go to")
		}
		h.press(`"Inbox"`, "enter", "ctrl+o")
		if h.header() != "Project  · 3 to do" || h.rows() != before {
			t.Fatal("Ctrl+O did not restore the previous place and cursor")
		}
		h.press("tab", "f", `"Inbox"`, "enter")
		if h.m.sideFocus || h.header() != "Inbox" {
			t.Fatal("sidebar f did not jump")
		}
	})
}

func TestIAndAOpenTypingAndCcRetypes(t *testing.T) {
	t.Run("append and insert drop counts", func(t *testing.T) {
		h := countOutline(t, 2)
		h.press("3", "A", `" café"`, "esc")
		h.want("▌ ○ Task 00 café", "  ○ Task 01")
		h.press("2", "I", `"New "`, "esc")
		h.want("▌ ○ New Task 00 café", "  ○ Task 01")
		h.press("j")
		if h.m.cursor != 1 || h.m.count != 0 {
			t.Fatal("typing entry leaked a count")
		}
	})

	t.Run("retype preserves all fields and undoes once", func(t *testing.T) {
		h := countOutline(t, 1)
		h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
		h.press("A", "ctrl+u", `"Old ! @2026-11-20 @@2026-11-14 #release $done"`, "esc", "t")
		id := h.m.current()
		before := maps.Clone(h.m.tree.Row(id).Fields)
		undos := len(h.m.undo)
		h.press("5", "c")
		if h.m.edit != nil || !strings.Contains(h.status(), "c") || h.m.count != 0 || h.m.opCount != 0 {
			t.Fatal("c did not wait and drop its count")
		}
		h.press("c")
		if got := string(h.m.edit.buf); got != " ! @2026-11-20 @@2026-11-14 #release $done" || h.m.edit.caret != 0 {
			t.Fatalf("cc opened %q at %d", got, h.m.edit.caret)
		}
		if !maps.Equal(before, h.m.tree.Row(id).Fields) || len(h.m.undo) != undos {
			t.Fatal("cc wrote before typing ended")
		}
		h.press(`"New"`, "esc")
		h.want("▌ ✓ New ! ★ @fri @@Nov 14 #release")
		want := maps.Clone(before)
		want[sigil.FieldText] = "New"
		if !maps.Equal(want, h.m.tree.Row(id).Fields) || len(h.m.undo) != undos+1 {
			t.Fatalf("retype changed fields or history: %v", h.m.tree.Row(id).Fields)
		}
		h.press("u")
		if !maps.Equal(before, h.m.tree.Row(id).Fields) || len(h.m.undo) != undos {
			t.Fatal("one undo did not restore all fields")
		}
		h.want("▌ ✓ Old ! ★ @fri @@Nov 14 #release")
		h.press("c", "c", "esc")
		delete(want, sigil.FieldText)
		if !maps.Equal(want, h.m.tree.Row(id).Fields) || h.m.current() != id {
			t.Fatal("blank retype lost the row or its fields")
		}
		h.press("u")
		if !maps.Equal(before, h.m.tree.Row(id).Fields) {
			t.Fatal("undo did not restore blank retype")
		}
	})

	t.Run("state survives a changed text default", func(t *testing.T) {
		for _, tc := range []struct{ old, text, state string }{
			{"Heading:", "Plain", ""},
			{"Task", "Heading:", sigil.Open},
			{"Note $note", "Plain", ""},
			{"Task *2w @@2026-11-20", "Heading:", sigil.Open},
		} {
			t.Run(tc.old, func(t *testing.T) {
				h := countOutline(t, 1)
				h.press("A", "ctrl+u", `"`+tc.old+`"`, "esc")
				id := h.m.current()
				before := maps.Clone(h.m.tree.Row(id).Fields)
				h.press("c", "c", `"`+tc.text+`"`, "esc")
				want := maps.Clone(before)
				want[sigil.FieldText] = tc.text
				if got := h.m.tree.Row(id).Fields; !maps.Equal(want, got) || got[sigil.FieldState] != tc.state {
					t.Fatalf("retype changed fields: %v", got)
				}
				h.press("u")
				if !maps.Equal(before, h.m.tree.Row(id).Fields) {
					t.Fatal("undo did not restore original fields")
				}
			})
		}
	})

	t.Run("c cancels without dispatch and e only steps into the text", func(t *testing.T) {
		h := countOutline(t, 3)
		for _, k := range []string{"esc", "j", "g", "G", "d", "y", "A", "I", "2", "0", "f", "!", "v"} {
			gen, undos, cur, root := h.m.tree.Gen(), len(h.m.undo), h.m.current(), h.m.at.root
			h.press("c", k)
			if h.m.edit != nil || h.m.ask != nil || h.m.operator != "" || h.m.prefix != "" || h.m.count != 0 || h.m.tree.Gen() != gen || len(h.m.undo) != undos || h.m.current() != cur || h.m.at.root != root || len(h.m.picked) != 0 {
				t.Fatalf("c %s did not cancel without acting", k)
			}
		}
		// e is a word motion now: it steps into the text and types nothing.
		gen, undos := h.m.tree.Gen(), len(h.m.undo)
		h.press("e")
		if h.m.edit == nil || !h.m.edit.normal || h.m.edit.caret != 3 {
			t.Fatal("e did not step into the text at the end of the first word")
		}
		h.press("esc")
		if h.m.edit != nil || h.m.tree.Gen() != gen || len(h.m.undo) != undos {
			t.Fatal("stepping in and out changed the row")
		}
		h.want("▌ ○ Task 00", "  ○ Task 01", "  ○ Task 02")
	})

	t.Run("all entries refuse selection and end sweeps", func(t *testing.T) {
		for _, entry := range [][]string{{"A"}, {"I"}, {"c", "c"}} {
			h := countOutline(t, 3)
			h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 12})
			h.press("V", "j", "4")
			gen, undos := h.m.tree.Gen(), len(h.m.undo)
			h.press(entry...)
			if h.m.edit != nil || h.m.tree.Gen() != gen || len(h.m.undo) != undos || len(h.m.picked) != 2 || h.m.sweep != "" || h.m.count != 0 || !strings.Contains(h.status(), "that works on one row") {
				t.Fatalf("%v did not refuse selection: %s", entry, h.status())
			}
		}
	})

	t.Run("lists and filters", func(t *testing.T) {
		for _, place := range []string{"Today", "filter", "flat filter"} {
			t.Run(place, func(t *testing.T) {
				h := countOutline(t, 1)
				if place == "Today" {
					h.press("t", "f", `"Today"`, "enter")
				} else {
					h.press("/", `"Task"`)
					if place == "flat filter" {
						h.press("ctrl+t")
					}
					h.press("enter")
				}
				id := h.m.current()
				h.press("A", `" end"`, "esc", "I", `"Start "`, "esc")
				if got := h.m.tree.Row(id).Text(); got != "Start Task 00 end" {
					t.Fatalf("typing in %s: %q", place, got)
				}
				h.press("c", "c", `"Replacement"`, "esc")
				if h.m.tree.Row(id).Text() != "Replacement" || h.m.current() != id {
					t.Fatalf("retype in %s lost the row", place)
				}
			})
		}
	})
}

func TestDotRepeatsEveryChangeToRows(t *testing.T) {
	t.Run("keys that act on rows, with the count they were given", func(t *testing.T) {
		h := countOutline(t, 6)
		h.press("x", "j", ".")
		h.want("  ✓ Task 00", "▌ ✓ Task 01", "  ○ Task 02", "  ○ Task 03", "  ○ Task 04", "  ○ Task 05")
		steps := len(h.m.undo)
		h.press("j", "2", "!", "2", "j", ".")
		h.want("  ✓ Task 00", "  ✓ Task 01", "  ○ Task 02 !", "  ○ Task 03 !", "▌ ○ Task 04 !", "  ○ Task 05 !")
		if len(h.m.undo) != steps+2 {
			t.Fatal("a repeated count should be one undo step")
		}
		// A count given to the dot replaces the remembered one.
		h.press("g", "g", "1", ".")
		h.want("▌ ✓ Task 00 !", "  ✓ Task 01", "  ○ Task 02 !", "  ○ Task 03 !", "  ○ Task 04 !", "  ○ Task 05 !")
		h.press("u", "t", "j", ".")
		if h.m.tree.Row(h.m.current()).Fields["today"] == "" {
			t.Fatal("the dot did not repeat t")
		}
	})

	t.Run("operators with what completed them", func(t *testing.T) {
		h := countOutline(t, 8)
		h.press("d", "d", ".")
		h.want("▌ ○ Task 02", "  ○ Task 03", "  ○ Task 04", "  ○ Task 05", "  ○ Task 06", "  ○ Task 07")
		h.press("d", "j", ".")
		h.want("▌ ○ Task 06", "  ○ Task 07")
		h.press("u", "u", "u", "u")
		h.press("g", "g", "j", ">", ">", "j", ".")
		rest := []string{"  ○ Task 03", "  ○ Task 04", "  ○ Task 05", "  ○ Task 06", "  ○ Task 07"}
		h.want(append([]string{"  ○ Task 00", "    ○ Task 01", "▌   ○ Task 02"}, rest...)...)
		h.press("<", "<", "k", ".")
		h.want(append([]string{"  ○ Task 00", "▌ ○ Task 01", "  ○ Task 02"}, rest...)...)
	})

	t.Run("reorder and put", func(t *testing.T) {
		h := countOutline(t, 4)
		h.press("J", ".")
		h.want("  ○ Task 01", "  ○ Task 02", "▌ ○ Task 00", "  ○ Task 03")
		h.press("y", "y", "p", ".")
		h.want("  ○ Task 01", "  ○ Task 02", "  ○ Task 00", "  ○ Task 00", "▌ ○ Task 00", "  ○ Task 03")
		// A copy changes nothing, so the put is still what is repeated.
		h.press("G", "y", "y", ".")
		h.want("  ○ Task 01", "  ○ Task 02", "  ○ Task 00", "  ○ Task 00", "  ○ Task 00", "  ○ Task 03", "▌ ○ Task 03")
	})

	t.Run("typed text: A I cc o O", func(t *testing.T) {
		h := countOutline(t, 3)
		h.press("A", `" now #home"`, "esc", "j", ".")
		h.want("  ○ Task 00 now #home", "▌ ○ Task 01 now #home", "  ○ Task 02")
		steps := len(h.m.undo)
		h.press("g", "g", "I", `"Do "`, "esc", "v", "v", "v", ".")
		if len(h.m.undo) != steps+2 {
			t.Fatal("typing into a selection should be one undo step")
		}
		h.press("esc")
		h.want("  ○ Do Do Task 00 now #home", "  ○ Do Task 01 now #home", "▌ ○ Do Task 02")
		h.press("c", "c", `"Same"`, "esc", "k", ".")
		h.want("  ○ Do Do Task 00 now #home", "▌ ○ Same #home", "  ○ Same")
		h.press("o", `"Next @tom"`, "esc", ".", "O", `"Above"`, "esc", ".")
		h.want("  ○ Do Do Task 00 now #home", "  ○ Same #home", "  ○ Next @tomorrow", "▌ ○ Above", "  ○ Above", "  ○ Next @tomorrow", "  ○ Same")
		// Typing that did more than add text where it began is not repeated.
		h.press("A", "backspace", "backspace", `"x"`, "esc", "j", ".")
		h.want("  ○ Do Do Task 00 now #home", "  ○ Same #home", "  ○ Next @tomorrow", "  ○ Abox", "▌ ○ Above", "  ○ Above", "  ○ Next @tomorrow", "  ○ Same")
	})

	t.Run("undo, a copy, a motion and a refused key leave it remembered", func(t *testing.T) {
		h := countOutline(t, 4)
		h.press("x", "u", "j", "y", "y", "G", "x", "u")
		h.press("g", "g", "o", "esc", ".")
		h.want("▌ ✓ Task 00", "  ○ Task 01", "  ○ Task 02", "  ○ Task 03")
	})
}

func TestIndentAndOutdentAreOperators(t *testing.T) {
	h := countOutline(t, 5)
	h.press("j", ">")
	if h.m.pending() != ">" {
		t.Fatalf("pending operator = %q", h.m.pending())
	}
	h.press("j")
	h.want("  ○ Task 00", "▌   ○ Task 01", "    ○ Task 02", "  ○ Task 03", "  ○ Task 04")
	if len(h.m.undo) == 0 {
		t.Fatal("no undo step")
	}
	h.press("<", ")")
	h.want("  ○ Task 00", "▌ ○ Task 01", "  ○ Task 02", "  ○ Task 03", "  ○ Task 04")
	steps := len(h.m.undo)
	h.press("2", ">", ">")
	h.want("  ○ Task 00", "▌   ○ Task 01", "    ○ Task 02", "  ○ Task 03", "  ○ Task 04")
	if len(h.m.undo) != steps+1 {
		t.Fatal("a counted indent should be one undo step")
	}
	// Another key cancels the operator and does nothing.
	gen := h.m.tree.Gen()
	h.press(">", "x", "<", "esc")
	if h.m.tree.Gen() != gen || h.m.operator != "" {
		t.Fatal("a canceled operator acted")
	}
	// On a selection one key shifts, as in Vim's visual mode, and is one
	// undo step.
	h.press("2", "<", "<", "j", "V", "j")
	h.want("  ○ Task 00", "  ○ Task 01", " ┃○ Task 02", "▌┃○ Task 03", "  ○ Task 04")
	steps = len(h.m.undo)
	h.press(">")
	h.want("  ○ Task 00", "  ○ Task 01", " ┃  ○ Task 02", "▌┃  ○ Task 03", "  ○ Task 04")
	if h.m.operator != "" || h.m.sweep != "" || len(h.m.undo) != steps+1 {
		t.Fatal("> on a selection waited for a second key or was not one undo step")
	}
	h.press("<")
	h.want("  ○ Task 00", "  ○ Task 01", " ┃○ Task 02", "▌┃○ Task 03", "  ○ Task 04")
	h.press("2", ">")
	if !strings.HasPrefix(h.status(), "a count cannot act on a selection") || h.m.operator != "" {
		t.Fatalf("status = %q", h.status())
	}
}

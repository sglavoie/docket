package tui

import (
	"strings"
	"testing"
	"time"
)

func TestDotRepeatsTheLastStampOrMove(t *testing.T) {
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Alpha\n\tFirst\n\tSecond\n\tThird\nBeta\n\tStorage:")
		h.press("f", `"alpha"`, "enter", "g", "g")
		return h
	}
	t.Run("stamp row and selection each undo once", func(t *testing.T) {
		h := fixture(t)
		h.press("#", `"work @+3d"`, "enter", "j", ".")
		h.want("  ○ First @wed #work", "▌ ○ Second @wed #work", "  ○ Third")
		h.press("u")
		h.want("  ○ First @wed #work", "▌ ○ Second", "  ○ Third")
		h.press("v", "v", ".")
		h.want("  ○ First @wed #work", " ┃○ Second @wed #work", "▌┃○ Third @wed #work")
		h.press("u", "esc")
		h.want("  ○ First @wed #work", "▌ ○ Second", "  ○ Third")
		// Undo and other keys retain the exact line, with dates read anew.
		h.clock = h.clock.Add(24 * time.Hour)
		h.press(".")
		if got := h.m.tree.Row(h.m.current()).Fields["due"]; got != "2026-11-19" {
			t.Fatalf("repeated date = %q", got)
		}
		h = open(t, h.path).wide()
		h.press(".")
		if h.status() != "nothing to repeat" {
			t.Fatalf("repeat survived restart: %q", h.status())
		}
	})
	t.Run("Inbox filing and undo retain named destination", func(t *testing.T) {
		h := fixture(t)
		h.press("a", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "enter", "enter")
		h.press("f", `"inbox"`, "enter", "m", `"beta"`, "enter")
		for _, want := range []string{"▌ ○ Two\n  ○ Three", "▌ ○ Three", "Everything is filed"} {
			if h.status() != "moved to Beta" || h.rows() != want && !strings.Contains(h.rows(), want) {
				t.Fatalf("filing = %q\n%s, want\n%s", h.status(), h.rows(), want)
			}
			if len(h.m.tree.Children(inboxID)) != 0 {
				h.press(".")
			}
		}
		h.press("u")
		h.want("▌ ○ Three")
		h.press(".")
		if h.status() != "moved to Beta" || len(h.m.tree.Children(inboxID)) != 0 {
			t.Fatalf("repeat after undo = %q\n%s", h.status(), h.rows())
		}
		h.press("f", `"beta"`, "enter")
		h.want("▌ · Storage:", "  ○ One", "  ○ Two", "  ○ Three")
	})
	for _, kind := range []string{"stamp", "move"} {
		t.Run("here and unreadable stamp retain "+kind, func(t *testing.T) {
			h := fixture(t)
			if kind == "stamp" {
				h.press("#", `"kept"`, "enter")
			} else {
				h.press("m", `"beta"`, "enter", "u")
			}
			h.press("g", "g", "v", "m", "enter", "esc") // Move First here, after Second.
			h.press("@", `"nonsense"`, "enter")
			if h.status() == "" || h.m.ask == nil {
				t.Fatal("unreadable stamp must leave its prompt open")
			}
			h.press("esc", "g", "g", ".")
			if kind == "stamp" {
				h.want("▌ ○ Second #kept", "  ○ First #kept", "  ○ Third")
			} else {
				if h.status() != "moved to Beta" {
					t.Fatalf("lost destination: %q", h.status())
				}
				h.want("▌ ○ First", "  ○ Third")
			}
		})
	}
	for _, target := range []string{"inbox", "storage"} {
		t.Run("selection appends to "+target, func(t *testing.T) {
			h := fixture(t)
			h.press("m", `"`+target+`"`, "enter", "v", "v", ".")
			label := "Inbox"
			if target == "storage" {
				label = "Beta › Storage"
			}
			if !strings.HasPrefix(h.status(), "moved to "+label+" ") {
				t.Fatalf("message = %q", h.status())
			}
			h.press("u", "esc")
			h.want("▌ ○ Second", "  ○ Third")
			h.press("f", `"`+target+`"`, "enter")
			h.want("▌ ○ First")
		})
	}
	for _, remove := range []string{"destination", "ancestor"} {
		t.Run("refuse deleted "+remove, func(t *testing.T) {
			h := fixture(t)
			h.press("m", `"storage"`, "enter")
			// A delete made here would be what the dot key repeats, so
			// the destination goes in another window on the database.
			other := open(t, h.path).wide()
			if remove == "destination" {
				other.press("f", `"beta"`, "enter", "g", "g", "d", "d")
			} else {
				other.press("f", `"projects"`, "enter", "G", "h", "h", "d", "d")
			}
			h.press("f", `"alpha"`, "enter")
			before, undo := h.rows(), len(h.m.undo)
			h.press(".")
			if h.status() != "destination is no longer live: Beta › Storage" || h.rows() != before || len(h.m.undo) != undo {
				t.Fatalf("deleted destination repeat = %q\n%s", h.status(), h.rows())
			}
		})
	}
	t.Run("cycles roll back the whole selection", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Alpha\n\tFirst\n\tStorage:\n\t\tNested:")
		h.press("f", `"alpha"`, "enter", "g", "g", "m", `"nested"`, "enter", "u")
		h.press("g", "g", "v", "v")
		before, undo := h.rows(), len(h.m.undo)
		h.press(".")
		if !strings.HasPrefix(h.status(), "a row cannot move under itself ") || h.rows() != before || len(h.m.undo) != undo {
			t.Fatalf("cycle = %q\n%s", h.status(), h.rows())
		}
	})
	for _, view := range []string{"list", "context filter", "flat filter"} {
		for _, act := range []string{"stamp", "move"} {
			t.Run(act+" in "+view, func(t *testing.T) {
				h := fixture(t)
				if view == "list" {
					// Picked first: the last change is what is repeated.
					h.command("all")
					h.press("t", "esc")
				}
				if act == "stamp" {
					h.press("#", `"work"`, "enter")
				} else {
					h.press("m", `"beta"`, "enter")
				}
				h.press("u")
				if view == "list" {
					h.press("f", `"today"`, "enter")
				} else {
					h.press("/", `"First|Second|Third"`)
					if view == "flat filter" {
						h.press("ctrl+t")
					}
					h.press("enter")
				}
				h.command("all")
				ids := h.m.acting()
				before, undo := h.rows(), len(h.m.undo)
				h.press(".")
				if len(h.m.undo) != undo+1 || len(ids) != 3 {
					t.Fatal("repeat must apply to all three rows as one undo step")
				}
				for _, id := range ids {
					r := h.m.tree.Row(id)
					if act == "stamp" && r.Fields["tags"] != "work" || act == "move" && h.m.tree.Row(r.Parent).Text() != "Beta" {
						t.Fatalf("repeat missed row: %+v", r)
					}
				}
				h.press("u")
				if h.rows() != before {
					t.Fatalf("undo =\n%s\nwant\n%s", h.rows(), before)
				}
			})
		}
	}
	t.Run("empty repeat sidebar and help bindings", func(t *testing.T) {
		h := start(t).wide()
		h.press(".")
		if h.status() != "nothing to repeat" {
			t.Fatalf("empty repeat = %q", h.status())
		}
		h.press("?")
		if h.m.help {
			t.Fatal("question mark opened help")
		}
		h.command("help")
		if !h.m.help || !strings.Contains(strings.Join(h.lines(), "\n"), "Essentials  the keys of every day") {
			t.Fatal(":help did not open help")
		}
		h.press("?") // Any previously closing key still closes help.
		if h.m.help {
			t.Fatal("question mark did not close help")
		}
		h = fixture(t)
		h.press("#", `"work"`, "enter", "u", "tab")
		before, undo := h.rows(), len(h.m.undo)
		h.press(".", "?")
		if h.m.help || h.rows() != before || len(h.m.undo) != undo || h.status() == "nothing to repeat" {
			t.Fatal("sidebar acted on dot or question mark")
		}
		h.press("tab", ".")
		h.want("▌ ○ First #work", "  ○ Second", "  ○ Third")
	})
}

func TestTheLastCopyOutlivesADelete(t *testing.T) {
	h := outlineOfThree(t)
	h.press("g", "p")
	if !strings.Contains(h.status(), "nothing copied to put") {
		t.Fatalf("status = %q", h.status())
	}
	h.press("y", "y", "k", "d", "d")
	h.want("  · Alpha", "▌ · Gamma")
	h.press("g", "p")
	h.want("  · Alpha", "  · Gamma", "▌ · Gamma")
	h.press("p")
	h.want("  · Alpha", "  · Gamma", "  · Gamma", "▌ · Beta")
	h.press("g", "g", "g", "P")
	h.want("▌ · Gamma", "  · Alpha", "  · Gamma", "  · Gamma", "  · Beta")
	h.press("G", ".")
	h.want("  · Gamma", "  · Alpha", "  · Gamma", "  · Gamma", "▌ · Gamma", "  · Beta")
}

func TestOperatorsTakeRowObjects(t *testing.T) {
	h := branches(t)
	h.press("y", "i", "c")
	if h.status() != "copied 4 rows" || len(h.m.vis) != 9 {
		t.Fatalf("yic: %q", h.status())
	}
	h.press("d", "i", "c")
	if got := h.shown(); got != "Alpha:, Beta:, b1 milk, Gamma, Delta milk:" || h.on() != "Alpha:" {
		t.Fatalf("dic left %q on %q", got, h.on())
	}
	h.press("u", "g", "g", "<", "i", "c")
	h.want(
		"▌ · Alpha:",
		"  ○ a1",
		"  ○ a2",
		"    · deep",
		"  ○ a3",
		"  ▾ Beta: ───── 0/1",
		"    ○ b1 milk",
		"  ○ Gamma",
		"  · Delta milk:",
	)
	h.press("u", "g", "g", "j", "y", "i", "s")
	if h.status() != "copied 4 rows" {
		t.Fatalf("yis: %q", h.status())
	}
	h.press("d", "i", "s")
	if got := h.shown(); got != "Alpha:, Beta:, b1 milk, Gamma, Delta milk:" {
		t.Fatalf("dis left %q", got)
	}
	// The dot key takes the object again where the cursor is now.
	h.press("j", ".")
	if got := h.shown(); got != "Alpha:, Beta:, Gamma, Delta milk:" {
		t.Fatalf(". left %q", got)
	}
	h.press("d", "i", "c")
	if h.status() != "no rows under this one" {
		t.Fatalf("status = %q", h.status())
	}
	// A pending i says so, and anything but an object cancels.
	h.press("d", "i")
	if h.m.pending() != "di" {
		t.Fatalf("pending = %q", h.m.pending())
	}
	h.press("x")
	if got := h.shown(); got != "Alpha:, Beta:, Gamma, Delta milk:" || h.m.operator != "" {
		t.Fatalf("dix changed %q", got)
	}
	// A selection and a filter refuse.
	h.press("v", "d", "i", "s")
	if !strings.Contains(h.status(), "cannot act on a selection") {
		t.Fatalf("status = %q", h.status())
	}
	h.press("esc", "/", `"gamma"`, "enter", "d", "i", "s")
	if !strings.Contains(h.msg(), "open the row first") || len(h.m.tree.Children(h.m.at.root)) != 4 {
		t.Fatalf("msg = %q", h.msg())
	}
}

func TestBringBackTheSelection(t *testing.T) {
	t.Run("gv selects again what Esc cleared", func(t *testing.T) {
		h := branches(t)
		h.press("v", "v", "esc")
		if len(h.m.picked) != 0 {
			t.Fatal("Esc kept the selection")
		}
		h.press("g", "v")
		if !h.m.picked[h.m.vis[0].id] || !h.m.picked[h.m.vis[1].id] || len(h.m.picked) != 2 {
			t.Fatalf("gv picked %v", h.m.picked)
		}
		h.press("x")
	})
	t.Run("gv with nothing cleared says so", func(t *testing.T) {
		h := branches(t)
		h.press("g", "v")
		if !strings.Contains(h.status(), "no selection to bring back") {
			t.Fatalf("status = %q", h.status())
		}
	})
	t.Run("gv swaps with a standing selection", func(t *testing.T) {
		h := branches(t)
		h.press("v", "esc", "G", "v", "g", "v")
		if len(h.m.picked) != 1 || !h.m.picked[h.m.vis[0].id] {
			t.Fatalf("gv picked %v", h.m.picked)
		}
		h.press("g", "v")
		if len(h.m.picked) != 1 || !h.m.picked[h.m.vis[8].id] {
			t.Fatalf("a second gv picked %v", h.m.picked)
		}
	})
}

func TestSwapTheEndsOfASweep(t *testing.T) {
	h := branches(t)
	h.press("j", "V", "2", "j", "o")
	if h.on() != "a1" || len(h.m.picked) != 3 || len(h.m.vis) != 9 {
		t.Fatalf("o left the cursor on %q with %d picked and %d rows", h.on(), len(h.m.picked), len(h.m.vis))
	}
	h.press("k")
	if len(h.m.picked) != 4 || !h.m.picked[h.m.vis[3].id] {
		t.Fatalf("moving the other end picked %d rows", len(h.m.picked))
	}
	h.press("V")
	if h.m.sweep != "" || len(h.m.picked) != 4 {
		t.Fatal("V did not keep the swept rows")
	}
}

package tui

import (
	"github.com/sglavoie/docket/internal/store"
	"strings"
	"testing"
	"time"
)

func TestTodayIsPickedAndKeepsWhatIsLeft(t *testing.T) {
	h := two(t)
	h.press("j", "j", "t", "j", "t", "x")
	h.wantSide(
		"Inbox",
		"Today 1",
		"▌ Projects",
		"Beta ∅",
		"Alpha @",
	)
	h.press("f", `"tod"`, "enter")
	h.want(
		h.edge("▌ ○ One", "@tomorrow · Alpha"),
		h.edge("  ✓ Two", "Alpha"),
	)
	h.press("t")
	h.wantSide(
		"Inbox",
		"▌ Today ✓",
		"Projects",
		"Beta ∅",
		"Alpha @",
	)

	// A launch with something picked opens on Today.
	h.press("t")
	h.st.Close()
	st, err := store.Open(h.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	again := resume(t, h.path, st, h.clock).wide()
	if again.header() != "Today  · 1 ready · next due tomorrow · 1 done · 1 unsized" {
		t.Fatalf("launched on %q", again.header())
	}

	// The next morning the pick left undone is still in Today and says
	// since when; the one closed yesterday is not. Nothing was written.
	next := resume(t, h.path, st, h.clock.Add(24*time.Hour)).wide()
	if next.header() != "Today  · 1 ready · next due today" {
		t.Fatalf("launched on %q", next.header())
	}
	next.want(next.edge("▌ ○ One", "@today · picked Nov 15 · Alpha"))
	next.wantSide(
		"Inbox",
		"▌ Today 1",
		"Projects",
		"Beta ∅",
		"Alpha @ 1d",
	)
	// One t lets it go, and Today is empty from then on.
	next.press("t")
	next.want(next.edge("▌ ○ One", "@today · Alpha"))
	if next.m.tree.Row(next.m.current()).Fields["today"] != "" {
		t.Fatal("t did not unpick the carried row")
	}
	next.wantSide(
		"Inbox",
		"▌ Today",
		"Projects",
		"Beta ∅",
		"Alpha @",
	)
}

func TestTodayIsReordered(t *testing.T) {
	three := func(t *testing.T, startDay bool) *harness {
		h := start(t).wide()
		h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "esc")
		if startDay {
			h.press("o", `"Scheduled @@today"`, "esc", "o", `"Later @@today"`, "esc")
		}
		// Pick Three, One, Two, against their outline order.
		h.press("g", "g", "j", "j", "j", "t", "k", "k", "t", "j", "t", "f", `"today"`, "enter")
		return h
	}
	t.Run("picks moves undo and restart", func(t *testing.T) {
		h := three(t, false)
		h.want(h.edge("▌ ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"))
		positions := map[string]string{}
		for _, id := range h.m.at.rows {
			positions[id] = h.m.tree.Row(id).Pos
		}
		h.press("j", "K")
		h.want(h.edge("▌ ○ One", "Alpha"), h.edge("  ○ Three", "Alpha"), h.edge("  ○ Two", "Alpha"))
		h.press("u")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("▌ ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"))
		h.press("ctrl+r", "J")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("▌ ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"))
		h.press("J")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("▌ ○ One", "Alpha"))
		steps := len(h.m.undo)
		h.press("J")
		if len(h.m.undo) != steps {
			t.Fatal("moving past the end made an undo step")
		}
		h.press("f", `"alpha"`, "enter")
		h.want("▌ ○ One ★", "  ○ Two ★", "  ○ Three ★")
		for id, pos := range positions {
			if row := h.m.tree.Row(id); row.Pos != pos || row.Parent != h.m.at.root {
				t.Fatal("Today changed outline structure")
			}
		}
		h.press("f", `"today"`, "enter")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("▌ ○ One", "Alpha"))
		h.st.Close()
		again := open(t, h.path).wide()
		again.want(again.edge("▌ ○ Three", "Alpha"), again.edge("  ○ Two", "Alpha"), again.edge("  ○ One", "Alpha"))
		again.press("G", "u")
		again.want(again.edge("  ○ Three", "Alpha"), again.edge("▌ ○ One", "Alpha"), again.edge("  ○ Two", "Alpha"))
		again.press("ctrl+r")
		again.want(again.edge("  ○ Three", "Alpha"), again.edge("  ○ Two", "Alpha"), again.edge("▌ ○ One", "Alpha"))
	})
	t.Run("start day rows initialize in one undo step", func(t *testing.T) {
		h := three(t, true)
		h.want(h.edge("▌ ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("  ○ Scheduled", "Alpha"), h.edge("  ○ Later", "Alpha"))
		before := map[string]string{}
		for _, id := range h.m.at.rows {
			before[id] = h.m.tree.Row(id).Fields[fieldTodayPos]
		}
		steps := len(h.m.undo)
		h.press("G", "K")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("▌ ○ Later", "Alpha"), h.edge("  ○ Scheduled", "Alpha"))
		if len(h.m.undo) != steps+1 {
			t.Fatal("initializing and moving did not form one undo step")
		}
		for _, id := range h.m.at.rows {
			if h.m.tree.Row(id).Fields[fieldTodayPos] == "" {
				t.Fatal("a row was left without a place")
			}
		}
		h.press("u")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("  ○ Scheduled", "Alpha"), h.edge("▌ ○ Later", "Alpha"))
		for id, pos := range before {
			if h.m.tree.Row(id).Fields[fieldTodayPos] != pos {
				t.Fatal("undo did not restore the original place")
			}
		}
		h.press("ctrl+r", "J")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("  ○ Scheduled", "Alpha"), h.edge("▌ ○ Later", "Alpha"))
	})
	t.Run("group toggle retains earlier picks and replaces stale positions", func(t *testing.T) {
		h := three(t, false)
		threeID := h.m.current()
		old := h.m.tree.Row(threeID).Fields[fieldTodayPos]
		h.press("t")
		if h.m.tree.Row(threeID).Fields[fieldTodayPos] != old {
			t.Fatal("unpick cleared the stored position")
		}
		// A mixed selection picks only its unpicked member, at the end.
		h.press("v", "v", "t", "esc")
		h.want(h.edge("  ○ One", "Alpha"), h.edge("▌ ○ Two", "Alpha"), h.edge("  ○ Three", "Alpha"))
		h.press("u")
		h.want(h.edge("  ○ Three", "Alpha"), h.edge("  ○ One", "Alpha"), h.edge("▌ ○ Two", "Alpha"))
		if h.m.tree.Row(threeID).Fields[fieldTodayPos] != old || h.m.tree.Row(threeID).Fields["today"] != "" {
			t.Fatal("undo did not restore both pick fields")
		}
		// The next day keeps the picks left undone, in their order, below
		// the day's own picks.
		h.clock = h.clock.Add(24 * time.Hour)
		h.press("f", `"alpha"`, "enter", "g", "g", "j", "j", "t", "f", `"today"`, "enter")
		h.want(h.edge("  ○ Three", "Alpha"), todayRule(h, "Nov 15"), h.edge("  ○ One", "Alpha"), h.edge("▌ ○ Two", "Alpha"))
		if h.m.tree.Row(threeID).Fields[fieldTodayPos] == old {
			t.Fatal("new day retained the old position")
		}
		h.press("g", "g", "v", "v", "v", "t")
		for _, id := range h.m.at.rows {
			if h.m.tree.Row(id).Fields["today"] != "" || h.m.tree.Row(id).Fields[fieldTodayPos] == "" {
				t.Fatal("group unpick did not retain positions")
			}
		}
	})
	t.Run("retained unpicked rows with equal positions", func(t *testing.T) {
		h := three(t, false)
		// Unpicked rows remain in the snapshot. Repicking can reuse their keys.
		h.press("G", "t", "k", "t", "t", "g", "g", "t", "t")
		h.want(h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("▌ ○ Three", "Alpha"))
		h.press("K")
		h.want(h.edge("  ○ One", "Alpha"), h.edge("▌ ○ Three", "Alpha"), h.edge("  ○ Two", "Alpha"))
		h.press("u")
		h.want(h.edge("  ○ One", "Alpha"), h.edge("  ○ Two", "Alpha"), h.edge("▌ ○ Three", "Alpha"))
	})
	t.Run("refusals preserve rows and history", func(t *testing.T) {
		h := three(t, false)
		before, steps := h.rows(), len(h.m.undo)
		for _, k := range []string{"o", "O", ">", "<"} {
			h.act(k)
			if h.msg() == "" || h.rows() != before || len(h.m.undo) != steps {
				t.Fatalf("Today did not refuse %s", k)
			}
		}
		h.press("v")
		for _, k := range []string{"J", "K"} {
			h.press(k)
			if h.msg() != "that works on one row: press Esc to clear the selection" || len(h.m.undo) != steps {
				t.Fatalf("Today selection did not refuse %s: %s", k, h.msg())
			}
		}
		h.press("esc", "/", `"One"`, "enter", "J")
		if h.msg() != "clear the filter first (Esc)" || len(h.m.undo) != steps {
			t.Fatal("filtered Today allowed reorder")
		}
		h.press("esc", "$", `"waiting"`, "enter", "f", `"waiting"`, "enter")
		before, steps = h.rows(), len(h.m.undo)
		for _, k := range []string{"J", "K"} {
			h.press(k)
			if h.msg() != "a list has no order: h shows the row where it lives, Enter works inside it" || h.rows() != before || len(h.m.undo) != steps {
				t.Fatalf("Waiting did not refuse %s", k)
			}
		}
		h.clock = h.clock.Add(15 * 24 * time.Hour)
		for _, keys := range [][]string{{"f", `"stale"`, "enter"}, {":", `"review"`, "enter"}} {
			h.press(keys...)
			before, steps = h.rows(), len(h.m.undo)
			for _, k := range []string{"J", "K"} {
				h.press(k)
				if h.msg() != "a list has no order: h shows the row where it lives, Enter works inside it" || h.rows() != before || len(h.m.undo) != steps {
					t.Fatalf("%s did not refuse %s", h.header(), k)
				}
			}
		}
	})
	t.Run("failed initialization and pick are rolled back", func(t *testing.T) {
		h := three(t, true)
		h.press("G")
		before, steps := h.rows(), len(h.m.undo)
		scheduled := h.m.current()
		h.m.backend = &flaky{Backend: h.m.backend, fail: true}
		for _, k := range []string{"K", "t"} {
			h.press(k)
			if h.rows() != before || len(h.m.undo) != steps || !strings.Contains(h.msg(), "not saved") {
				t.Fatalf("failed %s changed the view or history", k)
			}
			if row := h.m.tree.Row(scheduled); row.Fields[fieldTodayPos] != "" || row.Fields["today"] != "" {
				t.Fatalf("failed %s left fields behind", k)
			}
		}
	})
}

func TestTodayDrawsALineAboveWhatWasCarried(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "enter", `"Four"`, "esc")
	// One and Two are picked today; tomorrow they are carried.
	h.press("g", "g", "j", "t", "j", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	// The next day Three is picked, and Four starts on it.
	h.press("j", "t", "j", "A", `" @@today"`, "esc", "f", `"today"`, "enter")
	h.want(
		h.edge("▌ ○ Three", "Alpha"),
		h.edge("  ○ Four", "Alpha"),
		todayRule(h, "Nov 15"),
		h.edge("  ○ One", "Alpha"),
		h.edge("  ○ Two", "Alpha"),
	)
	// J and K keep each row on its side of the line, and say why.
	h.press("j", "J")
	if h.status() != "today's rows stay above the line: J K order them there" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("j", "K")
	if h.status() != "carried picks stay below the line: t t picks it for today" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("j", "K")
	h.want(
		h.edge("  ○ Three", "Alpha"),
		h.edge("  ○ Four", "Alpha"),
		todayRule(h, "Nov 15"),
		h.edge("▌ ○ Two", "Alpha"),
		h.edge("  ○ One", "Alpha"),
	)
	// Unpicked, a carried row keeps its place, dimmed; picked again for
	// today it joins the day's own rows, after them.
	h.press("t")
	h.want(
		h.edge("  ○ Three", "Alpha"),
		h.edge("  ○ Four", "Alpha"),
		todayRule(h, "Nov 15"),
		h.edge("▌ ○ Two", "Alpha"),
		h.edge("  ○ One", "Alpha"),
	)
	h.press("t")
	h.want(
		h.edge("  ○ Three", "Alpha"),
		h.edge("  ○ Four", "Alpha"),
		h.edge("▌ ○ Two", "Alpha"),
		todayRule(h, "Nov 15"),
		h.edge("  ○ One", "Alpha"),
	)
	// With nothing of the day's own, there is no line to draw.
	h = start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "esc", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("f", `"today"`, "enter")
	h.want(h.edge("▌ ○ One", "picked Nov 15 · Alpha"))
	// Picks carried from different days keep their own days, and the rule
	// names none.
	h = start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "esc", "g", "g", "j", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("j", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("j", "t", "f", `"today"`, "enter")
	h.want(
		h.edge("▌ ○ Three", "Alpha"),
		todayRule(h),
		h.edge("  ○ One", "picked Nov 15 · Alpha"),
		h.edge("  ○ Two", "picked Nov 16 · Alpha"),
	)
}

// A closed pick sinks below the open ones when Today is opened, never under
// the cursor, and J and K keep each part on its side.
func TestTodaySinksClosedPicks(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "esc")
	h.press("g", "g", "j", "t", "j", "t", "j", "t", "f", `"today"`, "enter")
	h.press("x")
	h.want(
		h.edge("▌ ✓ One", "Alpha"),
		h.edge(" ›○ Next · Two", "Alpha"),
		h.edge("  ○ Three", "Alpha"),
	)
	h.press("f", `"alpha"`, "enter", "f", `"today"`, "enter")
	h.want(
		h.edge("  ○ Two", "Alpha"),
		h.edge("  ○ Three", "Alpha"),
		h.edge("▌ ✓ One", "Alpha"),
	)
	h.press("K")
	if h.status() != "closed rows stay below the open ones: x reopens it" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("k", "J")
	if h.status() != "open rows stay above the closed ones: J K order them there" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("j")
	// Reopened, it rises when Today is next opened, back in its place.
	h.press("x", "f", `"alpha"`, "enter", "f", `"today"`, "enter")
	h.want(
		h.edge("▌ ○ One", "Alpha"),
		h.edge("  ○ Two", "Alpha"),
		h.edge("  ○ Three", "Alpha"),
	)
}

func TestReadingTodayAgainDropsWhatLeftItAndKeepsTheCursor(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Docket\n\tFirst\n\tSecond\n\tThird\n\tFourth")
	h.press("f", `"docket"`, "enter", "gg", "4", "t", "f", `"today"`, "enter")
	h.command("e")
	h.wantStatus("read again: nothing changed")
	h.press("j", "t") // Second unpicked stays, dimmed
	if !strings.Contains(h.rows(), "Second") {
		t.Fatalf("an unpicked row left the held list: %q", h.rows())
	}
	h.press("j", "v", "k") // Third selected, the cursor on it
	h.command("e")
	if got := h.msg(); got != "read again · 1 gone" {
		t.Fatalf("message = %q", got)
	}
	if strings.Contains(h.rows(), "Second") {
		t.Fatalf(":e kept the unpicked row: %q", h.rows())
	}
	if got := h.m.tree.Row(h.m.current()).Fields["text"]; got != "Third" {
		t.Fatalf("cursor after :e on %q, want Third", got)
	}
	if len(h.m.picked) != 1 {
		t.Fatalf(":e dropped the selection: %v", h.m.picked)
	}
	// With the cursor's own row gone it takes the next one.
	h.press("t")
	h.command("e")
	if got := h.m.tree.Row(h.m.current()).Fields["text"]; got != "Fourth" {
		t.Fatalf("cursor after its row went = %q, want Fourth", got)
	}
}

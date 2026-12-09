package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
	"testing"
	"time"
)

// two is a wide screen over two projects: Beta, empty, above Alpha, which
// holds a task due tomorrow and one waiting.
func two(t *testing.T) *harness {
	h := start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One @tom"`, "enter", `"Two $w"`, "esc")
	h.press("g", "g", "O", `"Beta"`, "esc")
	h.want(
		"▌ · Beta",
		"  ▾ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
	)
	return h
}

func TestSidebarStatesWhatNeedsAttention(t *testing.T) {
	h := two(t)
	h.wantSide(
		"Inbox",
		"Today",
		"Waiting 1",
		"▌ Projects",
		"Beta ∅",
		"Alpha @",
	)
	for _, l := range h.lines() {
		if w := ansi.StringWidth(l); w > 100 {
			t.Fatalf("line is %d columns wide: %q", w, l)
		}
	}

	// Fifteen days on, the open task is stale and overdue, and the project
	// says how long it has sat.
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	h.press("j")
	h.wantSide(
		"Inbox",
		"Today",
		"Waiting 1",
		"Stale 1",
		"▌ Projects",
		"Beta ∅",
		"Alpha @ 15d",
	)
}

func TestSidebarFocusShowsEachDestination(t *testing.T) {
	h := two(t)
	h.press("tab", "j", "j")
	if h.header() != "Alpha  · 2 to do" {
		t.Fatalf("header = %q", h.header())
	}
	h.want(
		"▌ ○ One @tomorrow",
		"  ◔ Two",
	)
	h.press("k", "k", "k")
	if h.header() != "Waiting  · 1 waiting" {
		t.Fatalf("header = %q", h.header())
	}
	h.want(h.edge("▌ ◔ Two · Alpha", "0d waiting"))

	// Back in the pane, closing the row leaves it in the list it was found
	// in. Its last row closed, the list leaves the sidebar, and undo brings
	// it back.
	h.press("enter", "x")
	h.want(h.edge("▌ ✓ Two · Alpha", "0d"))
	h.wantSide(
		"Inbox",
		"Today",
		"Projects",
		"Beta ∅",
		"Alpha @",
	)
	h.press("u")
	h.wantSideHas("Today", "▌ Waiting 1")
}

// Waiting and Stale are places only while they hold a row, in the sidebar
// and in Go to alike.
func TestWaitingAndStaleGoWhenEmpty(t *testing.T) {
	h := two(t)
	h.wantSide("Inbox", "Today", "Waiting 1", "▌ Projects", "Beta ∅", "Alpha @")
	h.press("f")
	h.wantList([]string{"Inbox", "Today", "Waiting", "Projects", "Beta", "Alpha"}, "Inbox")
	h.press("esc", "j", "j", "j", "x")
	h.wantSide("Inbox", "Today", "▌ Projects", "Beta ∅", "Alpha @")
	h.press("f")
	h.wantList([]string{"Inbox", "Today", "Projects", "Beta", "Alpha"}, "Inbox")
	h.press("esc")
	h.clock = h.clock.AddDate(0, 0, 15)
	h.tick()
	h.wantSideHas("Today", "Stale 1")
	h.press("f")
	h.wantList([]string{"Inbox", "Today", "Stale", "Projects", "Beta", "Alpha"}, "Inbox")
}

func TestAListHasNoStructure(t *testing.T) {
	h := two(t)
	h.press("f", `"wait"`, "enter")
	h.want(h.edge("▌ ◔ Two · Alpha", "0d waiting"))
	for _, k := range []string{"o", "J", ">"} {
		h.act(k)
		if h.status() == "" {
			t.Fatalf("%s was not refused", k)
		}
		h.want(h.edge("▌ ◔ Two · Alpha", "0d waiting"))
	}
	// Enter works inside the row, and Esc returns to the same list.
	h.press("enter")
	if h.header() != "Alpha › Two" {
		t.Fatalf("header = %q", h.header())
	}
	h.press("o", `"a detail $note"`, "esc", "esc")
	h.want(h.edge("▌ ◔ Two +1 · Alpha", "0d waiting"))
}

func TestCaptureFilesInTheInboxOrANamedProject(t *testing.T) {
	h := two(t)
	h.press("a", `"Buy milk"`)
	if got := h.lines()[len(h.lines())-1]; got != "Inbox › Buy milk   files in Inbox" {
		t.Fatalf("capture line = %q", got)
	}
	if c := h.m.View().Cursor; c == nil || c.X != 16 || c.Y != 15 {
		t.Fatalf("caret = %+v", c)
	}
	h.press("enter", `"Fix the build ! %alp"`, "enter")
	if h.status() != "Inbox ›    added to Alpha" {
		t.Fatalf("status = %q, msg = %q", h.status(), h.msg())
	}
	h.press(`"see %nowhere"`, "esc")
	h.want(
		"▌ · Beta",
		"  ▾ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
		"    ○ Fix the build !",
	)
	h.wantSide(
		"Inbox 2",
		"Today",
		"Waiting 1",
		"▌ Projects",
		"Beta ∅",
		"Alpha @",
	)
	h.press("f", `"inb"`, "enter")
	h.want(
		"▌ ○ Buy milk",
		"  ○ see %nowhere",
	)
	// One capture is one undo step.
	h.press("u")
	h.want("▌ ○ Buy milk")
}

func TestMoveARowToAProject(t *testing.T) {
	h := two(t)
	h.press("a", `"Stray thought"`, "enter", "enter", "f", `"inbox"`, "enter")
	h.want("▌ ○ Stray thought")
	h.press("m", `"be"`)
	h.wantList([]string{"Beta"}, "Beta")
	h.wantStatus("Move to › be")
	h.press("enter")
	if h.msg() != "moved to Beta" {
		t.Fatalf("msg = %q", h.msg())
	}
	if !strings.Contains(h.rows(), "Everything is filed") {
		t.Fatalf("an emptied Inbox is no moment:\n%s", h.rows())
	}
	h.press("f", `"beta"`, "enter")
	h.want("▌ ○ Stray thought")
	h.press("u", "f", `"inbox"`, "enter")
	h.want("▌ ○ Stray thought")

	// A picker with no match acts on nothing, and Esc leaves it.
	h.press("m", `"zzz"`, "enter")
	if h.msg() != "nothing matches zzz" || h.m.ask == nil {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("esc")
	h.want("▌ ○ Stray thought")
}

func TestParkedAndClosedProjectsLeaveTheSidebar(t *testing.T) {
	h := two(t)
	h.press("j", "A", `" $parked"`, "esc", "k", "A", `" $done"`, "esc")
	h.want(
		"▌ ✓ Beta",
		"  ◌ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
	)
	// Parked work is in no computed list, however long it sits.
	h.clock = h.clock.Add(30 * 24 * time.Hour)
	h.press("j")
	h.wantSide(
		"Inbox",
		"Today",
		"▌ Projects",
		"1 parked project",
	)
	// It is still reachable by name.
	h.press("f", `"alp"`, "enter")
	if h.header() != "Alpha  · parked · 2 to do" {
		t.Fatalf("header = %q", h.header())
	}
	// The count stands for it in the sidebar, which has no entry to mark.
	h.wantSide(
		"Inbox",
		"Today",
		"Projects",
		"▌ 1 parked project",
	)
}

func TestTheInboxRowIsNeverASibling(t *testing.T) {
	h := two(t)
	h.press("K")
	h.want(
		"▌ · Beta",
		"  ▾ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
	)
	h.press(">", ">")
	if h.msg() != "no row above to indent under" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("O", `"First"`, "esc", "J")
	h.want(
		"  · Beta",
		"▌ · First",
		"  ▾ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
	)
}

func TestANarrowTerminalShowsTheSidebarOnlyWhileFocused(t *testing.T) {
	h := two(t)
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	if strings.Contains(h.lines()[0], "Inbox") {
		t.Fatal("sidebar drawn in a narrow terminal")
	}
	h.press("tab")
	if !strings.Contains(h.lines()[0], "Inbox") {
		t.Fatalf("sidebar not drawn while focused:\n%s", strings.Join(h.lines(), "\n"))
	}
	h.press("j", "k", "enter")
	h.want(
		"▌ · Beta",
		"  ▾ Alpha",
		"    ○ One @tomorrow",
		"    ◔ Two",
	)
}

func TestMoveReachesAHeading(t *testing.T) {
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Alpha\n\tStorage:\n\t\tExisting\n\tFirst\n\tSecond")
		return h
	}
	children := func(h *harness, id string, want ...string) {
		h.t.Helper()
		var got []string
		for _, child := range h.m.tree.Children(id) {
			got = append(got, h.m.tree.Row(child).Text())
		}
		if !slices.Equal(got, want) {
			h.t.Fatalf("children = %q, want %q", got, want)
		}
	}
	t.Run("move and selection append in order", func(t *testing.T) {
		h := fixture(t)
		heading := h.m.headings[0].id
		h.press("m", `"stor"`)
		h.wantList([]string{"Alpha › Storage"}, "Alpha › Storage")
		h.press("enter")
		children(h, heading, "Existing", "Second")
		h.press("u", "f", `"alpha"`, "enter", "g", "g")
		h.press("j", "j", "v", "v")
		h.press("m", `"stor"`, "enter")
		children(h, heading, "Existing", "First", "Second")
		h.press("u", "esc")
		children(h, heading, "Existing")
		h.want("  ▾ Storage: ───── 0/1", "    ○ Existing", "▌ ○ First", "  ○ Second")
	})
	t.Run("equal ranks prefer project then Down reaches heading", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Cold Storage\nAlpha\n\tStorage:\n\tStray")
		hits := match("storage", 3, h.m.targets(askMove))
		if len(hits) != 2 || hits[0].kind != kindProject || hits[1].kind != kindHeading {
			t.Fatalf("matches = %+v", hits)
		}
		project, heading := hits[0].id, hits[1].id
		h.press("m", `"storage"`, "enter")
		children(h, project, "Stray")
		h.press("u", "m", `"storage"`, "down", "enter")
		children(h, heading, "Stray")
	})
	t.Run("nested capture and a jump to the heading", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Alpha\n\tTUI:\n\t\tSidebar:\n\t\t\tExisting\n\tStray")
		heading := h.m.headings[1].id
		if h.m.headings[1].label != "Alpha › TUI › Sidebar" {
			t.Fatalf("heading = %+v", h.m.headings[1])
		}
		h.press("a", `"New %sidebar"`)
		if got := h.status(); got != "Inbox › New %sidebar   files in Alpha › TUI › Sidebar" {
			t.Fatalf("capture = %q", got)
		}
		h.press("enter", "enter")
		children(h, heading, "Existing", "New")
		newID := h.m.tree.Children(heading)[1]
		if h.m.tree.Row(newID).Fields["state"] != "open" {
			t.Fatal("capture under a heading must default to a task")
		}
		h.press("u")
		children(h, heading, "Existing")
		// The jump picker reaches the heading, inside its project: the
		// sidebar stays on the project and Esc backs out to it.
		h.press("f", `"sidebar"`, "enter")
		if h.header() != "Alpha › TUI › Sidebar  · 1 to do" {
			t.Fatalf("header = %q", h.header())
		}
		h.want("▌ ○ Existing")
		if h.m.sel.kind != kindProject || h.m.sel.id != h.m.projectOf(heading).ID {
			t.Fatalf("sidebar selection = %+v", h.m.sel)
		}
		h.press("esc")
		if h.header() != "Alpha  · 2 to do" {
			t.Fatalf("Esc went to %q", h.header())
		}
	})
	t.Run("cycles fail without moving any selected row", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"alpha"`, "enter", "g", "g", "m", `"storage"`, "enter")
		if h.msg() != "a row cannot move under itself" {
			t.Fatalf("self move = %q", h.msg())
		}
		h.press("f", `"projects"`, "enter", "g", "g", "m", `"storage"`, "enter")
		if h.msg() != "a row cannot move under itself" {
			t.Fatalf("descendant move = %q", h.msg())
		}
		// First move would succeed; the second would create a cycle.
		h = start(t).wide()
		h.pasteText("Alpha\n\tFirst\n\tStorage:\n\t\tNested:")
		h.press("f", `"alpha"`, "enter", "g", "g", "v", "v", "m", `"nested"`, "enter")
		if h.msg() != "a row cannot move under itself" {
			t.Fatalf("selected move = %q", h.msg())
		}
		children(h, h.m.at.root, "First", "Storage:")
		children(h, h.m.headings[1].id)
	})
	t.Run("live headings in Inbox and at any depth", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Alpha:\n\tTask\n\t\tDeep:\n\tGone:\n\t\tHidden:\n\tClosed: $done\n\tParked: $parked")
		h.press("f", `"alpha"`, "enter", "g", "g", "j", "j", "d", "d")
		h.press("a", `"Inbox heading:"`, "enter", "enter")
		var labels []string
		for _, e := range h.m.headings {
			labels = append(labels, e.label)
		}
		want := []string{"Inbox › Inbox heading", "Alpha › Task › Deep", "Alpha › Closed", "Alpha › Parked"}
		if !slices.Equal(labels, want) {
			t.Fatalf("headings = %q, want %q", labels, want)
		}
		h.press("a", `"Filed %heading"`, "enter", "enter")
		children(h, h.m.headings[0].id, "Filed")
	})
	t.Run("picker letters reuse scan and edits invalidate it", func(t *testing.T) {
		h := fixture(t)
		// Poison the derived value, leaving the tree intact. A new derivation,
		// even one that reuses the slice's storage, would replace this label.
		h.m.headings[0].label = "Cached heading"
		scanned := h.m.scanned
		h.press("m", `"cached"`)
		if h.m.scanned != scanned || h.m.headings[0].label != "Cached heading" {
			t.Fatal("typing in the picker derived headings again")
		}
		h.wantList([]string{"Cached heading"}, "Cached heading")
		h.press("esc", "f", `"alpha"`, "enter", "g", "g", "A", "ctrl+u", `"Renamed:"`, "esc")
		if h.m.headings[0].label != "Alpha › Renamed" {
			t.Fatalf("edit did not refresh headings: %+v", h.m.headings)
		}
	})
}

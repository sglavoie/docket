package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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

func TestSidebarPagesLikeThePane(t *testing.T) {
	h := start(t).wide() // 16 rows: a page is 14 entries, half is 7
	keys := []string{"o"}
	for i := 1; i <= 20; i++ {
		if i > 1 {
			keys = append(keys, "enter")
		}
		keys = append(keys, fmt.Sprintf(`"P%02d"`, i))
	}
	h.press(append(keys, "esc")...)

	// Entries: Inbox, Today, Projects, then P01 to P20.
	h.press("tab")
	for _, step := range []struct{ key, header string }{
		{"ctrl+d", "P07"},
		{"ctrl+f", "P20"},
		{"ctrl+u", "P13"},
		{"ctrl+b", "Today"},
		{"G", "P20"},
		{"g", "P20"},
		{"g", "Inbox"},
		{"pgdown", "P12"},
		{"pgup", "Inbox"},
		{"g", "Inbox"},
		{"j", "Today"},
		{"end", "P20"},
		{"home", "Inbox"},
	} {
		h.press(step.key)
		if got := h.header(); got != step.header {
			t.Fatalf("after %s, header = %q, want %q", step.key, got, step.header)
		}
	}
}

// A sidebar taller than its pane counts what is scrolled out at each edge,
// and never draws a count over the selection.
func TestSidebarCountsWhatIsScrolledOut(t *testing.T) {
	h := start(t).wide()
	h.press("o")
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H"} {
		h.press(`"`+name+`"`, "enter")
	}
	h.press("esc")
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 9})
	side := func() []string { return strings.Split(h.side(), "\n") }
	if got := side(); got[0] != "Inbox" || got[len(got)-1] != "↓ 5" {
		t.Fatalf("at the top:\n%s", h.side())
	}
	h.press("tab", "G")
	if got := side(); got[0] != "↑ 4" || got[len(got)-1] != "▌ H ∅" {
		t.Fatalf("at the end:\n%s", h.side())
	}
	h.press("k", "k", "k", "k")
	got := side()
	if got[0] != "↑ 3" || got[len(got)-1] != "↓ 2" || !slices.Contains(got, "▌ D ∅") {
		t.Fatalf("in the middle:\n%s", h.side())
	}
}

// A project's sidebar entry is its top-level row, so dd takes it there as it
// does in Projects, and undo and redo keep the focus and follow the project.
func TestTheSidebarDeletesAProjectAndUndoesIt(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Alpha"`, "enter", `"Beta"`, "esc")
	h.press(":", `"tutor"`, "enter", "tab", "d")
	if got := h.status(); !strings.HasPrefix(got, "j k choose · Enter work in it · A I cc rename it · dd delete it · o in Projects adds one") || !strings.HasSuffix(got, " d") {
		t.Fatalf("a waiting d is not shown: %q", got)
	}
	h.press("d")
	if h.msg() != fmt.Sprintf("deleted %d rows", len(readPaste(tutorText))) || !h.m.sideFocus {
		t.Fatalf("msg = %q, focus = %v", h.msg(), h.m.sideFocus)
	}
	h.wantSide("Inbox", "Today", "Projects", "Alpha ∅", "▌ Beta ∅")
	h.press("u")
	if h.msg() != fmt.Sprintf("undo: %d rows back", len(readPaste(tutorText))) {
		t.Fatalf("msg = %q", h.msg())
	}
	h.wantSide("Inbox", "Today", "Projects", "Alpha ∅", "Beta ∅", "▌ Welcome")
	h.press("ctrl+r")
	if h.msg() != fmt.Sprintf("redo: %d rows gone", len(readPaste(tutorText))) {
		t.Fatalf("msg = %q", h.msg())
	}
	h.wantSide("Inbox", "Today", "Projects", "Alpha ∅", "▌ Beta ∅")

	// Anything else in the sidebar is not a row, and says what works.
	h.press("k", "k", "d", "d")
	if h.msg() != "only a project is deleted here: Enter, then dd takes rows" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("d", "j", "d")
	h.wantSide("Inbox", "Today", "Projects", "▌ Alpha ∅", "Beta ∅")
	h.press("enter", "/", `"x"`, "enter", ":", `"save x"`, "enter", "esc", "tab", "g", "g", "j", "j", "d", "d")
	if h.msg() != "a saved filter is not deleted here: :forget x drops it" {
		t.Fatalf("msg = %q\n%s", h.msg(), h.side())
	}
}

// The sidebar is there to show what needs attention, so a young project's
// age stays dim and only one left for weeks is warmed, on a fixed scale, so
// the oldest of a quiet sidebar is not painted red for being the oldest.
// A project with a deadline mark keeps its age dim: one mark speaks.
func TestANeglectedProjectsAgeStandsOut(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(3 * 24 * time.Hour)
	h.press("j")
	if raw := h.m.View().Content; !strings.Contains(raw, darkPalette.dim+"3d") {
		t.Fatalf("a young age is not dim:\n%q", raw)
	}
	h.clock = h.clock.Add(40 * 24 * time.Hour)
	h.press("k")
	// Alpha is overdue, so its mark speaks and its age stays dim.
	if raw := h.m.View().Content; !strings.Contains(raw, darkPalette.dim+"43d") {
		t.Fatalf("an age beside a deadline mark is not dim:\n%q", raw)
	}
	// Review has no marks, so it reads the age warmed.
	h.press("tab", ":", `"review"`, "enter")
	if raw := h.m.View().Content; !strings.Contains(raw, ageStyle(darkPalette, 43)+"43d") {
		t.Fatalf("an old age is not red:\n%q", raw)
	}
}

// A deadline mark stands in a column of its own, so it is read down the
// sidebar whether or not an age follows it, and the ages are right-aligned
// in theirs.
func TestTheSidebarsDeadlineMarksStandInOneColumn(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	// Gamma is new today: a deadline and no age.
	h.press("g", "g", "O", `"Gamma"`, "enter", "tab", `"Three @tom"`, "esc")
	col := func(name string) (mark, end int) {
		for _, l := range h.lines() {
			side := []rune(l)[:h.m.sideWidth()+3]
			if strings.HasPrefix(strings.TrimLeft(string(side), " ▌"), name+" ") {
				s := strings.TrimRight(string(side[:len(side)-2]), " ")
				return strings.IndexRune(string(side), '@'), ansi.StringWidth(s)
			}
		}
		t.Fatalf("no entry for %s:\n%s", name, h.side())
		return 0, 0
	}
	alphaMark, alphaEnd := col("Alpha")
	gammaMark, _ := col("Gamma")
	_, betaEnd := col("Beta")
	if alphaMark != gammaMark {
		t.Fatalf("@ stands at %d for Alpha and %d for Gamma:\n%s", alphaMark, gammaMark, h.side())
	}
	if alphaEnd != betaEnd {
		t.Fatalf("Alpha's age ends at %d and Beta's ∅ at %d:\n%s", alphaEnd, betaEnd, h.side())
	}
	// A name the columns would cut widens the sidebar while the pane keeps
	// its room, so the mark still stands in its column.
	h.press("g", "g", "O", `"bike-maintenance-xy"`, "enter", "tab", `"Four @tom"`, "esc")
	if w := h.m.sideWidth(); w <= sidebarCols {
		t.Fatalf("the sidebar stayed %d wide for a long name:\n%s", w, h.side())
	}
	if longMark, _ := col("bike-maintenance-xy"); longMark != gammaMark+(h.m.sideWidth()-sidebarCols) {
		t.Fatalf("@ stands at %d for the long name, apart from Gamma's at %d:\n%s", longMark, gammaMark, h.side())
	}
	// The columns never cost a name: where the pane has no room to give,
	// one they would cut packs its mark against the edge.
	h.m.Update(tea.WindowSizeMsg{Width: sidebarFrom, Height: 16})
	if w := h.m.sideWidth(); w != sidebarCols {
		t.Fatalf("the sidebar is %d wide at %d columns", w, sidebarFrom)
	}
	if !strings.Contains(h.side(), "bike-maintenance-xy @") {
		t.Fatalf("a long name was cut:\n%s", h.side())
	}
}

// Saved filters are the user's own places, set apart from the four lists
// by a blank line, as Projects is.
func TestSavedFiltersAreAGroupOfTheirOwn(t *testing.T) {
	h := two(t)
	h.press("/", `"One"`, "enter", ":", `"save one"`, "enter", "esc")
	var side []string
	for _, l := range h.lines()[:9] {
		side = append(side, strings.Join(strings.Fields(string([]rune(l)[:sidebarCols])), " "))
	}
	want := []string{"Inbox", "Today", "Waiting 1", "", "/one", "", "▌ Projects"}
	if got := side[:len(want)]; !slices.Equal(got, want) {
		t.Fatalf("sidebar = %q\nwant %q", got, want)
	}
}

// todayRule is the line Today draws between the day's own rows and the
// picks carried from an earlier day, as wide as the pane allows, naming
// the day they were picked on when they share one.
func todayRule(h *harness, day ...string) string {
	w := h.m.width
	if w >= sidebarFrom {
		w -= h.m.sideWidth() + 3
	}
	if len(day) == 0 {
		return "  " + strings.Repeat("─", w-4)
	}
	return ruleNamed(h, "carried from "+day[0])
}

// ruleNamed is a rule across the pane with a label near its left end.
func ruleNamed(h *harness, label string) string {
	w := h.m.width
	if w >= sidebarFrom {
		w -= h.m.sideWidth() + 3
	}
	label = " " + label + " "
	return "  ──" + label + strings.Repeat("─", w-6-len([]rune(label)))
}

// A project's sidebar entry is its top-level row, so its name is typed in
// the entry with the keys that type in that row in Projects, as one undo
// step, and the focus stays in the sidebar.
func TestTheSidebarRenamesAProject(t *testing.T) {
	h := two(t)
	h.press("tab", "j", "j", "A", `" Two"`)
	if got := h.status(); got != "Enter or Esc done" {
		t.Fatalf("status = %q", got)
	}
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ Alpha Two")
	if c := h.m.View().Cursor; c == nil || c.X != 2+len("Alpha Two") || c.Y != 6 {
		t.Fatalf("caret = %+v", c)
	}
	// Nothing carries the typing out of the name: not Tab, not Enter.
	h.press("tab", "enter")
	if h.m.edit != nil || !h.m.sideFocus || h.m.tree.Row(h.m.sel.id).Text() != "Alpha Two" {
		t.Fatalf("edit = %v, focus = %v, %q", h.m.edit, h.m.sideFocus, h.m.tree.Row(h.m.sel.id).Text())
	}
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ Alpha Two @")
	if !strings.HasPrefix(h.header(), "Alpha Two") {
		t.Fatalf("header = %q", h.header())
	}
	h.press("u")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ Alpha @")
	h.press("ctrl+r")

	// c with a motion changes the name from its start; cc retypes it all.
	h.press("c", "w", `"Uno"`, "esc")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ Uno Two @")
	h.press("I", `"The "`, "esc")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ The Uno Two @")

	// A word motion steps into the name, and the grammar there stays in it.
	h.press("w")
	h.wantTyping("The Uno Two", 0)
	h.press("w", "j", "k")
	h.wantTyping("The Uno Two", 4)
	h.press("d", "w", "esc")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ The Two @")

	h.press("c", "i", "w", `"One"`, "esc")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "Beta ∅", "▌ One Two @")
	h.press("c", "i", "w", `"The"`, "esc")

	// An empty project's name is typed as well, with nothing in the pane.
	h.press("k", "c", "c", `"Gamma"`, "enter")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "▌ Gamma ∅", "The Two @")

	// A name typed out of the list gives the selection to the entry in its
	// place, as dd does.
	h.press("A", `" $p"`, "enter")
	h.wantSide("Inbox", "Today", "Waiting 1", "Projects", "▌ The Two @", "1 parked project")

	// Anything else in the sidebar has no name to type.
	h.press("k", "A")
	if h.m.edit != nil || h.msg() != "only a project is renamed here: Enter, then A or I types in rows" {
		t.Fatalf("edit = %v, msg = %q", h.m.edit, h.msg())
	}
}

// Too narrow for both, the sidebar alone takes the name being typed, and
// a long one wraps inside it.
func TestANarrowSidebarRenamesAProject(t *testing.T) {
	h := two(t)
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	h.press("tab", "j", "A", `" is a project with a long name"`)
	got := h.lines()
	if got[5] != "▌ Beta is a project with" || got[6] != "▌  a long name          " {
		t.Fatalf("sidebar:\n%s", strings.Join(got, "\n"))
	}
	if c := h.m.View().Cursor; c == nil || c.X != 2+len(" a long name") || c.Y != 6 {
		t.Fatalf("caret = %+v", c)
	}
	h.press("enter")
	if text := h.m.tree.Row(h.m.sel.id).Text(); text != "Beta is a project with a long name" || !h.m.sideFocus {
		t.Fatalf("%q, focus = %v", text, h.m.sideFocus)
	}
}

// A sidebar that takes a narrow pane keeps each count beside its name, and
// does not send it to the far edge.
func TestANarrowSidebarKeepsCountsBesideNames(t *testing.T) {
	h := work(t)
	h.press("a", `"Thought"`, "enter", "esc")
	h.m.Update(tea.WindowSizeMsg{Width: 70, Height: 12})
	h.press("tab")
	// Short names: as wide as it is drawn beside the pane, not wider.
	lines := h.lines()
	if got, want := strings.TrimRight(lines[0], " "), "  Inbox"+strings.Repeat(" ", sidebarCols-8)+"1"; got != want {
		t.Fatalf("sidebar = %q, want %q", got, want)
	}
	// A longer name widens it to fit, so it is not cut, up to 40 columns.
	h.press("esc", "g", "g", "c", "c", `"A project with a longer name"`, "esc", "tab")
	if got, want := strings.TrimRight(h.lines()[0], " "), "  Inbox"+strings.Repeat(" ", 30-8)+"1"; got != want {
		t.Fatalf("sidebar = %q, want %q", got, want)
	}
	h.press("esc", "c", "c", `"A project with a name far too long for any sidebar"`, "esc", "tab")
	if got, want := strings.TrimRight(h.lines()[0], " "), "  Inbox"+strings.Repeat(" ", sidebarAlone-8)+"1"; got != want {
		t.Fatalf("sidebar = %q, want %q", got, want)
	}
	h.m.Update(tea.WindowSizeMsg{Width: 30, Height: 12})
	if got, want := strings.TrimRight(h.lines()[0], " "), "  Inbox"+strings.Repeat(" ", 22)+"1"; got != want {
		t.Fatalf("sidebar = %q, want %q", got, want)
	}
}

// The last word on sync stays at the sidebar's foot when the projects
// scroll, so a pass that failed is never out of sight.
func TestAScrolledSidebarKeepsTheSyncLine(t *testing.T) {
	h := start(t).wide()
	h.press("o")
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H"} {
		h.press(`"`+name+`"`, "enter")
	}
	h.press("esc")
	h.m.syncNote, h.m.syncFailed = "sync failed", true
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 11})
	side := func() []string { return strings.Split(h.side(), "\n") }
	if got := side(); got[0] != "Inbox" || got[len(got)-2] != "↓ 5" || got[len(got)-1] != "sync failed" {
		t.Fatalf("at the top:\n%s", h.side())
	}
	if !strings.Contains(h.m.View().Content, darkPalette.alert+"sync failed") {
		t.Fatal("the alarm lost its colour")
	}
	h.press("tab", "G")
	if got := side(); got[len(got)-2] != "▌ H ∅" || got[len(got)-1] != "sync failed" {
		t.Fatalf("at the end:\n%s", h.side())
	}
	// A sidebar too short to give the rows up scrolls it as before.
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 6})
	if got := side(); got[len(got)-1] != "sync failed" || got[len(got)-2] != "▌ H ∅" {
		t.Fatalf("short:\n%s", h.side())
	}
}

// A project's marks are three characters at most, so the sidebar says what
// they stand for on the entry being chosen.
func TestTheSidebarSaysWhatItsMarksMean(t *testing.T) {
	h := work(t)
	// Wide enough for the marks, every key and where a project is added,
	// which a narrower line leaves out.
	h.m.Update(tea.WindowSizeMsg{Width: 140, Height: 16})
	h.press("x", "tab", "j")
	if got := h.status(); got != "∅ nothing left to do · j k choose · Enter work in it · A I cc rename it · dd delete it · o in Projects adds one" {
		t.Fatalf("idle = %q", got)
	}
	h.press("j")
	if got := h.status(); got != "@ a deadline within a week · j k choose · Enter work in it · A I cc rename it · dd delete it · o in Projects adds one" {
		t.Fatalf("due = %q", got)
	}
	h.press("k", "k")
	if got := h.status(); got != "j k choose · Enter work in it · o in it adds a project" {
		t.Fatalf("Projects = %q", got)
	}
	h.clock = h.clock.AddDate(0, 0, 15)
	h.tick()
	h.press("k")
	if got := h.status(); got != "open and doing rows untouched for 14 days · j k choose · Enter work in it" {
		t.Fatalf("Stale = %q", got)
	}
}

// Ctrl+E and Ctrl+Y scroll a sidebar taller than its pane, taking the
// selection along only when it would leave the pane; zt zz zb place it.
func TestSidebarScrollsAndPlacesItsSelection(t *testing.T) {
	h := start(t).wide()
	h.press("o")
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N"} {
		h.press(`"`+name+`"`, "enter")
	}
	h.press("esc")
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 9})
	side := func() []string { return strings.Split(h.side(), "\n") }
	h.press("tab", "G", "k", "k", "k", "k")
	before := side()
	h.press("ctrl+e")
	got := side()
	if got[0] == before[0] || !strings.HasPrefix(got[0], "↑ ") {
		t.Fatalf("Ctrl+E did not scroll:\n%s\nthen\n%s", strings.Join(before, "\n"), h.side())
	}
	sel := h.header()
	h.press("ctrl+y")
	if got := side(); got[0] != before[0] || h.header() != sel {
		t.Fatalf("Ctrl+Y: header %q, want %q\n%s", h.header(), sel, h.side())
	}
	// Scrolled past it, the selection goes to the first destination shown.
	h.press("g", "g", "ctrl+e", "ctrl+e", "ctrl+e")
	if got := side(); h.header() == "Inbox" || !strings.HasPrefix(got[0], "↑ ") || !strings.HasPrefix(got[1], "▌ ") {
		t.Fatalf("Ctrl+E past the selection: header %q\n%s", h.header(), h.side())
	}
	h.press("G", "z", "t")
	if got := side(); !strings.HasPrefix(got[len(got)-1], "▌ N") {
		t.Fatalf("zt at the end, with nothing below:\n%s", h.side())
	}
	h.press("k", "k", "k", "k", "k", "k", "k", "k", "k", "z", "t")
	if got := side(); !strings.HasPrefix(got[1], "▌ E") || !strings.HasPrefix(got[0], "↑ ") {
		t.Fatalf("zt:\n%s", h.side())
	}
	h.press("z", "b")
	if got := side(); !strings.HasPrefix(got[len(got)-2], "▌ E") {
		t.Fatalf("zb:\n%s", h.side())
	}
	h.press("z", "z")
	if got := side(); !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "▌ E") }) {
		t.Fatalf("zz:\n%s", h.side())
	}
	// The list stays where it was put while j and k move inside it.
	h.press("z", "t", "j")
	if got := side(); !strings.HasPrefix(got[1], "E ") || !strings.HasPrefix(got[2], "▌ F") {
		t.Fatalf("j after zt:\n%s", h.side())
	}
}

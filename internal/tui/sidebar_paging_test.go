package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
	"testing"
	"time"
)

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

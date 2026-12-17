package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestAFilterCanBeSavedAndReopened(t *testing.T) {
	h := work(t)
	h.press(":", `"save bugs"`, "enter")
	if h.msg() != "filter an outline first (/), then save it" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("/", `"#bug -$done"`, "ctrl+t", "enter", ":", `"save open bugs"`, "enter")
	if h.msg() != "saved: /open bugs is in the sidebar, and F opens it by name" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("esc", "x", "F", `"/op"`)
	h.wantList([]string{"/open bugs", "/loops"}, "/open bugs")
	h.wantStatus("Filters › /op")
	h.press("enter")
	if h.header() != "Projects  · 2 to do  / #bug -$done  (flat)" {
		t.Fatalf("header = %q", h.header())
	}
	h.want(
		h.edge("▌ ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)

	// It outlives the session, and can be forgotten.
	again := reopen(t, h)
	again.press("F", `"/open"`, "enter")
	again.want(
		again.edge("▌ ○ Fix login !", "#bug · Alpha"),
		again.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	again.press(":", `"forget open bugs"`, "enter", "F", `"/open"`, "enter")
	if again.msg() != "nothing matches /open" {
		t.Fatalf("msg = %q", again.msg())
	}
}

func TestANewOutlineComesWithFiltersWorthKeeping(t *testing.T) {
	h := start(t)
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	h.wide()
	var names []string
	for _, f := range h.m.filters {
		if !f.Builtin {
			names = append(names, f.Name+"="+f.Query)
		}
	}
	if !slices.Equal(names, []string{"next=$next", "week=@week", "done=$done ~7d"}) || len(h.m.undo) != 1 {
		t.Fatalf("filters %q, %d undo steps", names, len(h.m.undo))
	}
	h.press("F", `"/next"`, "enter")
	if h.m.at.query != "$next" || !h.m.at.flat {
		t.Fatalf("opened %q", h.m.at.query)
	}
	// They are made with the tutorial and go with it.
	h.press("esc", "u")
	if n := len(h.m.filters) - len(builtins); n != 0 {
		t.Fatalf("undo kept %d filters", n)
	}
	// An outline that has saved a filter already is given none.
	h.m.filters = []savedFilter{{Name: "mine"}}
	h.m.undo = append(h.m.undo, nil)
	h.m.starterFilters()
	if len(h.m.filters) != 1 {
		t.Fatal("starters added beside a saved filter")
	}
}

func TestASavedDeadlineFilterReopensSorted(t *testing.T) {
	h := deadlines(t)
	h.press("/", `"@>fri"`, "ctrl+t", "enter", ":", `"save ahead"`, "enter", "esc")
	again := reopen(t, h)
	again.press("F", `"/ahead"`, "enter")
	if got := again.shown(); got != "Soon, Also fri, Week, Late" {
		t.Errorf("reopened = %q", got)
	}
}

func TestBuiltInFiltersAreAlwaysThere(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tWrite $doing\n\tLate @2026-11-01\n\tLater\n\tChase Ann $waiting")
	h.press("F", `"/suggest"`, "enter")
	// Soonest deadline first, as a flat filter that asks about deadlines.
	if got := h.shown(); got != "Late, Write" {
		t.Fatalf("/suggest = %q", got)
	}
	h.press("esc", "F", `"/slipping"`, "enter")
	if got := h.shown(); got != "Late" {
		t.Fatalf("/slipping = %q", got)
	}
	// A week on, the doing row has stalled; the waiting one not yet.
	h.clock = h.clock.AddDate(0, 0, 8)
	h.tick()
	h.press("esc", "F", `"/stuck"`, "enter")
	if got := h.shown(); got != "Write" {
		t.Fatalf("/stuck = %q", got)
	}
	// They are reached by name, not listed in the sidebar, and not forgotten.
	if strings.Contains(h.side(), "/suggest") {
		t.Fatalf("sidebar lists a built-in filter:\n%s", h.side())
	}
	h.press("esc", ":", `"forget stuck"`, "enter")
	h.wantStatus("/stuck is built in: :save stuck over it puts your own in its place")
	// Saved under its name, one becomes the user's and takes a place there.
	h.press("F", `"/stuck"`, "enter", ":", `"save stuck"`, "enter")
	if !strings.Contains(h.side(), "/stuck") {
		t.Fatalf("a saved built-in is not in the sidebar:\n%s", h.side())
	}
	h.press(":", `"forget stuck"`, "enter")
	h.wantStatus("forgot /stuck")
	h.press("F", `"/stuck"`, "enter")
	if h.m.at.query != "$doing -~7d | $waiting -~2w" {
		t.Fatalf("the built-in did not come back: %q", h.m.at.query)
	}
}

// /now is the work in hand: each doing row where it lives, with the steps
// still open under it, so the next one is read beside what it serves.
func TestNowShowsTheWorkInHandWithItsOpenSteps(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tDraft $doing\n\t\tOutline $done\n\t\tWrite intro\n\t\tSend $waiting\n\tLater\nBeta\n\tFix $doing")
	h.press("F", `"/now"`, "enter")
	if got := h.shown(); got != "Alpha, Draft, Write intro, Beta, Fix" {
		t.Fatalf("/now = %q", got)
	}
	if h.m.at.flat {
		t.Fatal("/now is flat; it is read in context")
	}
}

// Go to names places and rows; the filters are F's, so each list stays short.
func TestFiltersHaveAPickerOfTheirOwn(t *testing.T) {
	h := work(t)
	h.press("f", `"/sugg"`)
	h.wantStatus("Go to › /sugg   nothing matches")
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	h.press("esc", "F")
	h.wantList([]string{"/now", "/suggest", "/slipping", "/stuck", "/dodged", "/blocked", "/keystone", "/loops", "/unlocked", "/deliveries"}, "/now")
	h.wantStatus("Filters ›")
	h.press(`"now"`, "enter")
	if !strings.HasPrefix(h.header(), "Projects") {
		t.Fatalf("header = %q", h.header())
	}
	h.press("esc", "tab", "F", `"stuck"`, "enter")
	if !strings.HasPrefix(h.header(), "Projects") || !strings.Contains(h.header(), "$waiting -~2w") {
		t.Fatalf("from the sidebar: %q", h.header())
	}
}

// The logbook lists what was done, newest first, a day under each rule.
func TestTheLogbookReadsInDays(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x")
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("j", "x", "F", `"logbook"`, "enter")
	h.want(
		ruleNamed(h, "Today · 1 done"),
		h.edge("▌ ✓ Second", "Project"),
		ruleNamed(h, "Yesterday · 1 done"),
		h.edge("  ✓ First", "Project"),
	)
}

func TestRecentListsWhatIsLeftNewestFirst(t *testing.T) {
	h := work(t)
	h.clock = h.clock.Add(2 * 24 * time.Hour)
	h.press("x", "G", "o", `"Newest"`, "esc")
	// A ~ alone holds for every row and only orders the list.
	h.press("/", `"~"`)
	h.wantStatus("Filter › ~   7 matches · in context · newest change first")
	h.press("esc", "F", `"recent"`, "enter")
	h.want(
		ruleNamed(h, "Today"),
		h.edge("▌ ○ Newest", "Alpha"),
		ruleNamed(h, "Sun Nov 15"),
		h.edge("  ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Write docs", "@fri #docs · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
}

func TestSavedFiltersFollowTheListsInTheSidebar(t *testing.T) {
	h := work(t)
	h.press("/", `"#bug"`, "enter")
	h.command("save bugs")
	if !strings.Contains(h.side(), "Today\n/bugs\n") {
		t.Fatalf("sidebar:\n%s", h.side())
	}
	h.press("esc", "tab", "g", "g", "j", "j", "enter")
	if h.m.at.query != "#bug" || h.m.sideFocus {
		t.Fatalf("the sidebar opened %+v", h.m.at)
	}
	h.press("ctrl+o")
	if h.m.at.query != "" {
		t.Fatal("Ctrl+O did not come back from the filter")
	}
	h.command("forget bugs")
	if strings.Contains(h.side(), "/bugs") {
		t.Fatalf("sidebar kept a forgotten filter:\n%s", h.side())
	}
	h.press("u")
	if !strings.Contains(h.side(), "/bugs") {
		t.Fatalf("undo did not bring the filter back:\n%s", h.side())
	}
}

func TestSmallFindsWhatCanBeStartedCold(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	h.pasteText(strings.Join([]string{
		"Project",
		"\tBig $open #est=2h",
		"\tFive $open #est=5m",
		"\tQuarter $open #est=15m",
		"\tTwenty $open #est=20m",
		"\tCall back $open #quick",
		"\tNot yet $open #quick @@+3d",
		"\tFinished $done #est=5m",
		"\tAsked $waiting #quick",
	}, "\n"))
	h.press("F", `"small"`, "enter")
	h.want(
		h.edge("▌ ○ Five", "#est=5m · Project"),
		h.edge("  ○ Quarter", "#est=15m · Project"),
		h.edge("  ○ Call back", "#quick · Project"),
	)
}

// Every row in /slipping says something of its own under the cursor, so the
// way to set the list down is said once, on arriving, and is the ordinary
// keys.
func TestSlippingNamesTheWayToSetItDown(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tLate @2026-11-12\n\tLater")
	h.press("F", `"/slipping"`, "enter")
	if got := h.msg(); got != ":all, then 7 Ctrl+A puts each day here off a week · . again · u brings them back" {
		t.Fatalf("msg = %q", got)
	}
	h.press(":", `"all"`, "enter", "7", "ctrl+a")
	h.press("esc", "F", `"/slipping"`, "enter")
	if got := h.rows(); strings.Contains(got, "Late") {
		t.Fatalf("a deadline put off a week still slips:\n%s", got)
	}
	// With nothing slipping there is nothing to set down.
	if got := h.msg(); strings.Contains(got, "Ctrl+A") {
		t.Fatalf("an empty /slipping said %q", got)
	}
}

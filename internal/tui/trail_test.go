package tui

import (
	"strings"
	"testing"
)

func TestGSemicolonWalksBackThroughChanges(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x", "j", "!")
	// The change the cursor is on is passed over.
	h.press("g", ";")
	if h.on() != "First" || h.status() != "change 4 of 5" {
		t.Fatalf("g; on %q, %q", h.on(), h.status())
	}
	h.press("2", "g", ";")
	if h.on() != "First" || h.status() != "change 2 of 5" {
		t.Fatalf("2g; on %q, %q", h.on(), h.status())
	}
	h.press("g", ",")
	if h.on() != "Second" || h.status() != "change 3 of 5" {
		t.Fatalf("g, on %q, %q", h.on(), h.status())
	}
	h.press("9", "g", ",")
	if h.on() != "Second" || h.status() != "change 5 of 5" {
		t.Fatalf("9g, on %q, %q", h.on(), h.status())
	}
	h.press("g", ",")
	if h.status() != "at the newest change" {
		t.Fatalf("g, at the end: %q", h.status())
	}

	// A change in another place opens it there, as a jump.
	h.press("f", `"Projects"`, "enter", "gg", "O", `"Other"`, "enter", "tab", `"Elsewhere"`, "esc")
	h.press("G", "H", "enter")
	if h.header() != "Project  · 1 to do" {
		t.Fatalf("zoomed into %q", h.header())
	}
	h.press("g", ";")
	if h.on() != "Elsewhere" {
		t.Fatalf("g; across places on %q", h.on())
	}
	h.press("ctrl+o")
	if h.header() != "Project  · 1 to do" {
		t.Fatalf("Ctrl+O came back to %q", h.header())
	}

	// A deleted row stands for its nearest live ancestor.
	h.press("g", ";")
	if h.on() != "Other" {
		t.Fatalf("g; again on %q", h.on())
	}
	h.press("j", "d", "d", "ctrl+o", "g", ";")
	if h.on() != "Other" {
		t.Fatalf("g; to a deleted row on %q", h.on())
	}
}

func TestGSemicolonWithNothingChanged(t *testing.T) {
	h := start(t)
	h.press("g", ";")
	h.wantStatus("no change made yet this session")
}

func TestGoToReachesAnyRow(t *testing.T) {
	h := places(t)
	h.press("f", `"milk"`)
	h.wantList([]string{"Buy milk (Alpha › Heading)", "Sell milk (Alpha › Heading)"}, "Buy milk (Alpha › Heading)")
	h.press("enter")
	h.want("▌ ○ Buy milk", "  ○ Sell milk")
	if h.header() != "Alpha › Heading  · 2 to do" || h.m.sel.kind != kindProject {
		t.Fatalf("the row did not open inside its project: %q", h.header())
	}
	h.press("esc")
	if h.header() != "Alpha  · 3 to do" {
		t.Fatalf("Esc backed out to %q", h.header())
	}
	h.press("ctrl+o")
	if h.header() != "Projects  · 4 to do" {
		t.Fatalf("Ctrl+O returned to %q", h.header())
	}
	// Places come before rows that match as well, and Down walks on.
	h.press("f", `"b"`)
	h.wantList([]string{"Beta", "Buy milk (Alpha › Heading)", "Buy bread (Beta)", "Inbox"}, "Beta")
	h.press("down", "down", "enter")
	h.want("▌ ○ Buy bread")
	if h.header() != "Beta  · 1 to do" {
		t.Fatalf("header = %q", h.header())
	}
	// A row must hold what is typed; a place may answer to its letters.
	h.press("f", `"bmk"`)
	if !strings.Contains(h.bottom(), "nothing matches") {
		t.Fatalf("letters in order offered a row: %q", h.bottom())
	}
	h.press("esc", "f", `"alp"`, "enter")
	if h.header() != "Alpha  · 3 to do" {
		t.Fatalf("header = %q", h.header())
	}
	// A closed row is shown even while closed rows are hidden.
	h.press("G", "x")
	h.command("closed")
	h.press("f", `"beta"`, "enter", "f", `"call"`, "enter")
	h.want("  ▾ Heading: ───── 0/2", "    ○ Buy milk", "    ○ Sell milk", "▌ ✓ Call Ann")
	// The move picker still offers only places.
	h.press("m", `"milk"`)
	if !strings.Contains(h.bottom(), "nothing matches") {
		t.Fatalf("move offers = %q", h.bottom())
	}
}

func TestAPlaceRemembersItsCursor(t *testing.T) {
	h := work(t)
	h.press("f", `"alp"`, "enter", "j", "j")
	h.want(
		"  ○ Fix login ! #bug",
		"  ○ Write docs @fri #docs",
		"▌ ○ Refactor auth #bug",
	)
	h.press("f", `"proj"`, "enter", "f", `"alp"`, "enter")
	h.want(
		"  ○ Fix login ! #bug",
		"  ○ Write docs @fri #docs",
		"▌ ○ Refactor auth #bug",
	)
	// Projects remembers its own.
	h.press("f", `"proj"`, "enter")
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestCtrlOGoesBackAlongTheTrailOfJumps(t *testing.T) {
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Alpha\n\tFirst\n\tSecond\nBeta\n\tOther\n\tLast")
		return h
	}
	t.Run("alternates with each cursor and sidebar entry", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"alpha"`, "enter", "j")
		alpha, alphaSide := h.rows(), h.m.sel
		h.press("f", `"beta"`, "enter", "j")
		beta, betaSide := h.rows(), h.m.sel
		// The picker repeats no key: back is Ctrl+O alone (rule 3).
		h.press("f")
		if strings.Contains(h.above(), " back ") {
			t.Fatalf("the picker offers back:\n%s", h.above())
		}
		h.press("esc", "ctrl+o")
		if h.header() != "Alpha  · 2 to do" || h.rows() != alpha || !h.m.sel.same(alphaSide) {
			t.Fatalf("first return = %q\n%s", h.header(), h.rows())
		}
		h.press("ctrl+i")
		if h.header() != "Beta  · 2 to do" || h.rows() != beta || !h.m.sel.same(betaSide) {
			t.Fatalf("second return = %q\n%s", h.header(), h.rows())
		}
		h.press("ctrl+i")
		if h.header() != "Beta  · 2 to do" || h.msg() != "no newer place: Ctrl+O goes back" {
			t.Fatalf("past the newest = %q, %q", h.header(), h.status())
		}
	})

	t.Run("zoom and reach return to the held list", func(t *testing.T) {
		h := two(t)
		h.press("G", "t", "k", "t", "f", `"today"`, "enter", "j", "t")
		h.want(h.edge("  ◔ Two", "Alpha"), h.edge("▌ ○ One", "@tomorrow · Alpha"))
		h.press("h", "enter", "o", `"Detail"`, "esc")
		zoomed, heading, side := h.rows(), h.header(), h.m.sel
		h.press("f", `"beta"`, "enter", "ctrl+o")
		if h.header() != heading || h.rows() != zoomed || !h.m.sel.same(side) {
			t.Fatalf("zoom return = %q\n%s", h.header(), h.rows())
		}
		h.press("esc", "esc")
		// Unpicked One stays in the held list and now has a child.
		h.want(h.edge("  ◔ Two", "Alpha"), h.edge("▌ ○ One", "@tomorrow +1 · Alpha"))
		if h.header() != "Today  · 1 waiting · next due tomorrow" {
			t.Fatalf("Esc lost the held list or its cursor: %q\n%s", h.header(), h.rows())
		}
		h.press("ctrl+i")
		if h.header() != "Beta" {
			t.Fatalf("Esc replaced the jump: %q", h.header())
		}
	})

	t.Run("filters sharing a root retain separate hits and cursors", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"alpha"`, "enter", "/", `"First|Second"`, "ctrl+t", "enter", "j")
		h.command("save pair")
		pair, heading := h.rows(), h.header()
		h.press("f", `"alpha"`, "enter", "/", `"First"`, "ctrl+t", "enter")
		first, firstHeading := h.rows(), h.header()
		h.press("ctrl+o")
		if h.rows() != pair || h.header() != heading {
			t.Fatalf("first filter = %q\n%s", h.header(), h.rows())
		}
		h.press("ctrl+i")
		if h.rows() != first || h.header() != firstHeading {
			t.Fatalf("second filter = %q\n%s", h.header(), h.rows())
		}
		// Saved filters also leave a restorable place and sidebar entry.
		h.press("F", `"/pair"`, "enter", "j")
		side := h.m.sel
		h.press("f", `"beta"`, "enter", "ctrl+o")
		if h.rows() != pair || h.header() != heading || !h.m.sel.same(side) {
			t.Fatalf("saved filter return = %q\n%s", h.header(), h.rows())
		}
	})

	t.Run("held filter matches survive edits and jumping away", func(t *testing.T) {
		h := work(t)
		h.press("/", `"#bug"`, "ctrl+t", "enter", "j", "-", `"#bug"`, "enter")
		before, heading := h.rows(), h.header()
		h.press("f", `"beta"`, "enter", "ctrl+o")
		if h.rows() != before || h.header() != heading {
			t.Fatalf("return recomputed held matches: %q\n%s", h.header(), h.rows())
		}
	})

	t.Run("closed rows kept by a reach survive a jump", func(t *testing.T) {
		h := two(t)
		h.press("G", "x")
		h.command("closed")
		h.press("/", `"$done"`, "ctrl+t", "enter", "h")
		before := h.rows()
		h.press("f", `"beta"`, "enter", "ctrl+o")
		if h.rows() != before {
			t.Fatalf("return hid the closed arrival: %s", h.rows())
		}
		h.press("esc")
		h.want(h.edge("▌ ✓ Two", "Alpha"))
	})

	for _, exit := range []string{"tab", "enter", "esc", "l", "right", "picker"} {
		t.Run("sidebar walk exits with "+exit, func(t *testing.T) {
			h := fixture(t)
			h.press("f", `"alpha"`, "enter", "j")
			before, side := h.rows(), h.m.sel
			h.press("tab", "k", "k", "k") // Projects, Today, Inbox.
			// Canceling a picker keeps the sidebar visit in progress.
			h.press("f", `"beta"`, "esc")
			if exit == "picker" {
				h.press("f", `"beta"`, "enter")
			} else {
				h.press(exit)
			}
			destination := h.header()
			h.press("ctrl+o")
			if h.header() != "Alpha  · 2 to do" || h.rows() != before || !h.m.sel.same(side) {
				t.Fatalf("sidebar origin = %q\n%s", h.header(), h.rows())
			}
			h.press("ctrl+i")
			if h.header() != destination {
				t.Fatalf("sidebar destination = %q, want %q", h.header(), destination)
			}
		})
	}

	t.Run("sidebar returning to its origin does not replace back", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"beta"`, "enter", "f", `"alpha"`, "enter")
		h.press("tab", "k", "j", "enter", "tab", "esc", "ctrl+o")
		if h.header() != "Beta  · 2 to do" {
			t.Fatalf("unchanged sidebar visit replaced back: %q", h.header())
		}
	})

	t.Run("zooming is no jump, and the trail lasts for the session", func(t *testing.T) {
		h := fixture(t)
		h.press("enter", "esc", "tab", "esc", "ctrl+o")
		if h.header() != "Projects  · 4 to do" || !strings.HasPrefix(h.status(), "no older place") {
			t.Fatalf("non-jumps left a trail: %q, %q", h.header(), h.status())
		}
		h.press("f", "enter")
		if h.header() != "Inbox" {
			t.Fatalf("blank jump = %q", h.header())
		}
		h.press("ctrl+o")
		if h.header() != "Projects  · 4 to do" {
			t.Fatalf("rootless return = %q", h.header())
		}
		h = open(t, h.path).wide()
		h.press("ctrl+o")
		if !strings.HasPrefix(h.status(), "no older place") {
			t.Fatalf("the trail persisted across launches: %q", h.status())
		}
	})

	t.Run("a count walks that far and a new jump drops what was newer", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"alpha"`, "enter", "f", `"beta"`, "enter", "f", `"inbox"`, "enter", "3", "ctrl+o")
		if h.header() != "Projects  · 4 to do" {
			t.Fatalf("3 Ctrl+O = %q", h.header())
		}
		h.press("2", "ctrl+i")
		if h.header() != "Beta  · 2 to do" {
			t.Fatalf("2 Ctrl+I = %q", h.header())
		}
		h.press("f", `"alpha"`, "enter", "ctrl+i")
		if h.header() != "Alpha  · 2 to do" || h.msg() != "no newer place: Ctrl+O goes back" {
			t.Fatalf("a jump kept newer places: %q, %q", h.header(), h.status())
		}
		h.press("ctrl+o")
		if h.header() != "Beta  · 2 to do" {
			t.Fatalf("back after a new jump = %q", h.header())
		}
	})

	for _, target := range []string{"alpha", "heading"} {
		t.Run("deleted root or ancestor is passed over/"+target, func(t *testing.T) {
			h := start(t).wide()
			h.pasteText("Alpha\n\tHeading:\n\t\tTask\nBeta")
			h.press("f", `"`+target+`"`, "enter", "f", `"projects"`, "enter", "g", "g", "d", "d", "ctrl+o")
			if h.header() != "Projects" || h.status() != "" {
				t.Fatalf("deleted place taken: %q, %q", h.header(), h.status())
			}
			h.press("ctrl+o")
			if !strings.HasPrefix(h.status(), "no older place") {
				t.Fatalf("past the oldest = %q", h.status())
			}
		})
	}
}

func TestGfGoesToTheRowsProject(t *testing.T) {
	// Deep is picked and lives under TUI:, which is folded.
	deep := func(t *testing.T) *harness {
		h := two(t)
		h.press("G", "o", `"TUI:"`, "enter", "tab", `"Deep @tom"`, "esc", "t", "k", "h")
		h.want("  · Beta", "  ▾ Alpha", "    ○ One @tomorrow", "    ◔ Two", "▌   ▸ TUI: ───── 0/1")
		return h
	}
	project := []string{"  ○ One @tomorrow", "  ◔ Two", "  ▾ TUI: ───── 0/1", "▌   ○ Deep ★ @tomorrow"}

	t.Run("from Today, as a jump", func(t *testing.T) {
		h := deep(t)
		h.press("f", `"today"`, "enter")
		before := h.rows()
		h.press("g", "f")
		if h.header() != "Alpha  · 3 to do" {
			t.Fatalf("header = %q", h.header())
		}
		h.want(project...)
		if !strings.Contains(h.side(), "▌ Alpha") {
			t.Fatalf("sidebar is not on Alpha:\n%s", h.side())
		}
		h.press("g", "f")
		h.wantStatus("already in Alpha")
		h.press("ctrl+o")
		if !strings.HasPrefix(h.header(), "Today  · 1 ready · next due tomorrow") || h.rows() != before {
			t.Fatalf("back = %q\n%s", h.header(), h.rows())
		}
	})

	t.Run("from a heading, widening to the project", func(t *testing.T) {
		h := deep(t)
		h.press("l", "enter", "j", "g", "f")
		h.want(project...)
	})

	t.Run("a closed row stays shown", func(t *testing.T) {
		h := deep(t)
		h.press("l", "j", "x")
		h.command("closed")
		h.press("/", `"deep"`, "ctrl+t", "enter", "g", "f")
		h.want("  ○ One @tomorrow", "  ◔ Two", "  ▾ TUI: ━━━━━ 1/1", "▌   ✓ Deep ★ @tomorrow")
	})

	t.Run("a project row says so", func(t *testing.T) {
		h := deep(t)
		h.press("k", "k", "k", "g", "f")
		h.wantStatus("Alpha is a project: gf goes from a row inside one")
	})

	t.Run("one row at a time", func(t *testing.T) {
		h := deep(t)
		h.press("k", "v", "v", "g", "f")
		if !strings.Contains(h.status(), "one row") {
			t.Fatalf("selection was not refused: %q", h.status())
		}
	})
}

func TestARowReachedFromAfarIsShownMidPane(t *testing.T) {
	h := countOutline(t, 40)
	at := func() int {
		for i, l := range strings.Split(h.rows(), "\n") {
			if strings.HasPrefix(l, "▌") {
				return i
			}
		}
		return -1
	}
	// Ten rows fit. A motion scrolls no further than it must.
	h.press("2", "5", "j")
	if at() != 9 {
		t.Fatalf("25j drew the cursor on line %d", at())
	}
	h.press("g", "g", "/", `"Task 30"`, "enter", "esc")
	if h.on() != "Task 30" || at() != 4 {
		t.Fatalf("dropping the filter drew %q on line %d", h.on(), at())
	}
	h.press("g", "g", "n")
	if h.on() != "Task 30" || at() != 4 {
		t.Fatalf("n drew %q on line %d", h.on(), at())
	}
	// A row already on screen is not scrolled.
	h.press("/", `"30|31"`, "enter", "esc", "n")
	if h.on() != "Task 31" || at() != 5 {
		t.Fatalf("n to the next row drew %q on line %d", h.on(), at())
	}
	// A jump, and the trail back, land the same way.
	h.press("f", `"Task 12"`, "enter")
	if h.on() != "Task 12" || at() != 4 {
		t.Fatalf("f drew %q on line %d", h.on(), at())
	}
	h.press("ctrl+o")
	if h.on() != "Task 31" || at() != 4 {
		t.Fatalf("ctrl+o drew %q on line %d", h.on(), at())
	}
	// Near an end there is no gap to leave.
	h.press("f", `"Task 39"`, "enter")
	if h.on() != "Task 39" || at() != 9 {
		t.Fatalf("the last row drew on line %d", at())
	}
}

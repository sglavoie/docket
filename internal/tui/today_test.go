package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
)

func TestTodayNamesTheUsualDay(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Pick 1 $open\nPick 2 $open\nPick 3 $open\nPick 4 $open\nPick 5 $open")
	// Four days in the 28 before today did anything; a day before them
	// is out of the reckoning, so nothing is said yet.
	h.doneOn(29, 5)
	h.doneOn(1, 2)
	h.doneOn(2, 2)
	h.doneOn(3, 4)
	h.doneOn(4, 4)
	h.press("gg", "t", "j", "t", "f", `"Today"`, "enter")
	if got := h.header(); got != "Today  · 2 ready · 2 unsized" {
		t.Fatalf("too little history: %q", got)
	}
	// A fifth day: the median of 1, 2, 2, 4, 4.
	h.press("f", `"Projects"`, "enter")
	h.doneOn(28, 1)
	h.press("f", `"Today"`, "enter")
	if got := h.header(); got != "Today  · 2 ready · 2 unsized · usually 2 a day · 7d   ██▄▄" {
		t.Fatalf("five days: %q", got)
	}
	if raw := h.raw(); !strings.Contains(raw, darkPalette.dim+"usually 2 a day") {
		t.Fatalf("a day within the usual is not dim:\n%q", raw)
	}
	// When the day is busy, the workload cue remains secondary.
	h.press("f", `"Projects"`, "enter", "gg", "j", "j", "j", "t", "j", "t", "j", "t", "f", `"Today"`, "enter")
	if got := h.header(); got != "Today  · 5 ready · 5 unsized · usually 2 a day · 7d   ██▄▄" {
		t.Fatalf("over: %q", got)
	}
	if raw := h.raw(); !strings.Contains(raw, darkPalette.dim+"usually 2 a day") {
		t.Fatalf("a day over the usual is not dim:\n%q", raw)
	}
	// Closing picks brings it back under.
	h.press("gg", "x", "j", "x", "j", "x")
	if got := h.header(); got != "Today  · 2 ready · 3 done · 2 unsized · usually 2 a day · 7d   ██▄▄▆" {
		t.Fatalf("under again: %q", got)
	}
	if raw := h.raw(); !strings.Contains(raw, darkPalette.dim+"usually 2 a day") {
		t.Fatalf("a day back under the usual is not dim:\n%q", raw)
	}
	// The day turning reads today's three in, and the oldest day out.
	h.clock = h.clock.AddDate(0, 0, 1)
	h.tick()
	h.press("f", `"Today"`, "enter")
	if got := h.header(); got != "Today  · 2 ready · 2 unsized · usually 3 a day · 7d  ██▄▄▆" {
		t.Fatalf("the next day: %q", got)
	}
}

func TestTodayKeepsTheMostUrgentCueAtNarrowWidths(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Docket\n\tPaper @wed #est=1h\n\tRead $open")
	for day := 1; day <= 5; day++ {
		h.doneOn(day, 1)
	}
	h.press("f", `"Docket"`, "enter", "gg", "t", "j", "t", "f", `"Today"`, "enter")
	h.m.Update(tea.WindowSizeMsg{Width: 34, Height: 12})
	if got := h.header(); got != "Today  · 2 ready · next due Wed" {
		t.Fatalf("upcoming deadline header = %q", got)
	}
	h.press("gg", "@", `"today"`, "enter")
	if got := h.header(); got != "Today  · 2 ready · next due today" {
		t.Fatalf("urgent header = %q", got)
	}
	h.press("@", `"2020-01-01"`, "enter")
	if got := h.header(); !strings.HasPrefix(got, "Today  · 2 ready · 1 overdue") ||
		!strings.Contains(h.raw(), darkPalette.alert+"1 overdue") {
		t.Fatalf("overdue header = %q", got)
	}
}

func TestCarriedPickNamesASmallerStep(t *testing.T) {
	h := start(t).wide()
	day := h.clock
	h.clock = day.AddDate(0, 0, -3)
	h.press("o", `"Project"`, "enter", "tab", `"Big"`, "enter", `"Split"`, "enter", "tab", `"A step $open"`, "esc")
	h.press("gg", "j", "t", "j", "t")
	// Picked today, it says nothing.
	h.press("f", `"Today"`, "enter", "gg")
	if h.on() != "Big" || h.status() != "" {
		t.Fatalf("a pick made today, %q, said %q", h.on(), h.status())
	}
	// Carried one day, it names a smaller first step.
	h.clock = day.AddDate(0, 0, -2)
	h.tick()
	h.press("f", `"Today"`, "enter", "gg")
	h.wantStatus("picked yesterday: Enter, then o writes a smaller first step")
	// Three days, it names a smaller first step.
	h.clock = day
	h.tick()
	h.press("f", `"Today"`, "enter", "gg")
	h.wantStatus("picked 3 days ago: Enter, then o writes a smaller first step")
	// A pick with a task under it has its first step.
	h.press("j")
	if h.on() != "Split" || h.status() != "" {
		t.Fatalf("a pick with a task under it, %q, said %q", h.on(), h.status())
	}
	// Out of Today, it says nothing.
	h.press("f", `"Projects"`, "enter", "gg", "j")
	if h.on() != "Big" || h.status() != "" {
		t.Fatalf("the outline's %q said %q", h.on(), h.status())
	}
	// Where its work was left off is said first.
	h.press("R", `"Next: call them"`, "enter", "f", `"Today"`, "enter", "gg")
	h.wantStatus("left off: Next: call them · picked 3 days ago: Enter, then o writes a smaller first step")
}

func TestTaskTooBigNamesASmallerStep(t *testing.T) {
	h := project(t).wide()
	h.press("A", `" #est=4h"`, "esc", "k", "A", `" #est=2h"`, "esc", "j")
	// Neither picked nor in hand, it says nothing.
	h.wantStatus("")
	h.press("t", "k", "t", "j", "k", "j")
	h.wantStatus("est 4h and no step under it: Enter, then o writes a smaller first step")
	// Two hours is a block.
	h.press("k")
	h.wantStatus("")
	// A row in hand is told the same, picked or not.
	h.press("j", "t", "$", `"doing"`, "enter", "k", "j")
	h.wantStatus("est 4h and no step under it: Enter, then o writes a smaller first step")
	// With a task under it, it has its first step.
	h.press("o", "tab", `"A step"`, "esc", "k")
	h.wantStatus("")
}

func TestTodayCountsItsUnsizedPicks(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Third #est=1h"`, "enter", `"Fourth"`, "enter", "tab", `"A step"`, "esc")
	h.press("gg", "j", "V", "G", "t", "f", `"Today"`, "enter")
	// First and Second have neither an estimate nor a step; the step has none.
	if got := h.header(); got != "Today  · 5 ready · 1h · 3 unsized" {
		t.Fatalf("header = %q", got)
	}
	// A closed pick is not counted, and an estimate sizes one.
	h.press("gg", "x", "j", "#", `"est=30m"`, "enter")
	if got := h.header(); got != "Today  · 4 ready · 1 done · 1h30m · 1 unsized" {
		t.Fatalf("header = %q", got)
	}
}

func TestTodayCompletionOffersTheNextReadyPickInHeldOrder(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Docket\n\tEarlier\n\tDraft $doing\n\tAwaiting $waiting\n\tLater @@+2d\n\tFollow\n\tLast")
	h.press("f", `"docket"`, "enter", "gg", "6", "t", "f", `"today"`, "enter", "G", "K", "gg", "j")
	order, draft := slices.Clone(h.m.at.rows), h.m.current()

	h.press("x")
	if got := h.status(); !strings.HasPrefix(got, "Done · 5 left · Next › Last") {
		t.Fatalf("status = %q", got)
	}
	if h.m.current() != draft || !slices.Equal(h.m.at.rows, order) {
		t.Fatalf("finishing moved the cursor or a row: %q", h.rows())
	}
	h.press("j")
	if got := h.rowLine("Last"); !strings.Contains(got, "›○ Next · Last · Docket") || h.on() != "Awaiting" {
		t.Fatalf("cursor movement lost the cue or moved to the wrong row: %q", h.rows())
	}
	h.m.Update(tea.WindowSizeMsg{Width: 16, Height: 24})
	if got := h.rowLine("Last"); !strings.Contains(got, "›○ Last") {
		t.Fatalf("narrow row lost its leading marker: %q", got)
	}
	h.wide()
	h.press("u")
	if h.m.current() != draft || h.m.tree.Row(draft).Fields[sigil.FieldState] != sigil.Doing {
		t.Fatalf("undo failed to restore the focused task: %q", h.rows())
	}
	if strings.Contains(h.rows(), "›○") {
		t.Fatalf("undo kept the cue: %q", h.rows())
	}

	h.press("G", "x")
	if got := h.status(); !strings.HasPrefix(got, "Done · 5 left · Next › Earlier") {
		t.Fatalf("wrapped status = %q", got)
	}
	h.press("gg", "t")
	if strings.Contains(h.rows(), "›○") {
		t.Fatalf("unpicked row kept the cue: %q", h.rows())
	}
}

func TestTodayCountsReadyPicksApartFromBlockedAndDeferredPicks(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Docket\n\tDraft $doing\n\tSend\n\tAwaiting $waiting\n\tLater @@+2d\n\tCheck")
	h.press("f", `"Docket"`, "enter", "gg", "j", "L", `"Check"`, "enter", "gg", "4", "t", "f", `"Today"`, "enter")
	if got := h.header(); !strings.HasPrefix(got, "Today  · 1 ready · 1 waiting · 2 on hold") {
		t.Fatalf("mixed picks: %q", got)
	}
	h.press("f", `"Check"`, "enter", "x", "f", `"Today"`, "enter")
	if got := h.header(); !strings.HasPrefix(got, "Today  · 2 ready · 1 waiting · 1 on hold") {
		t.Fatalf("after the dependency is done: %q", got)
	}
	h.clock = h.clock.AddDate(0, 0, 2)
	h.tick()
	if got := h.header(); !strings.HasPrefix(got, "Today  · 3 ready · 1 waiting") || strings.Contains(got, "on hold") {
		t.Fatalf("after the deferred pick can start: %q", got)
	}
}

func TestReadinessFollowsACompletedPrerequisiteAndUndo(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Release\n\tInstall the build @today\n\tBuild the release\n\tChase sign-off $waiting *3d @@today\n\tDeferred @@+2d\n\tParked $parked\n\t\tUnder parked\nClosed $done\n\tUnder closed")
	h.press("f", `"Release"`, "enter", "gg", "L", `"Build the release"`, "enter", "t", "j", "j", "j", "t")
	h.press("f", `"Today"`, "enter")

	wantList := func(query string, titles ...string) {
		t.Helper()
		var got []string
		for _, line := range List(h.m.tree, h.st, query, h.now) {
			fields, _, _ := strings.Cut(line, "\t")
			got = append(got, sigil.Parse(fields, false, h.m.today()).Text)
		}
		if !slices.Equal(got, titles) {
			t.Fatalf("ls %q = %q, want %q", query, got, titles)
		}
	}
	const planFilter = "$today -$missed $ready|done"
	wantList("$ready", "Build the release")
	wantList("$next", "Build the release")
	wantList("$first", "Build the release")
	wantList("$today $open", "Install the build", "Deferred")
	wantList("$today $waiting", "Chase sign-off")
	wantList(planFilter)
	wantList("@today", "Install the build")
	// The build waits on nothing, but the install due today waits on it, so
	// it borrows that deadline and leads.
	if got := plainKeys(h.m.startHere(false)); got != "start here: Build the release, due today via Install the build" {
		t.Fatalf("start before completion = %q", got)
	}

	h.press("f", `"Build the release"`, "enter", "x")
	wantList("$next", "Install the build")
	wantList("$first", "Install the build")
	wantList(planFilter, "Install the build")
	if got := plainKeys(h.m.startHere(false)); !strings.HasPrefix(got, "start here: Install the build, due ") {
		t.Fatalf("start after completion = %q", got)
	}
	h.press("u")
	wantList("$next", "Build the release")
	wantList(planFilter)
	h.press("f", `"Deferred"`, "enter", "t", "f", `"Install the build"`, "enter", "t")
	wantList("$today", "Chase sign-off")
	wantList(planFilter)
}

func TestTodayDistinguishesWaitingPicksFromWorkLeft(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Docket\n\tSend the draft\n\tGet sign-off $waiting #est=1h\n\tHear back $waiting\n\tExtra pick")
	h.press("f", `"docket"`, "enter", "gg", "4", "t", "f", `"today"`, "enter")
	h.press("G", "t", "gg") // an unpicked row stays on screen
	if got := h.header(); !strings.HasPrefix(got, "Today  · 1 ready · 2 waiting") {
		t.Fatalf("header with work left = %q", got)
	}
	h.press("x")
	h.wantStatus("Done · Only waiting picks left")
	if got := h.header(); got != "Today  · 2 waiting · 1 done" {
		t.Fatalf("waiting-only header = %q", got)
	}
	if strings.Contains(h.rows(), "›○") || !strings.Contains(h.rows(), "Extra pick") {
		t.Fatalf("waiting changed the held list or invented a next pick: %q", h.rows())
	}
}

func TestClosingTheLastPickSaysTheDayIsDone(t *testing.T) {
	h := two(t)
	h.press("j", "j", "t", "j", "t")
	// Closing a pick with another still open says what the day has done.
	h.press("x")
	if h.status() != "1 done today" {
		t.Fatalf("status = %q", h.status())
	}
	// Closing the last one marks the end of the day, once.
	h.press("k", "x")
	if h.status() != "today is done: every pick is closed · 2 done today" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("j")
	if h.status() != "" {
		t.Fatalf("status = %q", h.status())
	}
	// An undo says what it took back, and its redo what it made again.
	h.press("u")
	if strings.HasPrefix(h.status(), "today is done") || strings.Contains(h.status(), "done today") {
		t.Fatal("an undo said the day was done")
	}
	h.press("ctrl+r")
	if strings.HasPrefix(h.status(), "today is done") || strings.Contains(h.status(), "done today") {
		t.Fatal("a redo said the day was done")
	}
	// Reopening and closing again ends the day again.
	h.press("g", "g", "j", "j", "x", "x")
	if h.status() != "today is done: every pick is closed · 2 done today" {
		t.Fatalf("status = %q", h.status())
	}
}

func TestClosingRowsSaysWhatTheDayHasDone(t *testing.T) {
	h := project(t)
	h.press("x")
	h.wantStatus("1 done today")
	h.press("k", "x")
	h.wantStatus("2 done today")
	// Reopening finishes nothing, and says nothing of it.
	h.press("x")
	if got := h.status(); strings.Contains(got, "done today") {
		t.Fatalf("reopening said %q", got)
	}
}

func TestCaptureFromTodayPicksTheRowForTheDay(t *testing.T) {
	h := project(t).wide()
	h.press("t", "f", `"Today"`, "enter")
	h.press("a", `"Buy milk"`)
	if got := h.bottom(); !strings.Contains(got, "files in Inbox · picked for Today") {
		t.Fatalf("capture line = %q", got)
	}
	h.press("enter")
	if got := h.bottom(); !strings.Contains(got, "added to Inbox · picked for Today") {
		t.Fatalf("after enter = %q", got)
	}
	h.press("esc")
	if got := h.shown(); got != "Second, Buy milk" {
		t.Fatalf("Today = %q", got)
	}
	if got := h.field("Buy milk", "today"); got != "2026-11-15" {
		t.Fatalf("today = %q", got)
	}
	// Elsewhere, capture picks nothing.
	h.press("f", `"Project"`, "enter", "a", `"Call Bob"`, "enter", "esc")
	if got := h.field("Call Bob", "today"); got != "" {
		t.Fatalf("captured outside Today, today = %q", got)
	}
}

func TestAFinishedDayIsSaidInTheAccent(t *testing.T) {
	h := project(t).wide()
	h.press("gg", "j", "t", "f", `"Today"`, "enter")
	h.press("x")
	if got := h.header(); got != "Today  · all 1 done" {
		t.Fatalf("header = %q", got)
	}
	if raw := h.raw(); !strings.Contains(raw, darkPalette.accent+"all 1 done") {
		t.Fatalf("a finished day is not in the accent:\n%q", raw)
	}
	h.press("x")
	if raw := h.raw(); strings.Contains(raw, darkPalette.accent+"1 left") {
		t.Fatalf("a day still to do is in the accent:\n%q", raw)
	}
}

func TestTodayKeepsDeadlineAndProjectAheadOfTagsAtAnyWidth(t *testing.T) {
	h := start(t)
	h.pasteText("Docket\n\tDraft notes #writing\n\tSend installer @tom #est=15m #release")
	h.press("f", `"docket"`, "enter", "gg", "2", "t", "f", `"today"`, "enter")
	h.m.Update(tea.WindowSizeMsg{Width: 57, Height: 16})
	h.want("▌ ○ Draft notes · Docket #writing", "  ○ Send installer @tomorrow · Docket")

	h.press("j")
	if got := h.rowLine("Send installer"); !strings.HasPrefix(got, "▌ ○ Send installer @tomorrow · Docket #est=15m") {
		t.Fatalf("focused row = %q", got)
	}
	if strings.Contains(h.rows(), "#writing") || !strings.Contains(h.rows(), "#release") {
		t.Fatalf("compact tags = %q", h.rows())
	}

	h.m.Update(tea.WindowSizeMsg{Width: 130, Height: 16})
	if got := h.rowLine("Draft notes"); !strings.HasSuffix(got, "Draft notes · Docket") {
		t.Fatalf("wide row = %q", got)
	}
	if got := h.rowLine("Send installer"); !strings.Contains(got, "@tomorrow · Docket #est=15m #release") {
		t.Fatalf("focused wide row = %q", got)
	}
	h.press("gg", "/", `"Draft | #release"`, "enter")
	if h.on() != "Draft notes" {
		t.Fatalf("filter selected the wrong row: %q", h.rows())
	}
	if got := h.rowLine("Send installer"); !strings.Contains(got, "#release") {
		t.Fatalf("matched tag = %q", got)
	}
}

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
		"▌ ○ One @tomorrow · Alpha",
		"  ✓ Two · Alpha",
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
	next.want("▌ ○ One @today · Alpha · picked Nov 15")
	next.wantSide(
		"Inbox",
		"▌ Today 1",
		"Projects",
		"Beta ∅",
		"Alpha @ 1d",
	)
	// One t lets it go, and Today is empty from then on.
	next.press("t")
	next.want("▌ ○ One @today · Alpha")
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
		h.want("▌ ○ Three · Alpha", "  ○ One · Alpha", "  ○ Two · Alpha")
		positions := map[string]string{}
		for _, id := range h.m.at.rows {
			positions[id] = h.m.tree.Row(id).Pos
		}
		h.press("j", "K")
		h.want("▌ ○ One · Alpha", "  ○ Three · Alpha", "  ○ Two · Alpha")
		h.press("u")
		h.want("  ○ Three · Alpha", "▌ ○ One · Alpha", "  ○ Two · Alpha")
		h.press("ctrl+r", "J")
		h.want("  ○ Three · Alpha", "▌ ○ One · Alpha", "  ○ Two · Alpha")
		h.press("J")
		h.want("  ○ Three · Alpha", "  ○ Two · Alpha", "▌ ○ One · Alpha")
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
		h.want("  ○ Three · Alpha", "  ○ Two · Alpha", "▌ ○ One · Alpha")
		h.st.Close()
		again := open(t, h.path).wide()
		again.want("▌ ○ Three · Alpha", "  ○ Two · Alpha", "  ○ One · Alpha")
		again.press("G", "u")
		again.want("  ○ Three · Alpha", "▌ ○ One · Alpha", "  ○ Two · Alpha")
		again.press("ctrl+r")
		again.want("  ○ Three · Alpha", "  ○ Two · Alpha", "▌ ○ One · Alpha")
	})
	t.Run("start day rows initialize in one undo step", func(t *testing.T) {
		h := three(t, true)
		h.want("▌ ○ Three · Alpha", "  ○ One · Alpha", "  ○ Two · Alpha", "  ○ Scheduled · Alpha", "  ○ Later · Alpha")
		before := map[string]string{}
		for _, id := range h.m.at.rows {
			before[id] = h.m.tree.Row(id).Fields[fieldTodayPos]
		}
		steps := len(h.m.undo)
		h.press("G", "K")
		h.want("  ○ Three · Alpha", "  ○ One · Alpha", "  ○ Two · Alpha", "▌ ○ Later · Alpha", "  ○ Scheduled · Alpha")
		if len(h.m.undo) != steps+1 {
			t.Fatal("initializing and moving did not form one undo step")
		}
		for _, id := range h.m.at.rows {
			if h.m.tree.Row(id).Fields[fieldTodayPos] == "" {
				t.Fatal("a row was left without a place")
			}
		}
		h.press("u")
		h.want("  ○ Three · Alpha", "  ○ One · Alpha", "  ○ Two · Alpha", "  ○ Scheduled · Alpha", "▌ ○ Later · Alpha")
		for id, pos := range before {
			if h.m.tree.Row(id).Fields[fieldTodayPos] != pos {
				t.Fatal("undo did not restore the original place")
			}
		}
		h.press("ctrl+r", "J")
		h.want("  ○ Three · Alpha", "  ○ One · Alpha", "  ○ Two · Alpha", "  ○ Scheduled · Alpha", "▌ ○ Later · Alpha")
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
		h.want("  ○ One · Alpha", "▌ ○ Two · Alpha", "  ○ Three · Alpha")
		h.press("u")
		h.want("  ○ Three · Alpha", "  ○ One · Alpha", "▌ ○ Two · Alpha")
		if h.m.tree.Row(threeID).Fields[fieldTodayPos] != old || h.m.tree.Row(threeID).Fields["today"] != "" {
			t.Fatal("undo did not restore both pick fields")
		}
		// The next day keeps the picks left undone, in their order, below
		// the day's own picks.
		h.clock = h.clock.Add(24 * time.Hour)
		h.press("f", `"alpha"`, "enter", "g", "g", "j", "j", "t", "f", `"today"`, "enter")
		h.want("  ○ Three · Alpha", todayRule(h, "Nov 15"), "  ○ One · Alpha", "▌ ○ Two · Alpha")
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
		h.want("  ○ One · Alpha", "  ○ Two · Alpha", "▌ ○ Three · Alpha")
		h.press("K")
		h.want("  ○ One · Alpha", "▌ ○ Three · Alpha", "  ○ Two · Alpha")
		h.press("u")
		h.want("  ○ One · Alpha", "  ○ Two · Alpha", "▌ ○ Three · Alpha")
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
		"▌ ○ Three · Alpha",
		"  ○ Four · Alpha",
		todayRule(h, "Nov 15"),
		"  ○ One · Alpha",
		"  ○ Two · Alpha",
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
		"  ○ Three · Alpha",
		"  ○ Four · Alpha",
		todayRule(h, "Nov 15"),
		"▌ ○ Two · Alpha",
		"  ○ One · Alpha",
	)
	// Unpicked, a carried row keeps its place, dimmed; picked again for
	// today it joins the day's own rows, after them.
	h.press("t")
	h.want(
		"  ○ Three · Alpha",
		"  ○ Four · Alpha",
		todayRule(h, "Nov 15"),
		"▌ ○ Two · Alpha",
		"  ○ One · Alpha",
	)
	h.press("t")
	h.want(
		"  ○ Three · Alpha",
		"  ○ Four · Alpha",
		"▌ ○ Two · Alpha",
		todayRule(h, "Nov 15"),
		"  ○ One · Alpha",
	)
	// With nothing of the day's own, there is no line to draw.
	h = start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "esc", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("f", `"today"`, "enter")
	h.want("▌ ○ One · Alpha · picked Nov 15")
	// Picks carried from different days keep their own days, and the rule
	// names none.
	h = start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "esc", "g", "g", "j", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("j", "t")
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("j", "t", "f", `"today"`, "enter")
	h.want(
		"▌ ○ Three · Alpha",
		todayRule(h),
		"  ○ One · Alpha · picked Nov 15",
		"  ○ Two · Alpha · picked Nov 16",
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
		"▌ ✓ One · Alpha",
		" ›○ Next · Two · Alpha",
		"  ○ Three · Alpha",
	)
	h.press("f", `"alpha"`, "enter", "f", `"today"`, "enter")
	h.want(
		"  ○ Two · Alpha",
		"  ○ Three · Alpha",
		"▌ ✓ One · Alpha",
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
		"▌ ○ One · Alpha",
		"  ○ Two · Alpha",
		"  ○ Three · Alpha",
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

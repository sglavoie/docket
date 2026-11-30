package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/sigil"
)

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
	if got := h.m.startHere(false); got != "start here: Build the release · /suggest lists more" {
		t.Fatalf("start before completion = %q", got)
	}

	h.press("f", `"Build the release"`, "enter", "x")
	wantList("$next", "Install the build")
	wantList("$first", "Install the build")
	wantList(planFilter, "Install the build")
	if got := h.m.startHere(false); !strings.HasPrefix(got, "start here: Install the build, due ") {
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

func TestTheInboxCountsWhatIsLeftInIt(t *testing.T) {
	h := two(t)
	h.press("a", `"milk"`, "enter", `"eggs"`, "enter", "enter")
	h.wantSide(
		"Inbox 2",
		"Today",
		"Waiting 1",
		"Stale",
		"▌ Projects",
		"Beta ∅",
		"Alpha @",
	)
	h.press("f", "enter", "x")
	if h.header() != "Inbox  · 1 to file" {
		t.Fatalf("header = %q", h.header())
	}
	h.wantSide(
		"▌ Inbox 1",
		"Today",
		"Waiting 1",
		"Stale",
		"Projects",
		"Beta ∅",
		"Alpha @",
	)
	// A note is left to file too, and the header says what the sidebar says.
	h.press("G", "o", `"an idea $note"`, "esc")
	if h.header() != "Inbox  · 2 to file" {
		t.Fatalf("header = %q", h.header())
	}
	if side := h.side(); !strings.HasPrefix(side, "▌ Inbox 2\n") {
		t.Fatalf("sidebar:\n%s", side)
	}
}

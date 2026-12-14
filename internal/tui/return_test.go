package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestLaunchSaysWhatWasLeftDoing(t *testing.T) {
	h := project(t).wide()
	launch := func() string {
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.wide()
		return h.status()
	}
	// Nothing in hand names where to start instead.
	if got := launch(); got != "start here (gs, gS): First · /suggest lists more" {
		t.Fatalf("nothing doing said %q", got)
	}
	h.press("G", "$", `"doing"`, "enter")
	if got := launch(); got != "left doing: Second" {
		t.Fatalf("launch said %q", got)
	}
	h.press("G", "R", `"Next: the tests"`, "enter")
	if got := launch(); got != "left doing: Second · left off: Next: the tests" {
		t.Fatalf("launch said %q", got)
	}
	h.press("gg", "j", "$", `"doing"`, "enter")
	if got := launch(); got != "2 rows left doing: /$doing lists them" {
		t.Fatalf("launch said %q", got)
	}
}

func TestComingBackReadsTheWorkInHand(t *testing.T) {
	h := project(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 16})
	away := func(d time.Duration) string {
		h.m.Update(tea.BlurMsg{})
		h.clock = h.clock.Add(d)
		h.m.Update(tea.FocusMsg{})
		return h.status()
	}
	// Nothing in hand names where to start.
	if got := away(25 * time.Minute); got != "back after 25m · start here (gs, gS): First · /suggest lists more" {
		t.Fatalf("nothing doing: %q", got)
	}
	h.press("$", `"doing"`, "enter", "R", `"Next: the tests"`, "enter")
	// A glance away says nothing.
	if got := away(5 * time.Minute); strings.Contains(got, "back after") {
		t.Fatalf("five minutes away said %q", got)
	}
	if got := away(2*time.Hour + 10*time.Minute); got != "Left off · Next: the tests · back after 2h10m" {
		t.Fatalf("one doing: %q", got)
	}
	// The next key takes it away.
	h.press("j")
	if got := h.status(); strings.Contains(got, "back after") {
		t.Fatalf("the read-back outlived a key: %q", got)
	}
	h.press("k")
	if got := away(25 * time.Minute); got != "back after 25m · doing: Second · left off: Next: the tests" {
		t.Fatalf("doing elsewhere: %q", got)
	}
	h.press("gg", "j", "$", `"doing"`, "enter")
	if got := away(26 * time.Hour); got != "back after 1d · 2 rows doing: /$doing lists them" {
		t.Fatalf("two doing: %q", got)
	}
	// Focus with no blur before it, as at launch, says nothing.
	h.press("j")
	h.m.Update(tea.FocusMsg{})
	if got := h.status(); strings.Contains(got, "back after") {
		t.Fatalf("a focus with no blur said %q", got)
	}
}

func TestStartHereNamesOneRow(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 16})
	h.pasteText("Project\n\tLater $open\n\tAsked $waiting @+1d\n\tPicked $open\n\tTax report $open @+2d")
	// The soonest near delivery still open comes first; one waiting on
	// someone else is passed over.
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Tax report, due Tue" {
		t.Fatalf("a delivery: %q", got)
	}
	h.press("G", "x")
	h.press("k", "t")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Picked, first in Today" {
		t.Fatalf("a pick: %q", got)
	}
	h.press("x")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Later · /suggest lists more" {
		t.Fatalf("a suggestion: %q", got)
	}
	h.press("gg", "j", "x")
	if got := plainKeys(h.m.startHere(false)); got != "" {
		t.Fatalf("nothing open named %q", got)
	}
}

func TestStartHereJumpsToTheNamedRowAfterTheCueFades(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Home\n\tReview\nWork\n\tHeading:\n\t\tReview @+2d")
	h.press("f", `"Home"`, "enter", "t")
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	work := tree.Children("")[len(tree.Children(""))-1]
	heading := tree.Children(work)[0]
	target := tree.Children(heading)[0]
	h.m = Launch(tree, h.st, nil, h.now)
	h.wide()
	pick := h.m.current()
	if h.m.at.list != kindToday || h.on() != "Review" || pick == target {
		t.Fatal("launch did not open Today on the other Review")
	}
	h.wantStatus("start here (gs, gS): Review, due Tue")
	h.press("j")
	if strings.Contains(h.status(), "start here") {
		t.Fatal("the cue survived a key")
	}
	h.press("g", "s")
	if h.m.at.root != heading || h.m.current() != target {
		t.Fatal("gs did not jump to the exact suggested row outside Today")
	}
	row := h.m.tree.Row(target)
	if row.Fields[sigil.FieldState] != sigil.Open || row.Fields[sigil.FieldToday] != "" {
		t.Fatal("jump changed the task's state or picked it for Today")
	}
	h.press("ctrl+o")
	if h.m.at.list != kindToday || h.m.current() != pick {
		t.Fatal("Ctrl+O did not restore the original Today row")
	}
	h.press("ctrl+i", "x", "ctrl+o", "g", "s")
	h.wantStatus("no ready Start here task · /suggest lists options")
	if h.m.at.list != kindToday || h.m.current() != pick {
		t.Fatal("gs traveled when its target was closed")
	}
}

func TestLaunchAfterDaysAwaySaysWhatSlipped(t *testing.T) {
	h := project(t).wide()
	launch := func() string {
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.m.Update(tea.WindowSizeMsg{Width: 180, Height: 16})
		return h.status()
	}
	h.press("gg", "j", "t")
	if got := launch(); got != "start here (gs, gS): First, first in Today" {
		t.Fatalf("first launch: %q", got)
	}
	// The next day is not time away, however late in it.
	first := h.clock.Local()
	h.clock = time.Date(first.Year(), first.Month(), first.Day()+1, 23, 0, 0, 0, time.Local)
	if got := launch(); strings.Contains(got, "away") {
		t.Fatalf("the next day said %q", got)
	}
	h.clock = h.clock.AddDate(0, 0, 6)
	if got := launch(); got != "away 6 days · 1 pick carried · 1 slipping: /slipping lists them · start here (gs, gS): First, first in Today" {
		t.Fatalf("after six days: %q", got)
	}
	// Opened again the same day, it has been seen.
	if got := launch(); strings.Contains(got, "away") {
		t.Fatalf("a second launch said %q", got)
	}
	// A session left open notes each day it is open.
	h.clock = h.clock.AddDate(0, 0, 3)
	h.tick()
	if got := launch(); strings.Contains(got, "away") {
		t.Fatalf("a session open through the days said %q", got)
	}
}

func TestLaunchIntoTodayResumesTheOnlyDoingRow(t *testing.T) {
	for _, tc := range []struct {
		name, place, extraDoing string
		pickDoing               bool
		wantRow, wantStatus     string
	}{
		{"project", "Docket", "", true, "Draft", ""},
		{"inbox only", "Inbox", "", true, "Draft", ""},
		{"doing outside Today", "Docket", "", false, "Send", "left doing: Draft"},
		{"another row doing outside Today", "Docket", " $doing", true, "Send", "2 rows left doing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t).wide()
			if tc.place == "Docket" {
				h.pasteText("Docket\n\tSend $open\n\tDraft $doing\n\tReview $open" + tc.extraDoing)
			} else {
				h.press("a", `"Send"`, "enter", `"Draft $doing"`, "enter", `"Review"`, "enter", "esc")
			}
			h.press("f", `"`+tc.place+`"`, "enter", "gg", "t", "j", "R", `"Write the upgrade paragraph"`, "enter")
			first, draft := h.m.vis[0].id, h.m.current()
			if tc.pickDoing {
				h.press("t")
			}
			order := slices.Clone(h.m.lists[kindToday])
			tree, err := h.st.Load()
			if err != nil {
				t.Fatal(err)
			}
			h.m = Launch(tree, h.st, nil, h.now)
			h.wide()
			if got := h.on(); got != tc.wantRow || h.m.at.list != kindToday || !slices.Equal(h.m.at.rows, order) {
				t.Fatalf("launched on %q in %q, rows %v, want %q in Today, rows %v", got, h.m.at.list, h.m.at.rows, tc.wantRow, order)
			}
			if got := h.status(); !strings.HasPrefix(got, tc.wantStatus) || (tc.wantStatus == "" && got != "") {
				t.Fatalf("opening cue = %q, want prefix %q", got, tc.wantStatus)
			}
			if tc.wantRow == "Draft" {
				if got := h.rowLine("Draft"); !strings.Contains(got, "· Left off Write the upgrade paragraph") {
					t.Fatalf("row did not read the note back: %q", got)
				}
				h.m.Update(tea.WindowSizeMsg{Width: 44, Height: 16})
				h.wantStatus("Left off · Write the upgrade paragraph")
				if strings.Contains(h.rows(), "Left off") {
					t.Fatalf("the note rewrapped a narrow row: %q", h.rows())
				}
				h.wide()
				h.m.Update(tea.BlurMsg{})
				h.clock = h.clock.Add(25 * time.Minute)
				h.m.Update(tea.FocusMsg{})
				h.wantStatus("back after 25m")
				h.press("x")
				if h.m.tree.Row(draft).Fields[sigil.FieldState] != sigil.Done || h.m.tree.Row(first).Fields[sigil.FieldState] != sigil.Open {
					t.Fatal("x did not close only the resumed row")
				}
				h.press("u")
				if h.m.tree.Row(draft).Fields[sigil.FieldState] != sigil.Doing || h.m.current() != draft {
					t.Fatal("undo did not restore the resumed row and keep the cursor there")
				}
				if got := h.rowLine("Draft"); !strings.Contains(got, "· Left off Write the upgrade paragraph") {
					t.Fatalf("undo did not restore the visible note: %q", got)
				}
			}
		})
	}
}

// The opening's welcome is read before a notice, and an alarm leads alone.
func TestANoticeFollowsTheWelcome(t *testing.T) {
	h := start(t)
	h.m.msg = "start here (gs, gS): Draft report, first in Today"
	h.m.Notice("this database was copied from another place: it now syncs under a name of its own")
	if !strings.HasPrefix(h.msg(), "start here (gs, gS): Draft report, first in Today · this database was copied") {
		t.Fatalf("msg = %q", h.msg())
	}
	h.m.Notice("no backup today: disk full")
	if h.msg() != "no backup today: disk full" {
		t.Fatalf("an alarm does not lead alone: %q", h.msg())
	}
	h.m.Notice("this database was copied from another place")
	if h.msg() != "no backup today: disk full" {
		t.Fatalf("a notice covers an alarm: %q", h.msg())
	}
}

func TestAfterTimeAwayStartHereNamesASmallOne(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 180, Height: 16})
	h.pasteText("Project\n\tPicked $open #est=1h\n\tEmail Ana $open #quick\n\tTax report $open @+2d")
	h.press("gg", "j", "t")
	if got := plainKeys(h.m.startHere(true)); got != "start here (gs, gS): Tax report, due Tue" {
		t.Fatalf("a delivery still comes first: %q", got)
	}
	h.press("G", "x")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Picked, first in Today" {
		t.Fatalf("a day in: %q", got)
	}
	if got := plainKeys(h.m.startHere(true)); got != "start here (gs, gS): Email Ana, a small one · /small lists more" {
		t.Fatalf("after time away: %q", got)
	}

	launch := func() string {
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.m.Update(tea.WindowSizeMsg{Width: 220, Height: 16})
		return h.status()
	}
	launch()
	h.clock = h.clock.AddDate(0, 0, 4)
	if got := launch(); !strings.HasSuffix(got, "start here (gs, gS): Email Ana, a small one · /small lists more") {
		t.Fatalf("a launch after days away: %q", got)
	}
	// Coming back to the window after a day reads the same way, and after
	// an hour as before.
	away := func(d time.Duration) string {
		h.m.Update(tea.BlurMsg{})
		h.clock = h.clock.Add(d)
		h.m.Update(tea.FocusMsg{})
		return h.status()
	}
	if got := away(time.Hour); got != "back after 1h · start here (gs, gS): Picked, first in Today" {
		t.Fatalf("an hour away: %q", got)
	}
	if got := away(25 * time.Hour); got != "back after 1d · start here (gs, gS): Email Ana, a small one · /small lists more" {
		t.Fatalf("a day away: %q", got)
	}
	h.press("g", "s")
	if h.on() != "Email Ana" {
		t.Fatalf("gs after a day away landed on %q", h.on())
	}
}

func TestTheFirstLaunchOfAWeekLooksBack(t *testing.T) {
	h := start(t).wide()
	sunday := h.clock // Sunday, November 15
	launch := func() string {
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.m.Update(tea.WindowSizeMsg{Width: 220, Height: 16})
		return h.status()
	}
	on := func(day time.Time, text string) {
		h.clock = day
		h.press("G", "H")
		h.pasteText(text)
		h.clock = sunday
	}
	// Last week ran from Monday the 2nd to Sunday the 8th.
	on(sunday.AddDate(0, 0, -12), "Alpha\n\tOne $done\n\tTwo $done\n\tLeft $open")
	on(sunday.AddDate(0, 0, -10), "Beta\n\tThree $done")
	on(sunday.AddDate(0, 0, -8), "Gamma\n\tFour $done")
	on(sunday.AddDate(0, 0, -14), "Delta\n\tBefore it $done")
	on(sunday.AddDate(0, 0, -1), "Epsilon\n\tThis week $done")
	if got := launch(); !strings.HasPrefix(got, "last week: 4 done in 3 projects · busiest Tue · ") {
		t.Fatalf("the first launch of the week: %q", got)
	}
	// It is said once a week.
	if got := launch(); strings.Contains(got, "last week") {
		t.Fatalf("a second launch said %q", got)
	}

	// A window left open into the next week says it on coming back to it,
	// once.
	h.clock = sunday.Add(2 * time.Hour)
	h.m.Update(tea.BlurMsg{})
	h.clock = sunday.AddDate(0, 0, 1).Add(-2 * time.Hour)
	h.m.Update(tea.FocusMsg{})
	if got := h.status(); !strings.HasPrefix(got, "back after 20h · last week: 1 done in 1 project · ") {
		t.Fatalf("coming back into a new week: %q", got)
	}
	h.m.Update(tea.BlurMsg{})
	h.clock = h.clock.Add(time.Hour)
	h.m.Update(tea.FocusMsg{})
	if got := h.status(); strings.Contains(got, "last week") {
		t.Fatalf("said twice in one week: %q", got)
	}

	// A week that finished nothing says nothing of itself.
	h.clock = sunday.AddDate(0, 0, 15)
	if got := launch(); strings.Contains(got, "last week") {
		t.Fatalf("an empty week said %q", got)
	}
}

// picksSay is each Start here candidate as its cue would name it, with the
// nearest deadline it carries.
func picksSay(m *Model, away bool) []string {
	var said []string
	for _, p := range m.startPicks(away) {
		due := ""
		if p.due != "" {
			due = " [" + m.named(p.due) + "]"
		}
		said = append(said, plainKeys(m.named(p.id)+p.reason)+due)
	}
	return said
}

func TestStartPicksListEachRowOnceWithItsFirstReason(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 16})
	h.pasteText("Project\n\tLater $open\n\tAsked $waiting @+1d\n\tPicked $open\n\tTax report $open @+2d")
	// Tax report is both a near delivery and in Today: it is listed once,
	// as a delivery, and every candidate carries its deadline.
	h.press("G", "t", "k", "t")
	want := []string{
		"Tax report, due Tue [Tax report]",
		"Picked, next in Today [Tax report]",
		"Later · /suggest lists more [Tax report]",
	}
	if got := picksSay(h.m, false); !slices.Equal(got, want) {
		t.Fatalf("candidates:\n%q\nwant\n%q", got, want)
	}
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Tax report, due Tue" {
		t.Fatalf("the first candidate: %q", got)
	}
	// One candidate left is still listed, and none leaves the cue empty.
	h.press("x", "gg", "j", "x")
	if got := picksSay(h.m, false); !slices.Equal(got, []string{"Tax report, due Tue [Tax report]"}) {
		t.Fatalf("one candidate: %q", got)
	}
	h.press("G", "x")
	if got := picksSay(h.m, false); len(got) != 0 {
		t.Fatalf("no candidates: %q", got)
	}
	if got := h.m.startHere(false); got != "" || h.m.startRow != "" {
		t.Fatalf("no candidate named %q, row %q", got, h.m.startRow)
	}
}

func TestStartPicksAfterTimeAwayLeadWithTheSmallOne(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 180, Height: 16})
	h.pasteText("Project\n\tPicked $open #est=1h\n\tEmail Ana $open #quick\n\tTax report $open @+2d")
	h.press("gg", "j", "t", "G", "x")
	for _, away := range []bool{false, true} {
		said := plainKeys(h.m.startHere(away))
		if got := picksSay(h.m, away); len(got) == 0 || "start here (gs, gS): "+got[0] != said {
			t.Fatalf("away %v: first of %q, cue %q", away, got, said)
		}
	}
	if got := picksSay(h.m, true); !slices.Contains(got, "Picked, first in Today") || got[0] != "Email Ana, a small one · /small lists more" {
		t.Fatalf("after time away: %q", got)
	}
}

func TestGSStepsStartHereAndGsJumpsToTheLastNamed(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tLater ##home $open\n\tAsked $waiting @+1d\n\tPicked $open\n\tTax report $open @+2d")
	// Tax report is due and in Today; it is named once, as a delivery.
	h.press("G", "t", "k", "t")
	launch := func() {
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.m.Update(tea.WindowSizeMsg{Width: 220, Height: 16})
	}
	launch()
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	finish := func(name string) {
		h.press("f", `"`+name+`"`, "enter", "x", "ctrl+o")
	}
	at, row, undo, today, older := h.m.at, h.m.current(), len(h.m.undo), slices.Clone(h.m.lists[kindToday]), len(h.m.older)
	// It steps on after the cue fades, keeping the deadline in sight.
	h.press("j", "k", "g", "S")
	h.wantStatus("start here (gs, gS): Picked, next in Today · Tax report due Tue")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Later · /suggest lists more · Tax report due Tue")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	h.press("2", "g", "S")
	h.wantStatus("start here (gs, gS): Later · /suggest lists more · Tax report due Tue")
	if h.m.at.list != at.list || h.m.current() != row || len(h.m.undo) != undo || !slices.Equal(h.m.lists[kindToday], today) || len(h.m.older) != older {
		t.Fatal("stepping moved the cursor, the jumps, Today or the undo history")
	}
	h.press("g", "s")
	if h.on() != "Later" {
		t.Fatalf("gs landed on %q", h.on())
	}
	h.press("ctrl+o")
	if h.m.at.list != at.list || h.m.current() != row {
		t.Fatal("Ctrl+O did not come back to where stepping began")
	}
	// Out of context, gs refuses the named row, and gS finds none here.
	h.command("context office")
	h.press("g", "s")
	h.wantStatus("no ready Start here task · /suggest lists options")
	if h.m.current() == h.id("Later") {
		t.Fatal("gs traveled to a row of another context")
	}
	h.press("g", "S")
	h.wantStatus("no ready Start here task · /suggest lists options")
	h.command("context")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	// A named row that is finished gives way to the one in its place.
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Picked, next in Today · Tax report due Tue")
	finish("Picked")
	h.press("g", "s")
	h.wantStatus("no ready Start here task · /suggest lists options")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Later · /suggest lists more · Tax report due Tue")
	// Coming back names the first choice again, and gs still goes there.
	h.m.Update(tea.BlurMsg{})
	h.clock = h.clock.Add(3 * time.Hour)
	h.m.Update(tea.FocusMsg{})
	h.wantStatus("back after 3h · start here (gs, gS): Tax report, due Tue")
	h.press("g", "s")
	if h.on() != "Tax report" {
		t.Fatalf("gs after coming back landed on %q", h.on())
	}
	// A fresh session starts the list over.
	launch()
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Later · /suggest lists more · Tax report due Tue")
	// One candidate stays named; none says so.
	finish("Later")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	h.press("g", "S")
	h.wantStatus("start here (gs, gS): Tax report, due Tue")
	finish("Tax report")
	h.press("g", "S")
	h.wantStatus("no ready Start here task · /suggest lists options")
}

func TestStartHereKeepsThePickAndTheDayOnANarrowLine(t *testing.T) {
	h := movers(t)
	h.press("f", `"Choose paint"`, "enter", "t")
	for _, width := range []int{220, 60, 34} {
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: 16})
		h.m.startHere(false)
		h.press("g", "S")
		line := h.status()
		for _, part := range []string{"gs", "gS", h.inDays(3)} {
			if !strings.Contains(line, part) {
				t.Fatalf("%d columns lost %q: %q", width, part, line)
			}
		}
		if width == 220 && !strings.Contains(line, "start here (gs, gS): Choose paint, first in Today · Sign the lease due "+h.inDays(3)+" via Book movers") {
			t.Fatalf("a wide line lost the reminder: %q", line)
		}
		if !strings.Contains(line, "gs gS: Choo") && !strings.Contains(line, "Choose paint") {
			t.Fatalf("%d columns lost the pick: %q", width, line)
		}
	}
}

func TestStartHereKeepsAFarDeadlineInSightWhenCyclingAway(t *testing.T) {
	for _, borrowed := range []bool{false, true} {
		h := start(t).wide()
		h.m.Update(tea.WindowSizeMsg{Width: 180, Height: 16})
		if borrowed {
			h.pasteText("Project\n\tReport $open\n\tSend $open @+4d\n\tReply $open")
			h.link("Send", "Report")
		} else {
			h.pasteText("Project\n\tReport $open @+4d\n\tReply $open")
		}
		h.press("f", `"Report"`, "enter", "t", "f", `"Reply"`, "enter", "t")
		first := h.m.startHere(false)
		if !strings.Contains(first, "Report, first in Today · due "+h.inDays(4)) {
			t.Fatalf("borrowed=%v first = %q", borrowed, first)
		}
		h.press("g", "S")
		if got := h.status(); !strings.Contains(got, "Reply, next in Today · Report due "+h.inDays(4)) {
			t.Fatalf("borrowed=%v after gS = %q", borrowed, got)
		}
	}
}

func TestGSTakesASaturatedCountModuloThePicks(t *testing.T) {
	for _, removed := range []bool{false, true} {
		h := start(t).wide()
		rows := "Project\n\tAlpha $open @+2d\n\tBravo $open @+2d\n\tCharlie $open @+2d"
		if removed {
			rows += "\n\tDelta $open @+2d"
		}
		h.pasteText(rows)
		h.m.startHere(false)
		h.press("g", "S")
		if removed {
			// Charlie is named, then finished, so Delta takes its place.
			h.press("g", "S", "f", `"Charlie"`, "enter", "x", "ctrl+o")
		}
		// Twenty 9s saturate the count at MaxInt, which is 1 more than a multiple of 3.
		h.press(`"`+strings.Repeat("9", 20)+`"`, "g", "S", "g", "s")
		want := "Charlie"
		if removed {
			want = "Delta"
		}
		if got := h.on(); got != want {
			t.Fatalf("removed=%v: gs landed on %q, want %q", removed, got, want)
		}
	}
}

// The Start here cue fits the first sized frame at launch, a prefixed focus
// return and a resize of a cue still shown, and gs still jumps to its row.
func TestStartHereRefitsAtLaunchReturnAndResize(t *testing.T) {
	h := movers(t)
	h.press("f", "\"Choose paint\"", "enter", "t")
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	size := func(w int) { h.m.Update(tea.WindowSizeMsg{Width: w, Height: 16}) }
	check := func(stage, task string, extra ...string) {
		t.Helper()
		line := h.status()
		for _, part := range append([]string{task, h.inDays(3), "gs", "gS"}, extra...) {
			if !strings.Contains(line, part) {
				t.Errorf("%s missing %q in %q", stage, part, line)
			}
		}
	}
	size(40)
	check("launch", "Sign the lease")
	size(220)
	h.press("g", "S")
	check("wide cycle", "Choose paint", "Sign the lease", "via Book movers")
	size(60)
	check("resized cycle", "Choose paint")
	h.press("g", "s")
	if h.on() != "Choose paint" {
		t.Errorf("gs after resize landed on %q", h.on())
	}
	h.m.Update(tea.BlurMsg{})
	h.clock = h.clock.Add(25 * time.Minute)
	h.m.Update(tea.FocusMsg{})
	check("focus return", "Sign the lease")
	h.press("g", "s")
	if h.on() != "Sign the lease" {
		t.Errorf("gs after return landed on %q", h.on())
	}
}

// A notice said after the launch cue does not stop a resize refitting the
// cue, so the borrowed due day still shows on a narrow line.
func TestStartHereRefitsBeforeANoticeSaidAfterIt(t *testing.T) {
	h := movers(t)
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	h.m.Notice("synced as a new copy")
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	line := h.status()
	for _, part := range []string{"Sign the lease", h.inDays(3), "gs", "gS"} {
		if !strings.Contains(line, part) {
			t.Errorf("missing %q in %q", part, line)
		}
	}
	if !strings.Contains(h.m.msg, "synced as a new copy") {
		t.Errorf("the notice was dropped: %q", h.m.msg)
	}
}

// A near delivery's cue refitted after midnight says its deadline once, as
// of the new day.
func TestStartHereRefitAfterMidnightSaysTheDeadlineOnce(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Work\n\tReport @+1d")
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	if line := h.status(); !strings.Contains(line, "Report, due tomorrow") {
		t.Fatalf("before midnight: %q", line)
	}
	h.clock = h.clock.Add(24 * time.Hour)
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	line := h.status()
	if !strings.Contains(line, "Report, due today") || strings.Contains(line, "tomorrow") {
		t.Errorf("after midnight: %q", line)
	}
}

// A near delivery whose deadline is cleared elsewhere is not given one back
// when its cue refits.
func TestStartHereRefitAfterTheDeadlineIsClearedSaysNoDeadline(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Work\n\tReport @+1d")
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	if line := h.status(); !strings.Contains(line, "Report, due tomorrow") {
		t.Fatalf("before: %q", line)
	}
	delete(h.m.tree.Row(h.id("Report")).Fields, sigil.FieldDue)
	h.m.scan()
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	if line := h.status(); !strings.Contains(line, "Report") || strings.Contains(line, "due") {
		t.Errorf("after clearing: %q", line)
	}
}

// A near delivery stepped to with gS, behind a nearer deadline, says its
// own deadline as of the new day when its cue refits after midnight.
func TestStartHereRefitAfterMidnightSaysASteppedDeliveryAsOfToday(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Work\n\tReport @+1d\n\tInvoice @+2d")
	tree, err := h.st.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.m = Launch(tree, h.st, nil, h.now)
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	h.press("j", "k", "g", "S")
	stale := "Invoice, due " + h.inDays(2)
	if line := h.status(); !strings.Contains(line, stale+" · Report due tomorrow") {
		t.Fatalf("before midnight: %q", line)
	}
	h.clock = h.clock.Add(24 * time.Hour)
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	line := h.status()
	if !strings.Contains(line, "Invoice, due tomorrow · Report due today") || strings.Contains(line, stale) {
		t.Errorf("after midnight: %q", line)
	}
}

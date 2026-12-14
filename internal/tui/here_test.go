package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// `:context home` shows only the rows of that context in outlines and
// lists, an outline with the rows above them, dimmed, to place them; it
// says so in the header, and lasts on this machine until the day turns.
func TestContextShowsOnlyItsRowsUntilTheDayTurns(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tCall Ann ##phone $open\n\t\tFind her number\n\tHouse:\n\t\tFix the shelf ##home $open\n\t\t\tBuy screws\n\t\tPaint the door $open\n\tRead the brief $open\nOther\n\tA thing $open")
	h.press("gg", "enter")
	h.command("context home")
	if got := h.status(); got != "context [home] until the day turns: only its rows shown" {
		t.Fatalf("setting it said %q", got)
	}
	if !strings.Contains(h.lines()[0], "· [home]") {
		t.Fatalf("the header does not name the context: %q", h.lines()[0])
	}
	// The home row, with the step under it that takes its context, and the
	// heading above it to place it; rows of another context or of none go.
	if got := h.shown(); got != "House:, Fix the shelf, Buy screws" {
		t.Fatalf("the outline shows %q", got)
	}
	view, dim := h.m.View().Content, h.m.colors().dim
	if !strings.Contains(view, dim+sgrBold+"House:") && !strings.Contains(view, dim+"House:") {
		t.Fatal("the heading kept to place a row is not dimmed")
	}
	if strings.Contains(view, dim+"Fix the shelf") || strings.Contains(view, dim+"Buy") {
		t.Fatal("a row of the context is dimmed")
	}

	// A project with nothing of the context leaves Projects.
	h.m.open(entry{kind: kindProjects})
	if got := h.shown(); got != "Project, House:, Fix the shelf, Buy screws" {
		t.Fatalf("Projects shows %q", got)
	}
	h.press("enter")

	// A row given another context while on screen stays until the place
	// is left, so a change never pulls a row from under the cursor.
	h.press("G", "A", `" ##phone"`, "esc")
	if got := h.shown(); got != "House:, Fix the shelf, Buy screws" {
		t.Fatalf("after the change the outline shows %q", got)
	}
	h.press("esc", "enter")
	if got := h.shown(); got != "House:, Fix the shelf" {
		t.Fatalf("coming back the outline shows %q", got)
	}

	// A filter names what it shows, so it still shows every row.
	h.press("/", `"$open"`, "ctrl+t", "enter")
	if got := h.shown(); !strings.Contains(got, "Call Ann") || !strings.Contains(got, "Read the brief") {
		t.Fatalf("the filter shows %q", got)
	}

	// Today shows only the picks of the context.
	h.press("gg", "t", "j", "t", "j", "t", "j", "t", "j", "t", "j", "t", "esc")
	h.m.open(entry{kind: kindToday})
	if got := h.shown(); got != "Fix the shelf" {
		t.Fatalf("Today shows %q", got)
	}

	// A place it leaves empty says why, and clearing it brings them back.
	h.command("context garden")
	if got := h.lines()[1]; !strings.Contains(got, "Nothing here for [garden]. :context alone shows every context.") {
		t.Fatalf("the empty pane says %q", got)
	}
	h.command("context")
	if got := h.status(); got != "context [garden] cleared: every context shown" {
		t.Fatalf("clearing said %q", got)
	}
	if got := len(h.m.vis); got < 5 {
		t.Fatalf("cleared, Today shows %q", h.shown())
	}
	h.command("context home")

	// It is kept on this machine for the rest of the day.
	again := reopen(t, h)
	if again.m.context != "home" {
		t.Fatalf("reopened the same day, the context is %q", again.m.context)
	}

	// The day turning forgets it, and says so.
	again.clock = again.clock.AddDate(0, 0, 1)
	again.m.msg = ""
	again.tick()
	if again.m.context != "" {
		t.Fatal("the context outlived its day")
	}
	if got := again.status(); got != "context [home] ended with the day" {
		t.Fatalf("the day turning said %q", got)
	}
	if strings.Contains(again.lines()[0], "[home]") {
		t.Fatalf("the header still names it: %q", again.lines()[0])
	}
}

// A context left from an earlier day is not taken up at launch.
func TestContextFromAnotherDayIsForgottenAtLaunch(t *testing.T) {
	h := start(t).wide()
	h.command("context office")
	h.clock = h.clock.AddDate(0, 0, 1)
	again := reopen(t, h)
	if again.m.context != "" {
		t.Fatalf("a context from yesterday was taken up: %q", again.m.context)
	}
	if v, _ := again.st.Meta(metaContext); v != "" {
		t.Fatalf("yesterday's context is still kept: %q", v)
	}
}

// `:context` alone clears it, or says how to set one; a name no row has
// is set, and says how to give a row one.
func TestContextCommandClearsAndExplains(t *testing.T) {
	h := start(t).wide()
	h.command("context")
	if got := h.status(); got != "name where you are, as :context home: only its rows are shown until the day turns" {
		t.Fatalf("with none set: %q", got)
	}
	h.command("context garden")
	if got := h.status(); got != "context [garden] until the day turns: only its rows shown · no row has it: ##garden gives one" {
		t.Fatalf("an unused name: %q", got)
	}
	h.command("context")
	if got := h.status(); got != "context [garden] cleared: every context shown" {
		t.Fatalf("clearing: %q", got)
	}
	if h.m.context != "" {
		t.Fatal("not cleared")
	}
	if v, _ := h.st.Meta(metaContext); v != "" {
		t.Fatalf("still kept: %q", v)
	}
	h.command("context two words")
	if got := h.status(); got != "a context is one word, as :context home" {
		t.Fatalf("two words: %q", got)
	}
	h.command("context ##Home")
	if h.m.context != "home" {
		t.Fatalf("##Home set %q", h.m.context)
	}
}

// "start here" and Today's Next pass over work of another context.
func TestContextNamesOnlyWorkDoneHere(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 160, Height: 16})
	// Each in a project of its own, so each is its project's next step.
	h.pasteText("Calls\n\tCall Ann ##phone $open\nHouse\n\tFix the shelf ##home $open\nWork\n\tRead the brief ##office $open")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Call Ann · /suggest lists more" {
		t.Fatalf("with no context: %q", got)
	}
	h.command("context home")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Fix the shelf · /suggest lists more" {
		t.Fatalf("at home: %q", got)
	}
	h.command("context office")
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Read the brief · /suggest lists more" {
		t.Fatalf("at the office: %q", got)
	}
	h.m.scan()
	h.m.inToday = map[string]bool{h.id("Call Ann"): true, h.id("Read the brief"): true}
	if h.m.readyPick(h.id("Call Ann")) || !h.m.readyPick(h.id("Read the brief")) {
		t.Fatal("Next would name a pick of another context")
	}
}

// id is the row that reads text.
func (h *harness) id(text string) string {
	h.t.Helper()
	for _, e := range h.m.rowNames {
		if e.label == text {
			return e.id
		}
	}
	h.t.Fatalf("no row reads %q", text)
	return ""
}

// After `context `, Tab walks the contexts in use, most used first, as it
// walks command names: the typed letters narrow them, one left is written
// at once, and the list shows while the word is typed.
func TestContextCompletesTheContextsInUse(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tCall Ann ##phone\n\tCall Bob ##phone\n\tFix the shelf ##home\n\tPrint it ##office")
	h.press("esc")
	line := func() string { return string(h.m.ask.ed.buf) }
	h.press(":", `"cont"`, "tab")
	if got := line(); got != "context " {
		t.Fatalf("the name completed to %q", got)
	}
	h.wantList([]string{"phone", "home", "office"}, "")
	h.press("tab")
	if got := line(); got != "context phone" {
		t.Fatalf("Tab wrote %q", got)
	}
	h.wantList([]string{"phone", "home", "office"}, "phone")
	if got := h.status(); !strings.Contains(got, "[phone] · 2 rows · Enter sets it") {
		t.Fatalf("the hint is %q", got)
	}
	h.press("tab", "tab")
	if got := line(); got != "context office" {
		t.Fatalf("Tab twice more wrote %q", got)
	}
	h.press("tab")
	if got := line(); got != "context " {
		t.Fatalf("past the last: %q", got)
	}
	h.press("shift+tab")
	if got := line(); got != "context office" {
		t.Fatalf("Shift+Tab wrote %q", got)
	}
	h.press("down")
	if got := line(); got != "context " {
		t.Fatalf("Down, carrying on the walk, wrote %q", got)
	}

	// The typed letters narrow it, `##` and case aside, and one left is
	// finished at once.
	h.press(`"##H"`)
	h.wantList([]string{"home"}, "")
	h.press("tab")
	if got := line(); got != "context home" {
		t.Fatalf("one match wrote %q", got)
	}
	h.wantList(nil, "")
	h.press("enter")
	if h.m.context != "home" {
		t.Fatalf("Enter set %q", h.m.context)
	}

	// With no walk begun, Up recalls the lines kept, as on any line.
	h.press(":", `"context "`, "up")
	if got := line(); got != "context home" {
		t.Fatalf("Up recalled %q", got)
	}
	h.press("esc")

	// Ctrl+J and Ctrl+K walk nothing.
	h.press(":", `"context "`, "ctrl+j")
	if got := line(); got != "context " {
		t.Fatalf("Ctrl+J wrote %q", got)
	}
	h.press("esc")

	// Ctrl+N and Ctrl+P walk them too, from the line as typed.
	h.press(":", `"context "`, "ctrl+n")
	if got := line(); got != "context phone" {
		t.Fatalf("Ctrl+N wrote %q", got)
	}
	h.press("ctrl+n")
	if got := line(); got != "context home" {
		t.Fatalf("Ctrl+N again wrote %q", got)
	}
	h.press("ctrl+p", "ctrl+p")
	if got := line(); got != "context " {
		t.Fatalf("Ctrl+P back past the first wrote %q", got)
	}
	h.press("ctrl+p")
	if got := line(); got != "context office" {
		t.Fatalf("Ctrl+P from the line as typed wrote %q", got)
	}
	h.press("esc")

	// A word no context begins offers nothing and leaves the line.
	h.press(":", `"context zz"`, "tab")
	if got := line(); got != "context zz" {
		t.Fatalf("no match wrote %q", got)
	}
}

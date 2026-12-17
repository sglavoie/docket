package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// doingProject is one project holding a doing row with an estimate and a
// doing row without one, both gone doing at the harness's noon.
func doingProject(t *testing.T) *harness {
	h := start(t).wide()
	h.press("o", `"Project"`, "enter", "tab", `"Write $doing #est=30m"`, "enter", `"Read $doing"`, "esc")
	return h
}

func TestDoingRowSaysHowLong(t *testing.T) {
	h := doingProject(t)
	// Under a minute in hand, it says nothing yet.
	if got := h.rowLine("Write"); strings.Contains(got, "·") {
		t.Fatalf("a row just gone doing says %q", got)
	}
	// The minute turning is drawn without a key.
	h.clock = h.clock.Add(20 * time.Minute)
	h.tick()
	if got := h.rowLine("Write"); !strings.HasSuffix(got, "#est=30m · 20m") {
		t.Fatalf("doing row after 20 minutes = %q", got)
	}
	raw := h.m.View().Content
	if !strings.Contains(raw, darkPalette.dim+"· 20m") || strings.Contains(raw, darkPalette.warn+"· 20m") {
		t.Fatalf("an age within its estimate is not dim:\n%q", raw)
	}
	h.clock = h.clock.Add(time.Minute)
	h.tick()
	if got := h.rowLine("Write"); !strings.HasSuffix(got, "· 21m") {
		t.Fatalf("the minute turning did not redraw: %q", got)
	}
	// Past its estimate, the duration is in the warning colour; a row with
	// no estimate stays dim however long it runs.
	h.clock = h.clock.Add(79 * time.Minute)
	h.tick()
	if got := h.rowLine("Write"); !strings.HasSuffix(got, "· 1h40m") {
		t.Fatalf("doing row after 1h40m = %q", got)
	}
	raw = h.m.View().Content
	if !strings.Contains(raw, darkPalette.warn+"· 1h40m") {
		t.Fatalf("an age past its estimate is not in the warning colour:\n%q", raw)
	}
	if got := h.rowLine("Read"); !strings.HasSuffix(got, "Read · 1h40m") || strings.Count(raw, darkPalette.warn+"· 1h40m") != 1 {
		t.Fatalf("a doing row with no estimate = %q", got)
	}
	// In a filter the duration can start the status, with no separator.
	h.press("k", "t", "/", `"$doing"`, "enter")
	if got := h.rowLine("Read"); got != h.edge("    ● Read", "1h40m") {
		t.Fatalf("a filter's doing row = %q", got)
	}
	h.press("esc", "f", `"Today"`, "enter")
	if got := h.rowLine("Write"); !strings.Contains(got, "· 1h40m") {
		t.Fatalf("Today's doing row = %q", got)
	}
	// On a later day it says since when, not 19 hours.
	h.clock = time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	h.tick()
	if got := h.rowLine("Write"); !strings.Contains(got, "· doing since Nov 15") {
		t.Fatalf("a row doing since an earlier day = %q", got)
	}
	// Carried in Today as well, it says each of the two days by its own word.
	if got := h.rowLine("Write"); !strings.Contains(got, "· doing since Nov 15 · picked Nov 15") {
		t.Fatalf("a carried pick doing since an earlier day = %q", got)
	}
	// A closed or parked row says nothing of it.
	h.press("f", `"Project"`, "enter")
	h.press("gg", "j", "x", "j", "$", `"parked"`, "enter")
	if got := h.rows(); strings.Contains(got, "since") || strings.Contains(got, "· 1h") {
		t.Fatalf("a closed or parked row says how long:\n%s", got)
	}
}

func TestClosingSaysWhatItTook(t *testing.T) {
	h := doingProject(t)
	h.clock = h.clock.Add(100 * time.Minute)
	h.tick()
	// With an estimate, beside it; before the day's tally.
	h.press("k", "x")
	h.wantStatus("done in 1h40m · est 30m · 1 done today")
	// Undo says nothing of it.
	h.press("u")
	if got := h.status(); strings.Contains(got, "done in") {
		t.Fatalf("undo said %q", got)
	}
	// Without one, only the duration.
	h.press("j", "x")
	h.wantStatus("done in 1h40m · 1 done today")
	h.press("u")

	// A selection says only the tally.
	h.press("gg", "j", "V", "j", "x")
	if got := h.status(); !strings.HasPrefix(got, "2 done today ") {
		t.Fatalf("closing a selection said %q", got)
	}
	h.press("esc", "u")

	// A row gone doing on an earlier day says since when.
	h.clock = time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	h.tick()
	h.press("gg", "j", "x")
	h.wantStatus("done · doing since Nov 15 · 1 done today")
	// A row that was not doing says only the tally.
	h.press("gg", "o", `"Fresh"`, "esc", "x")
	h.wantStatus("2 done today")
}

func TestSecondDoingRowIsCounted(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Third"`, "esc")
	// One row doing says nothing of it.
	h.press("gg", "j", "$", `"doing"`, "enter")
	if got := h.status(); strings.Contains(got, "rows doing") {
		t.Fatalf("one row doing said %q", got)
	}
	// A second one says how many are.
	h.press("j", "$", `"doing"`, "enter")
	h.wantStatus("2 rows doing · First has no left-off note · select it, then R")
	if got := h.rows(); !strings.Contains(got, "Second") || !strings.Contains(got, "Third") {
		t.Fatalf("a row moved:\n%s", got)
	}
	// Undo says only what it undid.
	h.press("u")
	if got := h.status(); strings.Contains(got, "rows doing") {
		t.Fatalf("undo said %q", got)
	}
	// After a left-off note, and from an edited line too.
	h.press("R", `"Next: the tests"`, "enter", "$", `"doing"`, "enter")
	h.wantStatus("left off: Next: the tests · 2 rows doing · First has no left-off note · select it, then R")
	h.press("j", "A", `" $doing"`, "esc")
	h.wantStatus("3 rows doing · First has no left-off note · select it, then R")
	// A change that sets no row doing says nothing of the rows in hand.
	h.press("k", "#", `"home"`, "enter")
	if got := h.status(); strings.Contains(got, "rows doing") {
		t.Fatalf("a tag said %q", got)
	}
}

func TestWorkPutDownWithNoNoteIsNamed(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Third"`, "esc")
	h.press("gg", "j", "$", `"doing"`, "enter", "j", "$", `"doing"`, "enter")
	h.wantStatus("2 rows doing · First has no left-off note · select it, then R")
	// The quit line names what is left doing with nothing noted.
	if got := h.m.Farewell(); got != "2 left doing without a note" {
		t.Fatalf("farewell = %q", got)
	}
	h.press("j", "$", `"doing"`, "enter")
	h.wantStatus("3 rows doing: /$doing lists them · 2 have no left-off note · R on each")
	// A row put down to wait or for later says it has no note.
	h.press("$", `"waiting"`, "enter")
	h.wantStatus("put down with no left-off note: R writes one")
	h.press("k", "R", `"Next: the tests"`, "enter", "$", `"open"`, "enter")
	if got := h.status(); strings.Contains(got, "left-off") {
		t.Fatalf("a row with a note said %q", got)
	}
	// Finishing a row puts nothing down.
	h.press("k", "x")
	if got := h.status(); strings.Contains(got, "left-off") {
		t.Fatalf("a finished row said %q", got)
	}
	if got := h.m.Farewell(); got != "1 done today" {
		t.Fatalf("farewell = %q", got)
	}
	h.press("u")
	if got := h.m.Farewell(); got != "First left doing without a note" {
		t.Fatalf("farewell = %q", got)
	}
}

func TestRNotesWhereWorkWasLeftOff(t *testing.T) {
	h := project(t).wide()
	h.press("R")
	if got := h.bottom(); !strings.HasPrefix(got, "Left off ›") {
		t.Fatalf("prompt = %q", got)
	}
	h.press(`"Next: reproduce with an expired token"`, "enter")
	h.wantStatus("noted where it was left off")
	if got := h.field("Second", "resume"); got != "Next: reproduce with an expired token" {
		t.Fatalf("resume = %q", got)
	}
	// It is read whenever the cursor is on the row, and nowhere else.
	h.press("k")
	if got := h.status(); strings.Contains(got, "left off") {
		t.Fatalf("another row said %q", got)
	}
	h.press("j")
	h.wantStatus("left off: Next: reproduce with an expired token")
	// Taken up again, the row reads the note back.
	h.press("$", `"doing"`, "enter")
	h.wantStatus("left off: Next: reproduce with an expired token")
	// R opens the note as it stands; a blank line takes it off, one undo step.
	h.press("R")
	if got := h.bottom(); !strings.Contains(got, "Next: reproduce with an expired token") {
		t.Fatalf("prompt = %q", got)
	}
	h.press("ctrl+u", "enter")
	h.wantStatus("left-off note taken off")
	if got := h.field("Second", "resume"); got != "" {
		t.Fatalf("resume = %q", got)
	}
	h.press("u")
	if got := h.field("Second", "resume"); got != "Next: reproduce with an expired token" {
		t.Fatalf("undo left resume = %q", got)
	}
	// Esc leaves it as it was, and a selection is refused.
	h.press("R", `" more"`, "esc")
	if got := h.field("Second", "resume"); got != "Next: reproduce with an expired token" {
		t.Fatalf("esc changed resume to %q", got)
	}
	h.press("v", "R")
	if got := h.status(); !strings.HasPrefix(got, "that works on one row: press Esc to clear the selection") {
		t.Fatalf("status = %q", got)
	}
	if h.m.ask != nil {
		t.Fatal("R opened a prompt over a selection")
	}
}

// Opening a task reads what it has been through back from the log, once,
// when there is something worth saying.
func TestOpeningATaskSaysWhatItHasBeenThrough(t *testing.T) {
	h := project(t).wide()
	h.press("enter")
	if h.status() != "" && strings.Contains(h.status(), "added") {
		t.Fatalf("a fresh task says its past: %q", h.status())
	}
	h.press("esc")
	h.press("t", "t") // picked and unpicked today
	h.clock = h.clock.Add(24 * time.Hour)
	h.press("t", "$", `"doing"`, "enter", "$", `"open"`, "enter", "$", `"doing"`, "enter")
	h.clock = h.clock.Add(48 * time.Hour)
	h.press("x", "enter")
	if got := h.status(); got != "added Nov 15 · picked twice · started twice · done after 3 days" {
		t.Fatalf("status = %q", got)
	}
	h.press("j")
	if strings.Contains(h.status(), "picked") {
		t.Fatalf("the history is said more than once: %q", h.status())
	}
}

// Closing a project as done says what it finished and over how long.
func TestClosingAProjectSaysWhatItFinished(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x")
	h.clock = h.clock.Add(40 * 24 * time.Hour)
	h.tick()
	h.press("j", "x")
	h.clock = h.clock.Add(60 * 24 * time.Hour)
	h.tick()
	h.press("g", "g", "$", `"done"`, "enter")
	if got := h.msg(); !strings.HasPrefix(got, "Project done · 2 tasks over 3 months · busiest in November 2026") {
		t.Fatalf("msg = %q", got)
	}
	h.press("u")
	h = project(t).wide()
	h.press("g", "g", "$", `"done"`, "enter")
	if got := h.msg(); !strings.HasPrefix(got, "Project done") || strings.Contains(got, "over") {
		t.Fatalf("a project closed the day it began: %q", got)
	}
}

// The one row doing breathes: its glyph eases from the accent toward the
// pane and back, frame by frame, while the window has focus. Two rows
// doing, or a window behind others, hold still.
func TestTheOneDoingRowPulses(t *testing.T) {
	pulseEvery = time.Millisecond
	t.Cleanup(func() { pulseEvery = 0 })
	h := project(t)
	h.press("$", `"doing"`, "enter")
	c := darkPalette
	h.clock = time.UnixMilli(h.clock.UnixMilli() - h.clock.UnixMilli()%pulsePeriod.Milliseconds())
	if raw := h.m.View().Content; !strings.Contains(raw, c.accent+"●") {
		t.Fatalf("the top of a breath is not the accent:\n%q", raw)
	}
	h.clock = h.clock.Add(pulsePeriod / 2)
	foot := towards(rgbOfSGR(c.accent), c.ground, pulseDepth) + "●"
	if raw := h.m.View().Content; !strings.Contains(raw, foot) {
		t.Fatalf("the foot of a breath has not eased toward the pane:\n%q", raw)
	}
	if _, cmd := h.m.Update(pulseMsg{}); cmd == nil {
		t.Fatal("the pulse asks for no next frame")
	}
	h.m.Update(tea.BlurMsg{})
	h.m.Update(pulseMsg{})
	if h.m.pulseOn() {
		t.Fatal("the pulse goes on behind other windows")
	}
	h.m.Update(tea.FocusMsg{})
	h.press("k", "$", `"doing"`, "enter")
	if h.m.pulseOn() {
		t.Fatal("two rows doing pulse")
	}
}

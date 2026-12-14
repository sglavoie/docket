package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// movers is an outline where the movers are due in four days and wait on
// a day of packing, which waits on signing the lease: so packing is due by
// the movers' day, and the lease a day before.
func movers(t *testing.T) *harness {
	h := start(t).wide()
	h.pasteText("Move\n\tSign the lease\n\tPack the kitchen #est=1d\n\tBook movers @+4d\n\tChoose paint")
	h.link("Pack the kitchen", "Sign the lease")
	h.link("Book movers", "Pack the kitchen")
	return h
}

// lends is the deadline a row borrows, as the scan reads it now.
func (h *harness) lends(text string) (borrowed, bool) {
	h.t.Helper()
	h.m.scan()
	b, ok := h.m.borrowed[h.id(text)]
	return b, ok
}

// inDays is the day a number of days from the harness's, as a cue says it.
func (h *harness) inDays(days int) string {
	return byDay(h.m.today().AddDate(0, 0, days).Format("2006-01-02"), h.m.today())
}

func TestADeadlineIsBorrowedBackAlongTheWorkThatWaitsOnIt(t *testing.T) {
	h := movers(t)
	h.press("f", `"Move"`, "enter")
	if got := h.rowLine("○ Sign the lease"); !strings.Contains(got, "· due "+h.inDays(3)+" via Book movers") {
		t.Fatalf("lease row = %q", got)
	}
	// The movers take no day of their own, so packing is due on theirs.
	if got := h.rowLine("○ Pack the kitchen"); !strings.Contains(got, "· due "+h.inDays(4)+" via Book movers") {
		t.Fatalf("packing row = %q", got)
	}
	for _, row := range []string{"Book movers", "Choose paint"} {
		if got := h.rowLine("○ " + row); strings.Contains(got, " via ") {
			t.Fatalf("%s borrows: %q", row, got)
		}
	}
	// Due in three days, the lease is a near delivery; packing, in four,
	// is not.
	h.press("F", `"deliveries"`, "enter")
	if got := h.shown(); got != "Sign the lease" {
		t.Fatalf("/deliveries = %q", got)
	}
	h.wantStatus("due " + h.inDays(3) + " via Book movers, first step not written: Enter, then o")
	h.press("esc", "/", `"$borrowed"`)
	if got := h.bottom(); !strings.Contains(got, "a task with a deadline borrowed from work that waits on it") {
		t.Fatalf("read back = %q", got)
	}
	h.press("esc")
	if got := List(h.m.tree, h.st, "$borrowed", h.now); len(got) != 2 || got[1] != "Pack the kitchen #est=1d $open\tMove" {
		t.Fatalf("docket ls $borrowed = %q", got)
	}
	if got := List(h.m.tree, h.st, "$near", h.now); len(got) != 1 || got[0] != "Sign the lease $open\tMove" {
		t.Fatalf("docket ls $near = %q", got)
	}
	if got := plainKeys(h.m.startHere(false)); got != "start here (gs, gS): Sign the lease, due "+h.inDays(3)+" via Book movers" {
		t.Fatalf("start here = %q", got)
	}
}

func TestAnEarlierDeadlineOfItsOwnIsNotBorrowed(t *testing.T) {
	h := movers(t)
	h.press("f", `"Sign the lease"`, "enter", "@", `"+1d"`, "enter")
	if _, ok := h.lends("Sign the lease"); ok {
		t.Fatal("the lease borrows past its own earlier deadline")
	}
	// A later one of its own gives way to the one borrowed.
	h.press("@", `"+9d"`, "enter")
	if got, _ := h.lends("Sign the lease"); got.via != h.id("Book movers") {
		t.Fatalf("borrowed = %+v", got)
	}
}

func TestABorrowedDeadlineAlreadyPastSaysWhatCannotLand(t *testing.T) {
	h := movers(t)
	h.press("f", `"Book movers"`, "enter", "@", `"today"`, "enter")
	h.press("f", `"Move"`, "enter")
	if got := h.rowLine("○ Sign the lease"); !strings.Contains(got, "· can't land Book movers") {
		t.Fatalf("lease row = %q", got)
	}
	h.press("f", `"Sign the lease"`, "enter")
	if got := h.m.rowSays(false); !strings.HasPrefix(got, "can't land Book movers by today · first step not written") {
		t.Fatalf("status = %q", got)
	}
}

func TestWorkOutOfPlayLendsNoDeadline(t *testing.T) {
	h := movers(t)
	lends := func(want bool) {
		t.Helper()
		if _, got := h.lends("Sign the lease"); got != want {
			t.Fatalf("lease borrows = %v, want %v", got, want)
		}
	}
	lends(true)
	// A parked task waits on nothing.
	h.press("f", `"Book movers"`, "enter", "$", `"p"`, "enter")
	lends(false)
	h.press("u")
	lends(true)
	// Nor does a finished one.
	h.press("f", `"Pack the kitchen"`, "enter", "x")
	lends(false)
	h.press("u")
	lends(true)
}

func TestTheWorkUnderAWaitingTaskSetsTheDaysItTakes(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Launch\n\tWrite copy\n\tBuild site\n\t\tPages #est=6h\n\t\tForms #est=6h\n\tGo live @+5d")
	h.link("Build site", "Write copy")
	h.link("Go live", "Build site")
	// Twelve hours under the site is two days: the copy is due three days
	// on, the site on the launch day.
	if got, _ := h.lends("Write copy"); got.due != h.m.today().AddDate(0, 0, 3).Format("2006-01-02") {
		t.Fatalf("copy borrows %q", got)
	}
}

func TestALoopOfLinksBorrowsOnceRound(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Loop\n\tOne\n\tTwo\n\tThree @+6d")
	h.link("Two", "One")
	h.link("Three", "Two")
	h.link("One", "Three")
	for _, row := range []string{"One", "Two"} {
		if got, _ := h.lends(row); got.via != h.id("Three") {
			t.Fatalf("%s borrows %+v", row, got)
		}
	}
	if _, ok := h.lends("Three"); ok {
		t.Fatal("Three borrows its own deadline")
	}
}

// Rows borrowing the same day keep their outline order from scan to scan,
// so a pass of gS names each once before it wraps, minute after minute.
func TestStartHereKeepsTiedBorrowedOrderAcrossMinutes(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tAlpha $open\n\tBravo $open\n\tCharlie $open\n\tShip red $open @+2d\n\tShip green $open @+2d\n\tShip blue $open @+2d")
	h.link("Ship red", "Alpha")
	h.link("Ship green", "Bravo")
	h.link("Ship blue", "Charlie")
	h.m.startHere(false)
	want := []string{"Alpha", "Bravo", "Charlie"}
	for i := range 12 {
		if i > 0 {
			h.clock = h.clock.Add(time.Minute)
			h.tick()
			h.press("g", "S")
		}
		h.press("g", "s")
		if got := h.on(); got != want[i%3] {
			t.Fatalf("step %d: gs went to %q, want %q", i, got, want[i%3])
		}
		h.press("ctrl+o")
	}
}

// setStart writes a row's start day, days from the harness's.
func (h *harness) setStart(text string, days int) {
	h.t.Helper()
	day := h.m.today().AddDate(0, 0, days).Format("2006-01-02")
	h.m.do(outline.Op{Kind: outline.Set, Row: h.id(text), Field: sigil.FieldStart, Value: day})
	h.m.scan()
}

func TestATaskThatStartsAfterTheDayItBorrowsSaysSoAhead(t *testing.T) {
	h := movers(t)
	// The movers ten days off, the lease is needed in nine: well out of
	// the near window, and still a schedule that cannot be kept.
	h.press("f", `"Book movers"`, "enter", "@", `"+10d"`, "enter")
	h.setStart("Sign the lease", 10)
	h.press("f", `"Move"`, "enter")
	cue := "· starts " + h.inDays(10) + ", needed " + h.inDays(9) + " for Book movers"
	if got := h.rowLine("○ Sign the lease"); !strings.Contains(got, cue) {
		t.Fatalf("lease row = %q", got)
	}
	h.press("f", `"Sign the lease"`, "enter")
	want := "starts " + h.inDays(10) + ", needed " + h.inDays(9) + " so Book movers lands by " + h.inDays(10)
	if got := h.m.rowSays(false); got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
	// Starting on the day it is needed is in time.
	h.setStart("Sign the lease", 9)
	if got := h.m.rowSays(false); got != "" {
		t.Fatalf("status = %q", got)
	}
	h.press("f", `"Move"`, "enter")
	if got := h.rowLine("○ Sign the lease"); strings.Contains(got, "starts") || !strings.Contains(got, "· due "+h.inDays(9)+" via Book movers") {
		t.Fatalf("lease row = %q", got)
	}
}

func TestADeadlineAlreadyPastOutranksALateStart(t *testing.T) {
	h := movers(t)
	h.press("f", `"Book movers"`, "enter", "@", `"today"`, "enter")
	h.setStart("Sign the lease", 2)
	h.press("f", `"Move"`, "enter")
	if got := h.rowLine("○ Sign the lease"); !strings.Contains(got, "· can't land Book movers") || strings.Contains(got, "needed") {
		t.Fatalf("lease row = %q", got)
	}
	h.press("f", `"Sign the lease"`, "enter")
	if got := h.m.rowSays(false); !strings.HasPrefix(got, "can't land Book movers by today") {
		t.Fatalf("status = %q", got)
	}
}

func TestAFollowUpsStartIsNoLateStart(t *testing.T) {
	h := movers(t)
	h.press("f", `"Sign the lease"`, "enter", "$", `"w"`, "enter")
	h.m.do(outline.Op{Kind: outline.Set, Row: h.id("Sign the lease"), Field: sigil.FieldRepeat, Value: "1w"})
	h.setStart("Sign the lease", 5)
	if !sigil.FromFields(h.m.tree.Row(h.id("Sign the lease")).Fields).FollowsUp() {
		t.Fatal("the lease is no follow-up")
	}
	if _, ok := h.lends("Sign the lease"); !ok {
		t.Fatal("the follow-up borrows nothing")
	}
	if got := h.m.startsAfter(h.id("Sign the lease")); got != "" {
		t.Fatalf("a follow-up starts late: %q", got)
	}
}

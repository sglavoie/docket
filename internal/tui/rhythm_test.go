package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/sglavoie/docket/internal/store"
)

// doneAgo pastes a row with title already done on each of the days given,
// counted back from the harness's day; a title naming its own state keeps it.
func (h *harness) doneAgo(title string, daysAgo ...int) {
	h.t.Helper()
	now := h.clock
	for _, d := range daysAgo {
		h.clock = now.AddDate(0, 0, -d)
		line := title
		if !strings.Contains(title, "$") {
			line += " $done"
		}
		h.pasteText(line)
	}
	h.clock = now
	h.tick()
}

// home is a project to type in, with a row to paste under.
func home(t *testing.T) *harness {
	h := start(t).wide()
	h.press("o", `"Home"`, "enter", "tab", `"Water the plants"`, "esc")
	return h
}

// since is how a rhythm names the month its first day fell in.
func (h *harness) since(daysAgo int) string {
	day := h.clock.AddDate(0, 0, -daysAgo)
	if day.Year() != h.clock.Year() {
		return day.Format("January 2006")
	}
	return day.Format("January")
}

func TestPaceOfReadsGapsAsOneInterval(t *testing.T) {
	for _, c := range []struct {
		gaps []int
		want string
	}{
		{[]int{7, 6, 8}, "1w"},
		{[]int{14, 13}, "2w"},
		{[]int{31, 28, 30}, "1m"},
		{[]int{92, 89}, "3m"},
		{[]int{365, 366}, "1y"},
		{[]int{7, 30}, ""}, // two paces are none
		{[]int{3, 3}, ""},  // a few days is no interval offered
		{[]int{45, 44}, ""},
	} {
		got := ""
		if p := paceOf(c.gaps); p >= 0 {
			got = paces[p].every
		}
		if got != c.want {
			t.Errorf("paceOf(%v) = %q, want %q", c.gaps, got, c.want)
		}
	}
}

func TestATaskDoneAtASteadyPaceSaysItsStamp(t *testing.T) {
	h := home(t)
	h.doneAgo("Pay rent", 91, 61, 30)
	// Typed again in other words and order, it names the pace and the stamp.
	h.press("o", `"Rent: pay the"`, "esc")
	h.wantStatus("done 3 times, about monthly since " + h.since(91) + ": *1m repeats it")
	// The stamp it names is the ordinary one, and a row that repeats says
	// nothing more.
	h.press("*", `"1m"`, "enter", "A", `" now"`, "esc")
	h.press("c", "c", `"Pay rent"`, "esc")
	h.wantStatus("")
}

func TestOnlyASteadyCurrentPaceIsSaid(t *testing.T) {
	h := home(t)
	// Twice done is not yet a habit.
	h.doneAgo("Pay rent", 60, 30)
	h.press("o", `"Pay rent"`, "esc")
	h.wantStatus("")
	h.press("d", "d")
	// Days with no one interval between them keep no pace.
	h.doneAgo("Clean the oven", 50, 40, 10)
	h.press("o", `"Clean oven"`, "esc")
	h.wantStatus("")
	// A weekly habit last kept a month ago has lapsed.
	h.doneAgo("Take out bins", 51, 44, 37, 30)
	h.press("o", `"Take out bins"`, "esc")
	h.wantStatus("")
	// One word more is other work, and a canceled row was not done; a note
	// is no task to repeat.
	h.doneAgo("Call Mum", 21, 14, 7)
	h.press("o", `"Call Mum back"`, "esc")
	h.wantStatus("")
	h.press("d", "d")
	h.doneAgo("Floss $canceled", 21, 14, 7)
	if got := h.field("Floss", "state"); got != "canceled" {
		t.Fatalf("Floss is %q", got)
	}
	h.press("o", `"Floss"`, "esc")
	h.wantStatus("")
	h.press("o", `"// Call Mum"`, "esc")
	h.wantStatus("")
	// Two rows done on one day count as one day.
	h.doneAgo("Backup", 14, 14, 7)
	h.press("o", `"Backup"`, "esc")
	h.wantStatus("")
	h.press("d", "d")
	h.doneAgo("Backup", 21)
	h.press("o", `"Backup"`, "esc")
	h.wantStatus("done 3 times, about weekly since " + h.since(21) + ": *1w repeats it")
}

func TestARhythmFollowsATwinAndACapture(t *testing.T) {
	h := home(t)
	h.doneAgo("Pay rent", 91, 61, 30)
	h.press("o", `"Pay rent"`, "esc")
	// The same work still open elsewhere is named first.
	h.press("o", `"Pay the rent"`, "esc")
	h.wantStatus("already in Home: Pay rent · f finds it · done 3 times, about monthly since " +
		h.since(91) + ": *1m repeats it")

	tree, err := store.ReadOutline(h.path)
	if err != nil {
		t.Fatal(err)
	}
	said, err := Capture(tree, h.st, []string{"Fix the sink", "pay rent %home"}, h.now)
	want := []CaptureReceipt{{Title: "Fix the sink", Destination: "Inbox"}, {Title: "pay rent", Destination: "Home",
		Like:   "already in Home: Pay rent, and 1 more",
		Rhythm: "done 3 times, about monthly since " + h.since(91) + ": *1m repeats it"}}
	if err != nil || !slices.Equal(said, want) {
		t.Fatalf("said %q, err %v", said, err)
	}
}

package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestReviewListsProjectsLongestUntouchedFirst(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(10 * 24 * time.Hour)
	h.press("A", `" v2"`, "esc") // Beta is touched; Alpha is not
	h.clock = h.clock.Add(2 * 24 * time.Hour)
	h.press(":", `"review"`, "enter")
	if h.header() != "Review  · 2 projects" {
		t.Fatalf("header = %q", h.header())
	}
	h.want(
		h.edge("▌   Alpha", "2 to do  1 ready  12d"),
		h.edge("    Beta v2", "∅   2d"),
	)
	// Keeping is moving on; parking and closing are stamps; Enter looks in.
	h.press("enter")
	h.want(
		"▌ ○ One @Nov 16",
		"  ◔ Two",
	)
	h.press("esc", "$", `"parked"`, "enter", "j", "$", `"done"`, "enter")
	h.want(
		h.edge("  ◌ Alpha", "+2"),
		"▌ ✓ Beta v2",
	)
	h.wantSide(
		"Inbox",
		"Today",
		"Projects",
		"1 parked project",
	)
}

// Review reads a project's age as the sidebar draws it: nothing for one
// touched today, and otherwise on the fixed scale, so two young projects
// both stay dim and only one left for weeks is warmed.
func TestReviewDrawsAgesAsTheSidebarDoes(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	h.press("A", `" v2"`, "esc") // Beta is touched today; Alpha is not
	h.press(":", `"review"`, "enter")
	h.want(
		h.edge("▌   Alpha", "2 to do  1 ready  15d"),
		strings.TrimRight(h.edge("    Beta v2", "∅     "), " "),
	)
	if raw := h.m.View().Content; !strings.Contains(raw, ageStyle(darkPalette, 15)+"15d") {
		t.Fatalf("15 days is not drawn on the scale:\n%q", raw)
	}
	h.clock = h.clock.Add(3 * 24 * time.Hour)
	h.press(":", `"review"`, "enter")
	raw := h.m.View().Content
	if !strings.Contains(raw, ageStyle(darkPalette, 18)+"18d") {
		t.Fatalf("18 days is not drawn on the scale:\n%q", raw)
	}
	if !strings.Contains(raw, darkPalette.dim+"3d") {
		t.Fatalf("a young age is not dim:\n%q", raw)
	}
}

// Stale draws a row's age on the sidebar's fixed scale.
func TestStaleDrawsAgesOnTheScale(t *testing.T) {
	h := two(t) // Two is waiting
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	// One has sat open and untouched as long.
	h.press("f", `"stale"`, "enter")
	h.want(h.edge("▌ ○ One", "@Nov 16 · Alpha  15d"))
	if raw := h.m.View().Content; !strings.Contains(raw, ageStyle(darkPalette, 15)+"15d") {
		t.Fatalf("the stale age is not on the scale:\n%q", raw)
	}
	// The wrapped status ends just before the reserved age column.
	h.m.Update(tea.WindowSizeMsg{Width: 25, Height: 16})
	h.want(h.edge("▌ ○ One", "15d"), "▌    @Nov 16 · Alpha")
}

// An age stays dim below ageCalm days, then runs smoothly from the text
// colour through pale yellow, yellow and orange to red at ageRed, in both
// palettes, whatever the other ages are.
func TestAgeGradient(t *testing.T) {
	rgb := func(c [3]float64) string {
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", int(c[0]), int(c[1]), int(c[2]))
	}
	for _, p := range []palette{darkPalette, lightPalette} {
		for _, d := range []int64{0, 1, ageCalm - 1} {
			if got := ageStyle(p, d); got != p.dim {
				t.Errorf("age %d is %q, not dim", d, got)
			}
		}
		span := int64(ageRed - ageCalm)
		for i, c := range p.ages {
			d := ageCalm + span*int64(i)/int64(len(p.ages)-1)
			if got := ageStyle(p, d); got != rgb(c) {
				t.Errorf("stop %d (%dd) is %q, want %q", i, d, got, rgb(c))
			}
		}
		if got := ageStyle(p, 400); got != rgb(p.ages[len(p.ages)-1]) {
			t.Errorf("an age past ageRed is %q, not red", got)
		}
	}
}

func TestTheInboxCountsWhatIsLeftInIt(t *testing.T) {
	h := two(t)
	h.press("a", `"milk"`, "enter", `"eggs"`, "enter", "enter")
	h.wantSide(
		"Inbox 2",
		"Today",
		"Waiting 1",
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

func TestStaleNamesTheWayToSetItDown(t *testing.T) {
	h := project(t).wide()
	h.clock = h.clock.AddDate(0, 0, 15)
	h.tick()
	h.press("f", `"Stale"`, "enter")
	h.wantStatus(staleHint)
	h.press(":", `"all"`, "enter", "$", `"p"`, "enter")
	if got := h.rows(); strings.Count(got, "◌") != 2 {
		t.Fatalf("not every row was parked:\n%s", got)
	}
	h.press("esc", "u")
	if got := h.rows(); strings.Count(got, "◌") != 0 {
		t.Fatalf("u did not bring them back:\n%s", got)
	}
	// Anything the row has to say comes first.
	h.press("gg", "R", `"Next: call"`, "enter", "j", "k")
	if got := h.status(); !strings.HasPrefix(got, "left off: Next: call") {
		t.Fatalf("status = %q", got)
	}
}

// Waiting and Stale say each row's age in a column at the pane's right
// edge, as wide as the widest age, so the ages are read down the list.
// A long row wraps short of it, so the column stays clear on every line,
// and a pane too narrow for both says the age after the text instead.
func TestListedAgesStandInAColumnAtTheRightEdge(t *testing.T) {
	h := two(t) // Two is waiting
	h.clock = h.clock.Add(120 * 24 * time.Hour)
	h.press("G", "o", `"Ask the landlord about the heater and the boiler and the spare keys and the meter $w"`, "esc")
	h.clock = h.clock.Add(5 * 24 * time.Hour)
	h.press("f", `"waiting"`, "enter")
	pane := h.m.width - sideCols
	lines := strings.Split(h.rows(), "\n")
	if lines[0] != h.edge("▌ ◔ Two", "Alpha  125d waiting") || len(lines) < 3 {
		t.Fatalf("screen:\n%s", h.rows())
	}
	if !strings.HasPrefix(lines[1], "  ◔ Ask the landlord") || !strings.HasSuffix(lines[1], strings.Repeat(" ", 4)+"5d waiting") || ansi.StringWidth(lines[1]) != pane {
		t.Fatalf("a shorter age is not right-aligned in the column:\n%s", h.rows())
	}
	for _, l := range lines[2:] {
		if ansi.StringWidth(l) > pane-len("  125d waiting") {
			t.Fatalf("a wrapped line runs into the column:\n%s", h.rows())
		}
	}
	h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 16})
	want := "▌ ◔ Two\n" + h.edge("▌", "125d waiting · Alpha")
	if rows := h.rows(); !strings.HasPrefix(rows, want+"\n") {
		t.Fatalf("too narrow for a column, the age follows the text:\n%s", rows)
	}
}

// Review says each project's tasks left, those ready and its age in
// columns at the right edge. Every row there is a project, so a note's dot is left out;
// one parked during the review keeps its glyph and has no columns left.
func TestReviewSaysTasksAndAgeInColumns(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	h.press(":", `"review"`, "enter")
	// A project with nothing left comes after those with work, whatever
	// its age.
	h.want(
		h.edge("▌   Alpha", "2 to do  1 ready  15d"),
		h.edge("    Beta", "∅  15d"),
	)
	h.press("j", "$", `"parked"`, "enter")
	h.want(
		h.edge("    Alpha", "2 to do  1 ready  15d"),
		"▌ ◌ Beta",
	)
}

// An Inbox with everything filed and a Today with every pick closed say so
// in the middle of the pane, as a moment and not a hint.
func TestFinishingAPassIsAMoment(t *testing.T) {
	h := two(t).wide()
	h.press("a", `"Stray"`, "enter", "enter", "f", `"inbox"`, "enter", "m", `"beta"`, "enter")
	lines := strings.Split(h.rows(), "\n")
	if len(lines) != 4 || strings.TrimSpace(lines[1]) != "Everything is filed" || strings.TrimSpace(lines[2]) != "Sunday, November 15" {
		t.Fatalf("an emptied Inbox:\n%s", h.rows())
	}
	if !strings.HasPrefix(lines[1], "      ") {
		t.Fatalf("the moment is not centred:\n%s", h.rows())
	}
	h.press("f", `"beta"`, "enter", "g", "g", "j", "t", "f", `"today"`, "enter")
	if strings.Contains(h.rows(), "November") {
		t.Fatalf("an unfinished day has its moment:\n%s", h.rows())
	}
	h.press("x")
	rows := strings.Split(h.rows(), "\n")
	if got := strings.TrimSpace(rows[len(rows)-1]); got != "Sunday, November 15" {
		t.Fatalf("a finished day has no moment:\n%s", h.rows())
	}
	if !strings.Contains(h.header(), "all 1 done") {
		t.Fatalf("header = %q", h.header())
	}
}

func TestHShowsAListsRowWhereItLives(t *testing.T) {
	t.Run("Today holds its rows and cursor", func(t *testing.T) {
		h := two(t)
		h.press("G", "t", "k", "t", "f", `"today"`, "enter", "j", "t")
		before := h.rows() // Unpicked here, One stays in the held list.
		h.press("h")
		if h.header() != "Alpha  · 2 to do" {
			t.Fatalf("header = %q", h.header())
		}
		h.want("▌ ○ One @tomorrow", "  ◔ Two ★")
		h.press("j", "esc")
		if h.header() != "Today  · 1 waiting · next due tomorrow" || h.rows() != before {
			t.Fatalf("return = %q\n%s; want\n%s", h.header(), h.rows(), before)
		}
	})

	t.Run("flat filter holds its query hits and cursor", func(t *testing.T) {
		h := work(t)
		h.press("/", `"#bug"`, "ctrl+t", "enter", "j", "-", `"#bug"`, "enter")
		before, header := h.rows(), h.header()
		h.press("h")
		h.want("▌ ○ Fix login !", "  ○ Write docs @fri #docs", "  ○ Refactor auth #bug")
		// Nest a second reach from a filter whose root is the same as the
		// parent it opens. Each zoom must retain its own return row.
		h.press("/", `"auth"`, "ctrl+t", "enter", "h", "enter", "esc", "k", "esc")
		h.want(h.edge("▌ ○ Refactor auth", "#bug"))
		h.press("esc", "g", "g", "esc")
		if h.header() != header || h.rows() != before {
			t.Fatalf("return = %q\n%s; want %q\n%s", h.header(), h.rows(), header, before)
		}
	})

	for _, state := range []string{"done", "canceled"} {
		t.Run(state+" row stays visible", func(t *testing.T) {
			h := two(t)
			h.press("G", "$", `"`+state+`"`, "enter")
			h.command("closed")
			h.press("/", `"$`+state+`"`, "ctrl+t", "enter", "h")
			glyph := "✓"
			if state == "canceled" {
				glyph = "✕"
			}
			h.want("  ○ One @tomorrow", "▌ "+glyph+" Two")
			h.press("k", "j") // The exception survives another redraw.
			h.want("  ○ One @tomorrow", "▌ "+glyph+" Two")
			h.press("esc")
			h.want(h.edge("▌ "+glyph+" Two", "Alpha"))
			h.press("f", `"alpha"`, "enter")
			h.want("▌ ○ One @tomorrow") // Leaving ends the exception.
		})
	}

	for _, source := range []string{"list", "flat filter"} {
		for _, folded := range []bool{false, true} {
			name := source + "/unfolded"
			if folded {
				name = source + "/folded"
			}
			t.Run(name, func(t *testing.T) {
				h := two(t)
				h.press("G", "enter", "o", `"Detail"`, "esc", "esc", "t")
				if folded {
					h.press("h")
				}
				if source == "list" {
					h.press("f", `"today"`, "enter")
				} else {
					h.press("/", `"Two"`, "ctrl+t", "enter")
				}
				before := h.rows()
				h.press("l", "right")
				if h.rows() != before {
					t.Fatal("l moved in a flat place")
				}
				h.press("v", "h")
				if !strings.Contains(h.status(), "one row") {
					t.Fatalf("selection was not refused: %q", h.status())
				}
				h.press("esc", "left")
				if folded {
					h.want("  ○ One @tomorrow", "▌ ◔ Two ★ +1")
				} else {
					h.want("  ○ One @tomorrow", "▌ ◔ Two ★", "    ○ Detail")
				}
				h.press("esc")
				if h.rows() != before {
					t.Fatalf("return changed rows: %s", h.rows())
				}
			})
		}
	}

	for _, list := range []string{"waiting", "stale", "review"} {
		t.Run(list, func(t *testing.T) {
			h := two(t)
			h.clock = h.clock.Add(15 * 24 * time.Hour)
			if list == "review" {
				h.command("review")
			} else {
				h.press("f", `"`+list+`"`, "enter")
			}
			before, header, row := h.rows(), h.header(), h.m.current()
			h.press("h")
			wantHeader := "Alpha  · 2 to do"
			if list == "review" {
				wantHeader = "Projects  · 2 to do"
			}
			if h.header() != wantHeader || h.m.current() != row {
				t.Fatalf("arrival = %q, row %q", h.header(), h.m.current())
			}
			h.press("esc")
			if h.header() != header || h.rows() != before {
				t.Fatalf("return = %q\n%s", h.header(), h.rows())
			}
		})
	}
}

func TestWaitingAndStaleCountsGiveWayPastNinetyNine(t *testing.T) {
	h := start(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	rows := []string{"Project", "\tPick $open"}
	for i := range 120 {
		rows = append(rows, fmt.Sprintf("\tAsked %d $waiting", i))
	}
	h.pasteText(strings.Join(rows, "\n"))
	h.press("gg", "j", "t")
	h.wantSideHas("Today 1", "Waiting 99+")
	c := h.m.colors()
	raw := h.raw()
	// What is the user's to do is in the text colour; what waits on
	// others is dim.
	if !strings.Contains(raw, c.text+"1"+sgrReset) {
		t.Fatalf("Today's count is not in the text colour:\n%q", raw)
	}
	if !strings.Contains(raw, c.dim+"99+"+sgrReset) {
		t.Fatalf("Waiting's count is not dim:\n%q", raw)
	}
	// The list itself says how many exactly.
	h.press("f", `"Waiting"`, "enter")
	if got := h.header(); !strings.HasPrefix(got, "Waiting  · 120 waiting") {
		t.Fatalf("header = %q", got)
	}
	// Ninety-nine is still said as it is.
	h.press(":", `"all"`, "enter", "esc")
	h.press("f", `"Projects"`, "enter", "l", "j", "j", "2", "1", "d", "d")
	h.wantSideHas("Waiting 99")
}

// wantSideHas fails unless each line is one of the sidebar's.
func (h *harness) wantSideHas(lines ...string) {
	h.t.Helper()
	side := "\n" + h.side() + "\n"
	for _, l := range lines {
		if !strings.Contains(side, "\n"+l+"\n") {
			h.t.Fatalf("sidebar has no %q:\n%s", l, side)
		}
	}
}

// Review says how many of a project's tasks are ready beside how many are
// left, counting nested ones, so a project with work left and nothing to
// start stands out; one with none left keeps its ∅. Clearing a blocker
// frees its task, and the count follows.
func TestReviewSaysHowManyTasksAreReady(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Garden\n\tDig $open\n\t\tBuy a spade $open\n\tPlant $doing\n\tWater $open @@2099-01-01\nTaxes\n\tFile $open\n\tAsk $waiting\nShelf")
	h.link("File", "Plant")
	h.clock = h.clock.Add(3 * 24 * time.Hour)
	h.command("review")
	h.want(
		h.edge("▌   Garden", "4 to do     3 ready  3d"),
		h.edge("    Taxes", "2 to do  none ready  3d"),
		h.edge("    Shelf", "∅  3d"),
	)
	if raw := h.raw(); !strings.Contains(raw, darkPalette.warn+"none ready") {
		t.Fatalf("none ready is not drawn to be seen:\n%q", raw)
	}
	// Too narrow for columns, what they say follows the name, which stays
	// whole and first, and none ready keeps its colour.
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	h.want(
		h.edge("▌   Garden", "4 to do · 3 ready · 3d"),
		h.edge("    Taxes", "2 to do · none ready · 3d"),
		h.edge("    Shelf", "∅ · 3d"),
	)
	if raw := h.raw(); !strings.Contains(raw, darkPalette.warn+"· none ready") {
		t.Fatalf("none ready is not drawn to be seen:\n%q", raw)
	}
	h.wide()
	h.press("f", `"Plant"`, "enter", "x")
	h.command("review")
	h.want(
		h.edge("    Taxes", "2 to do  1 ready  3d"),
		strings.TrimRight(h.edge("▌   Garden", "3 to do  2 ready    "), " "),
		h.edge("    Shelf", "∅  3d"),
	)
}

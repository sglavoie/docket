package tui

import (
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestAStartDateDimsARowUntilItsDayThenPutsItInToday(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Renew passport @@fri"`, "enter", `"Far off @@+60d"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ○ Renew passport @@fri",
		"▌   ○ Far off @@Jan 14 2027",
	)
	if !strings.Contains(h.m.View().Content, darkPalette.dim+"Renew"+sgrReset) {
		t.Fatal("a row that cannot start yet is not dimmed")
	}
	h.press("/", `"@@later"`, "ctrl+t")
	h.want(
		h.edge("▌ ○ Renew passport", "@@fri · Project"),
		h.edge("  ○ Far off", "@@Jan 14 2027 · Project"),
	)
	h.press("esc")

	// On the day, with no key pressed, it is in Today and reads as live. Today
	// names the day already, so the row does not say it again.
	h.clock = h.clock.Add(5 * 24 * time.Hour)
	h.tick()
	h.wantSide(
		"Inbox",
		"Today 1",
		"▌ Projects",
		"Project 5d",
	)
	if strings.Contains(h.m.View().Content, darkPalette.dim+"Renew"+sgrReset) {
		t.Fatal("the row is still dimmed on its start day")
	}
	h.press("f", `"today"`, "enter")
	h.want(h.edge("▌ ○ Renew passport", "Project"))

	// Weeks on, the untouched rows are stale; the one still waiting for its
	// day is not.
	h.clock = h.clock.Add(20 * 24 * time.Hour)
	h.press("f", `"stale"`, "enter")
	h.want(
		h.edge("▌ ○ First", "Project  25d"),
		h.edge("  ○ Second", "Project  25d"),
		h.edge("  ○ Renew passport", "@@Nov 20 · Project  25d"),
	)
	h.press("-", `"@@"`, "enter", "A")
	h.want(
		"▌ ○ First",
		h.edge("  ○ Second", "Project  25d"),
		h.edge("  ○ Renew passport", "@@Nov 20 · Project  25d"),
	)
}

func TestARepeatingRowIsMovedOnNotClosed(t *testing.T) {
	h := project(t).wide()
	h.press("o", `"Water plants *3d"`, "enter", `"Pay rent @12-01 @@11-28 *monthly"`, "enter", `"Backup *weekly $doing"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ○ Water plants *3d",
		"    ○ Pay rent @Dec 1 @@Nov 28 *1m",
		"▌   ● Backup *1w",
	)
	// Closing each moves it to its next day: the deadline when it has one,
	// else the day it comes back; and it is open again.
	h.press("x")
	if h.msg() != "repeats: next Nov 22" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("k", "x", "k", "$", `"done"`, "enter")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"▌   ○ Water plants @@wed *3d",
		"    ○ Pay rent @Jan 1 2027 @@Dec 28 *1m",
		"    ○ Backup @@Nov 22 *1w",
	)
	h.press("u", "u", "u")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ○ Water plants *3d",
		"    ○ Pay rent @Dec 1 @@Nov 28 *1m",
		"▌   ● Backup *1w",
	)

	// Stamps set and clear the interval, and the filter finds it.
	h.press("-", `"*"`, "enter", "x", "k", "k", "*", `"2w"`, "enter", "/", `"*"`, "ctrl+t")
	h.want(
		h.edge("▌ ○ Water plants", "*2w · Project"),
		h.edge("  ○ Pay rent", "@Dec 1 @@Nov 28 *1m · Project"),
	)
}

func TestRepeatReopensRowsUnder(t *testing.T) {
	for _, route := range []struct {
		name string
		keys []string
	}{
		{"x", []string{"x"}},
		{"stamp", []string{"$", `"done"`, "enter"}},
		{"line", []string{"A", `" $done"`, "esc"}},
	} {
		for _, dated := range []bool{false, true} {
			t.Run(route.name+"/dated="+strconv.FormatBool(dated), func(t *testing.T) {
				h := start(t).wide()
				parent := "Weekly *weekly $open"
				beforeParent, afterParent := "▌ ○ Weekly *1w", "▌ ○ Weekly @@Nov 22 *1w"
				if dated {
					parent = "Weekly @today @@today *weekly $doing"
					beforeParent = "▌ ● Weekly @today @@today *1w"
					afterParent = "▌ ○ Weekly @Nov 22 @@Nov 22 *1w"
				}
				h.pasteText(parent + "\n" + strings.Join([]string{
					"\tDirect @tomorrow @@today $done",
					"\tNotes: $note",
					"\t\tNested $done",
					"\t\t\tDeep @fri @@tomorrow $done",
					"\tCanceled $canceled",
					"\t\tUnder canceled $done",
					"\tParked $parked",
					"\tWaiting $waiting",
					"\tDoing $doing",
					"\tOpen $open",
					"\tRepeating @fri @@tomorrow *daily $open",
					"Outside $done",
				}, "\n"))
				h.press("g", "g")
				before := []string{
					beforeParent,
					"    ✓ Direct @tomorrow @@today",
					"    ▾ Notes: ━━━━━ 2/2",
					"      ✓ Nested",
					"        ✓ Deep @fri @@tomorrow",
					"    ✕ Canceled",
					"      ✓ Under canceled",
					"    ◌ Parked",
					"    ◔ Waiting",
					"    ● Doing",
					"    ○ Open",
					"    ○ Repeating @fri @@tomorrow *1d",
					"  ✓ Outside",
				}
				h.want(before...)
				after := append([]string(nil), before...)
				after[0] = afterParent
				after[2] = "    ▾ Notes: ───── 0/2"
				for _, i := range []int{1, 3, 4, 6} {
					after[i] = strings.Replace(after[i], "✓", "○", 1)
				}
				// An hour on, a row still doing says so, and so does a doing
				// parent once undo puts it back.
				after[9] += " · 1h"
				back := append([]string(nil), before...)
				back[9] += " · 1h"
				if dated {
					back[0] += " · 1h"
				}

				// Fields verify clocks and untouched dates that the drawn rows
				// cannot fully show; the interaction itself stays on the keys.
				original := map[string]map[string]string{}
				for _, v := range h.m.vis {
					row := h.m.tree.Row(v.id)
					original[row.ID] = maps.Clone(row.Fields)
				}
				parentID, steps := h.m.current(), len(h.m.undo)
				h.clock = h.clock.Add(time.Hour)
				for _, keys := range [][]string{route.keys, {"."}} {
					h.press(keys...)
					h.want(after...)
					if h.status() != "repeats: next Nov 22" {
						t.Fatalf("status = %q", h.status())
					}
					if len(h.m.undo) != steps+1 {
						t.Fatal("closing the checklist must be one undo step")
					}
					for id, fields := range original {
						want := maps.Clone(fields)
						if id == parentID {
							want["start"] = "2026-11-22"
							want["done/2026-11-15"] = "1"
							if dated {
								want["due"] = "2026-11-22"
								want["state"] = "open"
								want["changed"] = strconv.FormatInt(h.clock.UnixMilli(), 10)
							}
						} else if h.m.tree.Contains(parentID, id) && fields["state"] == "done" {
							want["state"] = "open"
							want["changed"] = strconv.FormatInt(h.clock.UnixMilli(), 10)
						}
						if got := h.m.tree.Row(id).Fields; !maps.Equal(got, want) {
							t.Fatalf("%s fields = %v, want %v", fields["text"], got, want)
						}
					}
					h.press("u")
					h.want(back...)
					for id, want := range original {
						if got := h.m.tree.Row(id).Fields; !maps.Equal(got, want) {
							t.Fatalf("undo %s fields = %v, want %v", want["text"], got, want)
						}
					}
				}
			})
		}
	}
}

func TestFarDeadlineNamesYear(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Future @2027-01-05 @@2027-01-02 $open\nPast @2025-12-31 $open")
	h.press("g", "g")
	for _, want := range []string{"@Jan 5 2027", "@@Jan 2 2027", "@Dec 31 2025"} {
		if !strings.Contains(h.rows(), want) {
			t.Fatalf("missing %q in %s", want, h.rows())
		}
	}
	h.press("A")
	if got := string(h.m.edit.buf); !strings.Contains(got, "@2027-01-05") || !strings.Contains(got, "@@2027-01-02") {
		t.Fatalf("canonical editing date = %q", got)
	}
	if got, _ := sigil.DueLabel("2027-01-01", time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)); got != "@Jan 1 2027" {
		t.Fatalf("year boundary = %q", got)
	}
}

func TestADayIsReadBackAsItIsTyped(t *testing.T) {
	h := project(t).wide()
	// On the capture line.
	h.press("a", `"Pay rent @+10d"`)
	if got := h.bottom(); !strings.Contains(got, "@+10d is Wed Nov 25 · in 10 days") {
		t.Fatalf("capture line = %q", got)
	}
	h.press("esc", "u")
	// On the stamp line: eow is the end of this week, today on a Sunday.
	h.press("@", `"eow"`)
	if got := h.bottom(); !strings.Contains(got, "@eow is Sun Nov 15 · today") {
		t.Fatalf("stamp line = %q", got)
	}
	h.press("esc")
	// On a row being typed, start days included.
	h.press("A", `" @@dec4"`)
	if got := h.status(); got != "@@dec4 is Fri Dec 4 · in 19 days" {
		t.Fatalf("row = %q", got)
	}
	h.press("esc")
	if got := h.field("Second", "start"); got != "2026-12-04" {
		t.Fatalf("start = %q", got)
	}
	// A day that cannot be read says nothing of the kind.
	h.press("A", `" @someday"`)
	if got := h.status(); strings.Contains(got, " is ") {
		t.Fatalf("unreadable day read back: %q", got)
	}
}

// A deadline within a week is in the colour the sidebar marks its project
// with, so the row behind the mark is found; one further off stays quiet.
func TestADeadlineThisWeekReadsAsTheSidebarMarksIt(t *testing.T) {
	h := work(t)
	h.press("o", `"Far @2026-12-25"`, "esc")
	c := h.m.colors()
	raw := h.m.View().Content
	if !strings.Contains(raw, c.warn+"@"+sgrReset) || !strings.Contains(raw, c.warn+"@fri") {
		t.Fatalf("the week's deadline is not marked on its row:\n%q", raw)
	}
	if !strings.Contains(raw, c.dim+"@Dec 25") {
		t.Fatalf("a far deadline is not quiet:\n%q", raw)
	}
}

func TestAStampMovesADayFromWhereItIs(t *testing.T) {
	h := project(t)
	h.press("@", `"2026-12-30"`, "enter")
	h.press("@", "backspace", `"@++1w"`, "enter")
	if got := h.field("Second", sigil.FieldDue); got != "2027-01-06" {
		t.Fatalf("due = %q", got)
	}
	// The dot key reads the stamp again against the row, not against today.
	h.press(".")
	if got := h.field("Second", sigil.FieldDue); got != "2027-01-13" {
		t.Fatalf("after .: due = %q", got)
	}
	h.press("@", "backspace", `"@--3d"`, "enter")
	if got := h.field("Second", sigil.FieldDue); got != "2027-01-10" {
		t.Fatalf("after --: due = %q", got)
	}
	h.press("u")
	if got := h.field("Second", sigil.FieldDue); got != "2027-01-13" {
		t.Fatalf("after undo: due = %q", got)
	}
	// A month keeps the day, or the last day of a shorter month.
	h.press("@", `"2027-01-31"`, "enter", "@", "backspace", `"@++1m"`, "enter")
	if got := h.field("Second", sigil.FieldDue); got != "2027-02-28" {
		t.Fatalf("a month on: due = %q", got)
	}
	// A row with no day is left alone, among rows that have one.
	h.press("k", "V", "j", "@", "backspace", `"@++1d"`, "enter")
	if h.field("First", sigil.FieldDue) != "" || h.field("Second", sigil.FieldDue) != "2027-03-01" {
		t.Fatalf("due = %q, %q", h.field("First", sigil.FieldDue), h.field("Second", sigil.FieldDue))
	}
	h.press("esc", "k", "@", "backspace", `"@++1d"`, "enter")
	if !strings.Contains(h.status(), "no day to move") {
		t.Fatalf("status = %q", h.status())
	}
	// The start day moves the same way, and a removal cannot.
	h.press("j", "@", `"@mon"`, "enter", "@", `"@++2w"`, "enter")
	if got := h.field("Second", sigil.FieldStart); got != "2026-11-30" {
		t.Fatalf("start = %q", got)
	}
	h.press("-", `"@++1w"`, "enter")
	if h.msg() != "cannot read -@++1w: -@, -@@, -* and -~ take the whole field off" {
		t.Fatalf("msg = %q", h.msg())
	}
}

func TestMoveTheDayARowHas(t *testing.T) {
	h := inProject(t)
	h.press("A", `" @2026-11-20"`, "esc", "j", "A", `" @@2026-11-25"`, "esc", "k")
	day := func(row int, field string) string { return h.m.tree.Row(h.m.vis[row].id).Fields[field] }
	check := func(keys, due, start string) {
		t.Helper()
		if d, s := day(0, sigil.FieldDue), day(1, sigil.FieldStart); d != due || s != start {
			t.Fatalf("after %s: due %s, start %s; want %s, %s", keys, d, s, due, start)
		}
	}
	h.press("ctrl+a")
	check("Ctrl+A", "2026-11-21", "2026-11-25")
	if h.status() != "moved 1 day later" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("3", "ctrl+x")
	check("3 Ctrl+X", "2026-11-18", "2026-11-25")
	h.press("v", "v", "ctrl+a")
	check("Ctrl+A on both", "2026-11-19", "2026-11-26")
	steps := len(h.m.undo)
	h.press("esc", "g", "g", "5", "ctrl+a", ".")
	check("5 Ctrl+A .", "2026-11-29", "2026-11-26")
	h.press("u")
	check("u", "2026-11-24", "2026-11-26")
	if len(h.m.undo) != steps+1 {
		t.Fatal("a counted Ctrl+A was not one undo step")
	}
	h.press("G", "o", `"Third"`, "esc", "ctrl+a")
	if !strings.Contains(h.status(), "no day to move") {
		t.Fatalf("status = %q", h.status())
	}
}

// While a day is typed, its weeks are drawn above or below it, the day
// reversed and each day coloured by the deliveries already due on it; the
// status line still names the day and says how many are due then.
func TestTypingADayShowsItsWeeks(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Work"`, "enter", "tab", `"Report @fri"`, "enter", `"Slides @fri"`, "enter", `"Taxes @fri"`, "esc")
	h.press("o", `"Draft @fri"`)
	screen := strings.Join(h.lines(), "\n")
	for _, want := range []string{"Mo Tu We Th Fr Sa Su Nov 2026", "16 17 18 19 20 21 22", "23 24 25 26 27 28 29"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q:\n%s", want, screen)
		}
	}
	if got := h.status(); !strings.Contains(got, "@fri is Fri Nov 20 · in 5 days · 3 due then") {
		t.Fatalf("status = %q", got)
	}
	c := darkPalette
	if raw := h.m.View().Content; !strings.Contains(raw, c.alert+sgrBold+sgrReverse+sgrBold+"20") {
		t.Fatalf("the chosen, full day is not drawn reversed in the alert colour:\n%q", raw)
	}
	h.press("esc")
	if strings.Contains(strings.Join(h.lines(), "\n"), "Mo Tu We") {
		t.Fatal("the weeks stay after typing ends")
	}
}

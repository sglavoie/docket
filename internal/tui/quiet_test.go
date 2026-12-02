package tui

import (
	"strings"
	"testing"
	"time"
)

// A message is drawn in the text colour when it is new and rests in dim
// once it has been read; an alarm never rests.
func TestAMessageRestsOnceRead(t *testing.T) {
	msgRest = time.Second
	t.Cleanup(func() { msgRest = 0 })
	h := project(t)
	h.press("d", "d")
	msg := h.status()
	if msg == "" {
		t.Fatal("deleting said nothing")
	}
	c := darkPalette
	if raw := h.m.View().Content; strings.Contains(raw, c.dim+msg) {
		t.Fatalf("a new message is dim:\n%q", raw)
	}
	h.clock = h.clock.Add(time.Second)
	h.m.Update(restMsg{})
	if raw := h.m.View().Content; !strings.Contains(raw, c.dim+msg) {
		t.Fatalf("a read message does not rest in dim:\n%q", raw)
	}
	h.m.msg = "not saved: disk full"
	h.m.Update(restMsg{})
	h.clock = h.clock.Add(time.Minute)
	if raw := h.m.View().Content; !strings.Contains(raw, c.alert+"not saved") {
		t.Fatalf("an alarm rests:\n%q", raw)
	}
}

// The opening's welcome is read before a notice, and an alarm leads alone.
func TestANoticeFollowsTheWelcome(t *testing.T) {
	h := start(t)
	h.m.msg = "start here: Draft report, first in Today"
	h.m.Notice("this database was copied from another place: it now syncs under a name of its own")
	if !strings.HasPrefix(h.m.msg, "start here: Draft report, first in Today · this database was copied") {
		t.Fatalf("msg = %q", h.m.msg)
	}
	h.m.Notice("no backup today: disk full")
	if h.m.msg != "no backup today: disk full" {
		t.Fatalf("an alarm does not lead alone: %q", h.m.msg)
	}
	h.m.Notice("this database was copied from another place")
	if h.m.msg != "no backup today: disk full" {
		t.Fatalf("a notice covers an alarm: %q", h.m.msg)
	}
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

// A project's header draws its own last seven days once two of them have
// finished something under it.
func TestAProjectHeaderDrawsItsWeek(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x", "k", "enter")
	if strings.Contains(h.header(), "7d") || !strings.HasPrefix(h.header(), "Project") {
		t.Fatalf("one day draws bars: %q", h.header())
	}
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("j", "x")
	if got := h.header(); !strings.HasSuffix(got, "Project  · 7d      ██") {
		t.Fatalf("header = %q", got)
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
	if got := h.m.msg; !strings.HasPrefix(got, "Project done · 2 tasks over 3 months · busiest in November 2026") {
		t.Fatalf("msg = %q", got)
	}
	h.press("u")
	h = project(t).wide()
	h.press("g", "g", "$", `"done"`, "enter")
	if got := h.m.msg; !strings.HasPrefix(got, "Project done") || strings.Contains(got, "over") {
		t.Fatalf("a project closed the day it began: %q", got)
	}
}

// The logbook lists what was done, newest first, a day under each rule.
func TestTheLogbookReadsInDays(t *testing.T) {
	h := project(t).wide()
	h.press("k", "x")
	h.clock = h.clock.Add(24 * time.Hour)
	h.tick()
	h.press("j", "x", "F", `"logbook"`, "enter")
	h.want(
		ruleNamed(h, "Today · 1 done"),
		"▌ ✓ Second · Project",
		ruleNamed(h, "Yesterday · 1 done"),
		"  ✓ First · Project",
	)
}

// The terminal's title names the row in hand and how long it has been in
// hand, so it is seen from behind other windows.
func TestTheTitleNamesTheRowInHand(t *testing.T) {
	h := project(t).wide()
	h.press("$", `"doing"`, "enter")
	h.clock = h.clock.Add(25 * time.Minute)
	h.tick()
	if got := h.m.View().WindowTitle; got != "Docket · doing Second 25m" {
		t.Fatalf("title = %q", got)
	}
	h.press("k", "$", `"doing"`, "enter")
	if got := h.m.View().WindowTitle; got != "Docket · 2 doing" {
		t.Fatalf("title = %q", got)
	}
	h.press("x", "j", "x")
	if got := h.m.View().WindowTitle; got != "Docket" {
		t.Fatalf("title = %q", got)
	}
}

// Inside Docket.app the pane tells the title bar the project's colour, once
// each time it changes, and gives the palette entry back on quitting.
func TestDocketAppIsToldTheProjectsColour(t *testing.T) {
	h := project(t).wide()
	h.m.Tint = true
	h.press("k", "k", "~", `"#ff8800"`, "enter", "enter")
	if want := "\x1b]4;255;rgb:ff/88/00\x1b\\"; h.m.tinted != want {
		t.Fatalf("tinted = %q, want %q", h.m.tinted, want)
	}
	if _, cmd := h.m.Update(restMsg{}); cmd != nil {
		if msg := cmd(); msg != nil {
			t.Fatalf("the same tint is told again: %#v", msg)
		}
	}
	h.press("esc")
	g := h.m.colors().ground
	if want := "\x1b]4;255;rgb:" + hex2(g[0]) + "/" + hex2(g[1]) + "/" + hex2(g[2]) + "\x1b\\"; h.m.tinted != want {
		t.Fatalf("outside a project, tinted = %q, want the pane's %q", h.m.tinted, want)
	}
	if h.m.untint() == nil {
		t.Fatal("quitting keeps the palette entry")
	}
}

func hex2(v float64) string {
	const digits = "0123456789abcdef"
	n := int(v)
	return string([]byte{digits[n/16], digits[n%16]})
}

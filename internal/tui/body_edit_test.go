package tui

import (
	"fmt"
	"strings"
	"testing"
)

// Esc ends typing in the body, then leaves it; u inside takes back one change
// at a time, as in a row.
func TestEscAndUndoInsideTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"draft"`, "esc")
	if h.m.edit == nil || !h.m.edit.normal {
		t.Fatal("Esc after typing left the body")
	}
	h.press(`"dd"`, "u")
	if got := string(h.m.edit.buf); got != "draft" {
		t.Fatalf("u inside the body left %q", got)
	}
	h.press("esc")
	if h.m.edit != nil || h.body() != "draft" {
		t.Fatalf("Esc kept %q", h.body())
	}
	if !strings.HasPrefix(h.rows(), "    draft") {
		t.Fatalf("screen:\n%s", h.rows())
	}
}

// On the first row of a row's pane the status line names the way into its
// body when there is one. A pane with no body says nothing, so the hint is
// not on every first row, where it would soon go unread.
func TestTheFirstRowNamesTheBody(t *testing.T) {
	h := inProject(t)
	if h.status() != "" {
		t.Fatalf("with no body, status says %q", h.status())
	}
	h.press("k", "A", `"notes"`, "esc", "esc")
	if h.status() != "k edits its body" {
		t.Fatalf("with a body, status says %q", h.status())
	}
	h.press("j")
	if h.status() != "" {
		t.Fatalf("the hint stays off the first row: %q", h.status())
	}
	h.press("k", "3")
	if h.status() != "3" {
		t.Fatalf("a count hides the hint: %q", h.status())
	}
	h.press("esc")
	// Projects opens no row, so it has no body to name.
	h.press("esc", "gg")
	if h.status() != "" {
		t.Fatalf("Projects names a body: %q", h.status())
	}
}

// V selects whole lines in the body, as in Vim: > and < shift them by a tab
// and keep the selection, so each press shifts again, and d takes them as
// lines that p puts back as lines.
func TestVSelectsAndShiftsLinesInTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"one"`, "enter", `"two"`, "enter", `"three"`, "esc")
	h.press("gg", "l", "V", "j")
	if s := h.status(); !strings.HasPrefix(s, "selecting lines") {
		t.Fatalf("status says %q", s)
	}
	h.press(">")
	if got := string(h.m.edit.buf); got != "\tone\n\ttwo\nthree" {
		t.Fatalf("> made %q", got)
	}
	h.press(">", "<")
	if got := string(h.m.edit.buf); got != "\tone\n\ttwo\nthree" {
		t.Fatalf("> < made %q", got)
	}
	if !h.m.edit.sel {
		t.Fatal("a shift ended the selection")
	}
	// A count shifts by so many tabs; < takes spaces when there is no tab.
	h.press("2", "<")
	if got := string(h.m.edit.buf); got != "one\ntwo\nthree" {
		t.Fatalf("2< made %q", got)
	}
	// A shift is one step for u.
	h.press("esc", "u")
	if got := string(h.m.edit.buf); got != "\tone\n\ttwo\nthree" {
		t.Fatalf("u gave %q", got)
	}
	// v inside a line selection turns it to characters, and back with V.
	h.press("gg", "V", "v")
	if h.m.edit.lines {
		t.Fatal("v kept the selection by lines")
	}
	h.press("V", "j", "d")
	if got := string(h.m.edit.buf); got != "three" {
		t.Fatalf("Vjd left %q", got)
	}
	h.press("p")
	if got := string(h.m.edit.buf); got != "three\n\tone\n\ttwo" {
		t.Fatalf("p put %q", got)
	}
	// < on lines of spaces takes up to four.
	h.press("gg", "I", `"      "`, "esc", "V", "<")
	if got := string(h.m.edit.buf); got != "  three\n\tone\n\ttwo" {
		t.Fatalf("< on spaces made %q", got)
	}
}

// V in a row selects all of it; there are no lines to shift.
func TestVSelectsTheWholeRow(t *testing.T) {
	h := inProject(t)
	h.press("w", "V", ">", "y")
	if h.m.textRegister != "First" {
		t.Fatalf("Vy took %q", h.m.textRegister)
	}
}

// Inside a tall body Ctrl+D and Ctrl+U page by half its room, Ctrl+F and
// Ctrl+B by all of it, staying in the body at either end; zt zz zb place the
// caret's line and Ctrl+E Ctrl+Y scroll under it, as among the rows.
func TestPagingInsideTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A")
	var lines []string
	for i := range 100 {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	h.pasteText(strings.Join(lines, "\n"))
	h.press("esc", "gg")
	room := h.m.bodyRoom()
	line := func() int {
		e := h.m.edit
		if e == nil {
			t.Fatal("the caret left the body")
		}
		return lineOf(lineStarts(e.buf), e.caret)
	}
	first := func() string { return strings.TrimSpace(h.lines()[1]) }
	h.press("ctrl+d")
	if got := line(); got != room/2 {
		t.Fatalf("Ctrl+D went to line %d, want %d", got, room/2)
	}
	if got, want := first(), fmt.Sprintf("line %d", room/2); got != want {
		t.Fatalf("Ctrl+D drew %q first, want %q", got, want)
	}
	h.press("ctrl+u")
	if got := line(); got != 0 || first() != "line 0" {
		t.Fatalf("Ctrl+U went to line %d, drawing %q first", got, first())
	}
	h.press("ctrl+f")
	if got := line(); got != room {
		t.Fatalf("Ctrl+F went to line %d, want %d", got, room)
	}
	h.press("ctrl+b")
	if got := line(); got != 0 {
		t.Fatalf("Ctrl+B went to line %d", got)
	}
	// Past the end the caret stops on the last line, still in the body.
	h.press("9", "ctrl+f", "ctrl+f")
	if got := line(); got != 99 {
		t.Fatalf("Ctrl+F stopped on line %d", got)
	}
	h.press("ctrl+u", "2", "0", "ctrl+b")
	if got := line(); got != 0 {
		t.Fatalf("Ctrl+B stopped on line %d", got)
	}

	// zt, zz and zb place the caret's line; the caret stays.
	h.press("gg", "5", "0", "j", "z", "t")
	if got := first(); got != "line 50" || line() != 50 {
		t.Fatalf("zt drew %q first, caret on %d", got, line())
	}
	h.press("z", "z")
	if got, want := first(), fmt.Sprintf("line %d", 50-room/2); got != want {
		t.Fatalf("zz drew %q first, want %q", got, want)
	}
	h.press("z", "b")
	if got, want := first(), fmt.Sprintf("line %d", 50-room+1); got != want {
		t.Fatalf("zb drew %q first, want %q", got, want)
	}

	// Ctrl+E scrolls a line, the caret carried along only once it would
	// leave the pane; Ctrl+Y the other way.
	h.press("z", "t", "ctrl+e")
	if got := first(); got != "line 51" || line() != 51 {
		t.Fatalf("Ctrl+E drew %q first, caret on %d", got, line())
	}
	h.press("3", "ctrl+y")
	if got := first(); got != "line 48" || line() != 51 {
		t.Fatalf("Ctrl+Y drew %q first, caret on %d", got, line())
	}
	if h.body() != strings.Join(lines, "\n") && h.m.edit == nil {
		t.Fatal("paging changed the body")
	}
}

// Typing in a body, the keys of a line keep to the caret's line: Home and
// Ctrl+A, End and Ctrl+E go to its ends, Ctrl+U and Ctrl+K cut to them, and
// the word keys step over a line break as over a blank.
func TestTypingKeysKeepToTheBodysLine(t *testing.T) {
	h := inProject(t)
	h.press("k", "A")
	h.pasteText("one two\nthree four")
	e := h.m.edit
	at := func(key string, caret int, buf string) {
		t.Helper()
		if e.caret != caret || string(e.buf) != buf {
			t.Fatalf("after %s: caret %d in %q, want %d in %q", key, e.caret, string(e.buf), caret, buf)
		}
	}
	h.press("home")
	at("Home", 8, "one two\nthree four")
	h.press("end")
	at("End", 18, "one two\nthree four")
	h.press("ctrl+a")
	at("Ctrl+A", 8, "one two\nthree four")
	h.press("alt+right")
	at("Alt+Right", 13, "one two\nthree four")
	h.press("ctrl+k")
	at("Ctrl+K", 13, "one two\nthree")
	h.press("ctrl+u")
	at("Ctrl+U", 8, "one two\n")
	h.press("up", "ctrl+e")
	at("Ctrl+E", 7, "one two\n")
	h.press("alt+right")
	at("Alt+Right at the end of a line", 8, "one two\n")
	h.press("esc", "esc")
	if got := h.body(); got != "one two\n" && got != "one two" {
		t.Fatalf("body kept %q", got)
	}
}

// PgDn and PgUp page a tall body while typing in it, and an operator takes
// whole lines from the caret to where a paging key goes.
func TestPagingKeysWhileTypingAndAfterAnOperator(t *testing.T) {
	h := inProject(t)
	h.press("k", "A")
	var lines []string
	for i := range 100 {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	h.pasteText(strings.Join(lines, "\n"))
	room := h.m.bodyRoom()
	line := func() int { return lineOf(lineStarts(h.m.edit.buf), h.m.edit.caret) }
	h.press("pgup")
	if got := line(); got != 99-room {
		t.Fatalf("PgUp while typing went to line %d, want %d", got, 99-room)
	}
	if h.m.edit.normal {
		t.Fatal("PgUp ended the typing")
	}
	h.press("pgdown")
	if got := line(); got != 99 {
		t.Fatalf("PgDn while typing went to line %d", got)
	}
	h.press("esc", "g", "g", "d", "ctrl+d")
	if got, want := strings.Count(string(h.m.edit.buf), "\n")+1, 100-(room/2+1); got != want {
		t.Fatalf("d Ctrl+D left %d lines, want %d", got, want)
	}
	if got, want := strings.SplitN(string(h.m.edit.buf), "\n", 2)[0], fmt.Sprintf("line %d", room/2+1); got != want {
		t.Fatalf("d Ctrl+D left %q first", got)
	}
}

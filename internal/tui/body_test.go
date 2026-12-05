package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sglavoie/docket/internal/sigil"
)

// inProject opens the project made by project(t), its two tasks in the
// pane and the cursor on the first.
func inProject(t *testing.T) *harness {
	h := project(t)
	h.press("gg", "enter")
	h.want(
		"▌ ○ First",
		"  ○ Second",
	)
	return h
}

func (h *harness) body() string {
	return h.m.tree.Row(h.m.at.root).Fields[fieldBody]
}

// k on the first row steps into the body of the row the pane opens, which
// then takes the whole pane. Nothing in it is read as a sigil. Left, it
// heads the rows folded to its first line, and the row says it has a body.
// Keeping it is one undo step.
func TestABodyIsWrittenAboveTheRows(t *testing.T) {
	h := inProject(t)
	h.press("k")
	h.want(
		"    no body · A writes one",
	)
	if !strings.HasPrefix(h.status(), "in the body") {
		t.Fatalf("status says %q", h.status())
	}
	h.press("A", `"Move the reporting DB first."`, "enter", "enter", `"Ask @monday about #ops !"`, "esc")
	h.want(
		"    Move the reporting DB first.",
		"    Ask @monday about #ops !",
	)
	// The blank line between them is kept and drawn.
	if lines := h.lines(); strings.TrimSpace(lines[2]) != "" {
		t.Fatalf("the blank line is not drawn: %q", lines[1:4])
	}
	h.press("esc")
	if got, want := h.body(), "Move the reporting DB first.\n\nAsk @monday about #ops !"; got != want {
		t.Fatalf("body is %q, want %q", got, want)
	}
	if r := h.m.tree.Row(h.m.at.root); r.Fields[sigil.FieldTags] != "" || r.Fields[sigil.FieldDue] != "" || r.Fields[sigil.FieldFlag] != "" {
		t.Fatalf("the body set fields: %q", r.Fields)
	}
	h.want(
		"    Move the reporting DB first. +2",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
	h.press("esc")
	h.want(
		"▌ ▾ Project ≡",
		"    ○ First",
		"    ○ Second",
	)
	h.press("u")
	if h.status() != "Undo · Project · body changed" {
		t.Fatalf("undo says %q", h.status())
	}
	h.want(
		"▌ ▾ Project",
		"    ○ First",
		"    ○ Second",
	)
}

// Projects and the lists open no row, so they have no body to step into.
func TestOnlyARowsPaneHasABody(t *testing.T) {
	h := project(t)
	h.press("gg", "k")
	if h.m.edit != nil {
		t.Fatal("Projects has no body")
	}
	h.press("enter", "/", `"First"`, "enter", "gg", "k")
	if h.m.edit != nil {
		t.Fatal("a filter shows no body")
	}
}

// Inside the body the grammar is the row's, over lines too: j and k by line,
// staying in the body until its last line, which returns to the rows.
func TestTheBodyIsEditedByLines(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"one"`, "enter", `"two"`, "enter", `"three"`, "esc")
	// dd deletes the line, p puts it back as a line.
	h.press("k", `"dd"`)
	if h.body() != "one\nthree" && h.m.edit != nil && string(h.m.edit.buf) != "one\nthree" {
		t.Fatalf("dd left %q", string(h.m.edit.buf))
	}
	h.press("p")
	if got := string(h.m.edit.buf); got != "one\nthree\ntwo" {
		t.Fatalf("p put %q", got)
	}
	// o opens a line below, O above; J joins the next line on.
	h.press("gg", "o", `"half"`, "esc", "k", "J")
	if got := string(h.m.edit.buf); got != "one half\nthree\ntwo" {
		t.Fatalf("o and J made %q", got)
	}
	// $ and 0 keep to the line, and D deletes to its end.
	h.press("0", "w", "D")
	if got := string(h.m.edit.buf); got != "one \nthree\ntwo" {
		t.Fatalf("D made %q", got)
	}
	// G and k stay in the body; j past its last line returns to the rows.
	h.press("G", "j")
	if h.m.edit != nil {
		t.Fatal("j past the last line stays in the body")
	}
	// A line keeps the blank typed at its end; only the body's end drops them.
	if h.body() != "one \nthree\ntwo" {
		t.Fatalf("the body kept is %q", h.body())
	}
	h.want(
		"    one +2",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
}

// Paragraphs are the lines between empty ones: } and { move by them, and ip
// and ap take one whole.
func TestParagraphsInTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"a1"`, "enter", `"a2"`, "enter", "enter", `"b1"`, "enter", `"b2"`, "enter", "enter", `"c1"`, "esc")
	h.press("gg", "}")
	if e := h.m.edit; e.caret != 6 {
		t.Fatalf("} went to %d", e.caret)
	}
	h.press("j", `"dap"`)
	if got := string(h.m.edit.buf); got != "a1\na2\n\nc1" {
		t.Fatalf("dap left %q", got)
	}
	h.press("gg", `"yip"`, "G", "p")
	if got := string(h.m.edit.buf); got != "a1\na2\n\nc1\na1\na2" {
		t.Fatalf("yip p made %q", got)
	}
	h.press("{")
	if e := h.m.edit; e.caret != lineStart(e.buf, 6) {
		t.Fatalf("{ went to %d", e.caret)
	}
}

// Sentences end at a full stop, a question or an exclamation mark.
func TestSentencesInTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"One here. Two there? Three."`, "esc", "0", ")")
	if e := h.m.edit; e.caret != 10 {
		t.Fatalf(") went to %d", e.caret)
	}
	h.press(")", "(", "(")
	if e := h.m.edit; e.caret != 0 {
		t.Fatalf("( went to %d", e.caret)
	}
}

// A paste into the body is text: lines and blanks kept, no rows made, no
// bullets read.
func TestAPasteIntoTheBodyIsText(t *testing.T) {
	h := inProject(t)
	h.press("k", "A")
	h.pasteText("- first\n\n  - [ ] second\n")
	h.press("esc", "esc")
	if got := h.body(); got != "- first\n\n  - [ ] second" {
		t.Fatalf("body is %q", got)
	}
	h.press("k", `"zo"`, "esc")
	h.want(
		"    - first",
		"      - [ ] second",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
}

// A body folds to its first line above the rows unless it was opened: zo
// inside it keeps it open, zc folds it again, za turns it over. While the
// caret is in it, it takes the whole pane.
func TestABodyFoldsAboveTheRows(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"Summary line"`, "enter", `"detail one"`, "enter", `"detail two"`, "esc")
	h.want(
		"    Summary line",
		"    detail one",
		"    detail two",
	)
	h.press(`"zo"`)
	if h.status() != "the body stays open above the rows" {
		t.Fatalf("zo says %q", h.status())
	}
	h.press("esc")
	h.want(
		"    Summary line",
		"    detail one",
		"    detail two",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
	h.press("k", `"za"`, "esc")
	h.want(
		"    Summary line +2",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
	// Opening it is kept on this machine, as folds are.
	h.press("k", `"zo"`, "esc")
	h.st.Close()
	again := open(t, h.path)
	again.press("gg", "enter")
	again.want(
		"    Summary line",
		"    detail one",
		"    detail two",
		"    ──────────────────────────────────",
		"▌ ○ First",
		"  ○ Second",
	)
}

// A filter reads bodies; = holds a word to the row's own line.
func TestTheFilterReadsBodies(t *testing.T) {
	h := project(t)
	h.press("gg", "j", "enter", "k", "A", `"Ask about the cutover window"`, "esc", "esc", "esc", "gg")
	h.want(
		"▌ ▾ Project",
		"    ○ First ≡",
		"    ○ Second",
	)
	h.press("/", `"cutover"`)
	h.want(
		"  ▾ Project",
		"▌   ○ First ≡",
	)
	h.press("esc", "/", `"=cutover"`)
	if got := parseQuery("=cutover", h.m.today())[0].any[0].words(h.m.today()); got != `"cutover" on the row's line` {
		t.Fatalf("read back as %q", got)
	}
	if h.rows() != "" && strings.Contains(h.rows(), "First") {
		t.Fatalf("= read the body:\n%s", h.rows())
	}
	h.press("esc", "/", `"first -=first"`)
	if strings.Contains(h.rows(), "First") {
		t.Fatalf("a word on the line counts as on the line:\n%s", h.rows())
	}
}

// Copy and put carry a body as > lines under its row; a row whose text
// starts with > is kept apart from them.
func TestCopyCarriesTheBody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"line one"`, "enter", "enter", `"  indented"`, "esc", "esc")
	h.press("esc")
	text, _ := h.m.writeRows([]string{h.m.current()})
	want := "Project\n\t> line one\n\t>\n\t>   indented\n\tFirst\n\tSecond\n"
	if text != want {
		t.Fatalf("written as %q, want %q", text, want)
	}
	h.press(`"yyp"`)
	h.want(
		"  ▾ Project ≡",
		"    ○ First",
		"    ○ Second",
		"  ▾ Project ≡",
		"    ○ First",
		"▌   ○ Second",
	)
	if got := h.m.tree.Row(h.m.tree.Row(h.m.current()).Parent).Fields[fieldBody]; got != "line one\n\n  indented" {
		t.Fatalf("put body is %q", got)
	}

	h.press(`"cc>quoted"`, "esc")
	text, _ = h.m.writeRows([]string{h.m.current()})
	if text != `\>quoted`+"\n" {
		t.Fatalf("a row starting with > is written %q", text)
	}
	h.press(`"yyp"`)
	if got := h.m.tree.Row(h.m.current()).Text(); got != ">quoted" {
		t.Fatalf("it comes back as %q", got)
	}
}

// A body taller than the pane gives up its first lines to keep the cursor's
// row on screen, and scrolls by its caret while it is edited.
func TestATallBodyKeepsTheRowsInSight(t *testing.T) {
	h := inProject(t)
	h.press("k", "A")
	var lines []string
	for i := range 30 {
		lines = append(lines, "line "+string(rune('a'+i%26)))
	}
	h.pasteText(strings.Join(lines, "\n"))
	h.press("esc", "esc")
	rows := h.rows()
	if !strings.Contains(rows, "▌ ○ First") {
		t.Fatalf("the cursor's row is off screen:\n%s", rows)
	}
	h.press("k", "gg")
	if v := h.m.View(); v.Cursor == nil || v.Cursor.Y != 1 {
		t.Fatalf("the caret is not on the body's first line: %+v", v.Cursor)
	}
	if !strings.HasPrefix(strings.TrimSpace(h.lines()[1]), "line a") {
		t.Fatalf("the body did not scroll to its start: %q", h.lines()[1])
	}
}

// A body is stored like any field, so it survives a restart, and undo of it
// does too.
func TestABodySurvivesARestart(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"kept"`, "enter", `"across"`, "esc", "esc", "esc")
	h.st.Close()

	again := open(t, h.path)
	again.press("gg")
	again.want(
		"▌ ▾ Project ≡",
		"    ○ First",
		"    ○ Second",
	)
	if got := again.m.tree.Row(again.m.current()).Fields[fieldBody]; got != "kept\nacross" {
		t.Fatalf("the body came back as %q", got)
	}
	again.press("u")
	if again.status() != "Undo · Project · body changed" {
		t.Fatalf("undo after a restart says %q", again.status())
	}
}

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

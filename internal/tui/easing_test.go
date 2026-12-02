package tui

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// faded turns the fade on for one test, slow enough that it is still at
// its floor when the test looks.
func faded(t *testing.T) {
	fadeFor = time.Hour
	t.Cleanup(func() { fadeFor = 0 })
}

// floorText is the text colour as a fade's first frame draws it.
func floorText() string {
	c := darkPalette
	text := rgbOfSGR(c.text)
	out := "\x1b[38;2"
	for k := range 3 {
		out += ";" + strconv.Itoa(int(math.Round(c.ground[k]+(text[k]-c.ground[k])*fadeFloor)))
	}
	return out + "m"
}

func TestAnotherPlaceEasesIn(t *testing.T) {
	faded(t)
	h := project(t).wide()
	if strings.Contains(h.raw(), floorText()) {
		t.Fatal("the pane is faded before any place changed")
	}
	gen := h.m.fadeGen
	// Moving in the pane fades nothing.
	h.press("k", "j")
	if h.m.fadeGen != gen {
		t.Fatal("a motion faded the pane")
	}
	// Another place starts faint, and the sidebar does not fade with it.
	h.press("tab", "j")
	if h.m.fadeGen == gen {
		t.Fatal("opening another place did not fade it in")
	}
	raw := h.raw()
	if !strings.Contains(raw, floorText()) {
		t.Fatalf("the new place is not drawn faint:\n%q", raw)
	}
	if !strings.Contains(raw, darkPalette.text) {
		t.Fatal("the sidebar faded with the pane")
	}
	// Once the fade is over, every colour is its own again.
	h.m.fadeAt = time.Now().Add(-2 * fadeFor)
	if h.m.reveal() != 1 || strings.Contains(h.raw(), floorText()) {
		t.Fatal("the fade did not end")
	}
	if h.m.stepFade(fadeMsg{h.m.fadeGen}) != nil {
		t.Fatal("a finished fade asked for another frame")
	}
}

// The fade's colours end with the pane's line: the sidebar on the line
// below and the bottom line are drawn as they are with no fade running.
func TestTheFadeStaysInThePane(t *testing.T) {
	faded(t)
	h := project(t).wide()
	h.press("tab", "j")
	cells := func() [][]uv.Cell {
		lines := uv.NewStyledString(h.raw()).Lines(ansi.WcWidth)
		out := make([][]uv.Cell, len(lines))
		for i, line := range lines {
			out[i] = []uv.Cell(line)
		}
		return out
	}
	fading := cells()
	h.m.fadeAt = time.Time{}
	still := cells()
	sw := h.m.sideWidth()
	for y := range still {
		last := y == len(still)-1
		for x := range still[y] {
			if x >= sw && !last {
				break
			}
			if !reflect.DeepEqual(fading[y][x].Style, still[y][x].Style) {
				t.Fatalf("line %d column %d is faded outside the pane", y, x)
			}
		}
	}
}

func TestTypingAFilterFadesNothing(t *testing.T) {
	faded(t)
	h := project(t).wide()
	gen := h.m.fadeGen
	h.press("/", `"First"`, "enter")
	if h.m.fadeGen != gen {
		t.Fatal("a filter typed out faded the pane")
	}
}

func TestHelpEasesInAndClosesAtOnce(t *testing.T) {
	faded(t)
	h := project(t).wide()
	gen := h.m.fadeGen
	h.command("help")
	if h.m.fadeGen == gen || !strings.Contains(h.raw(), floorText()) {
		t.Fatal("help did not ease in")
	}
	gen = h.m.fadeGen
	h.press("?")
	if h.m.help || h.m.fadeGen != gen {
		t.Fatal("closing help faded the pane")
	}
}

// A deleted row fades out where it stood, the cursor already where the
// delete left it, and the rows close up by the motion's middle.
func TestADeletedRowFadesWhereItStood(t *testing.T) {
	moving(t)
	h := outlineOfThree(t)
	h.press("k", "d", "d")
	h.want(
		"  · Alpha",
		"  · Beta",
		"▌ · Gamma",
	)
	c := darkPalette
	if raw := h.m.View().Content; strings.Contains(raw, c.dim+"  · Beta") {
		t.Fatalf("the ghost is not drawn faded:\n%q", raw)
	}
	h.frame(motionFrames/2 + 1)
	h.want(
		"  · Alpha",
		"▌ · Gamma",
	)
	h.frame(0)
	h.want(
		"  · Alpha",
		"▌ · Gamma",
	)
	// An undo brings the row back easing in.
	h.press("u")
	if got := h.m.arriving(h.m.vis[1].id); got >= 1 {
		t.Fatalf("the row brought back is not easing in: %v", got)
	}
}

// Rows that appear ease in, each a frame after the one above it.
func TestUnfoldedRowsEaseIn(t *testing.T) {
	moving(t)
	h := start(t)
	h.pasteText("Plan\n\tOne\n\tTwo")
	h.press("g", "g", "z", "c")
	h.frame(0)
	h.press("z", "o")
	if got := h.m.arriving(h.m.vis[1].id); got >= 1 {
		t.Fatalf("the first row shown is not easing in: %v", got)
	}
	if a, b := h.m.arriving(h.m.vis[1].id), h.m.arriving(h.m.vis[2].id); a <= b {
		t.Fatalf("the second row does not begin after the first: %v %v", a, b)
	}
	h.frame(motionFrames)
	if h.m.arriving(h.m.vis[2].id) != 1 {
		t.Fatal("the rows have not arrived by the motion's end")
	}
}

// An indented row slides a column on its way, and settles in place.
func TestAnIndentedRowSlides(t *testing.T) {
	moving(t)
	h := outlineOfThree(t)
	h.press(">", ">")
	if h.m.sliding(h.m.vis[2].id) != -1 {
		t.Fatal("the row does not start a column back toward where it was")
	}
	h.want(
		"  · Alpha",
		"  ▾ Beta",
		"▌  · Gamma",
	)
	h.frame(motionFrames/2 + 1)
	h.want(
		"  · Alpha",
		"  ▾ Beta",
		"▌   · Gamma",
	)
}

// A row moved settles from the light into the cursor's background.
func TestAMovedRowSettles(t *testing.T) {
	moving(t)
	h := outlineOfThree(t)
	h.press("K")
	id := h.m.vis[1].id
	c := darkPalette
	if got := h.m.settling(id, c.cursor); got == c.cursor {
		t.Fatal("the moved row is not lit")
	}
	h.frame(motionFrames)
	if got := h.m.settling(id, c.cursor); got != "\x1b[48;2;"+strings.Join(strings.Split(strings.TrimSuffix(strings.TrimPrefix(c.cursor, "\x1b[48;2;"), "m"), ";"), ";")+"m" {
		t.Fatalf("the moved row has not settled: %q", got)
	}
	if other := h.m.vis[2].id; h.m.settling(other, "") != "" {
		t.Fatal("the row it passed is lit")
	}
}

// A jump eases the pane toward where it lands over a few frames, the cursor
// already there from the first, and a short move is drawn at once.
func TestAJumpGlides(t *testing.T) {
	glideEvery = time.Millisecond
	t.Cleanup(func() { glideEvery = 0 })
	h := start(t)
	var rows []string
	for i := range 40 {
		rows = append(rows, "Row "+strconv.Itoa(i))
	}
	h.pasteText(strings.Join(rows, "\n"))
	h.press("g", "g")
	h.m.Update(glideMsg{h.m.glideGen, 0})
	first := func() string { return strings.TrimSpace(strings.Split(h.rows(), "\n")[0]) }
	if got := first(); got != "▌ · Row 0" {
		t.Fatalf("top: %q", got)
	}
	h.press("G")
	if h.m.cursor != 39 {
		t.Fatalf("the cursor is not where G put it: %d", h.m.cursor)
	}
	mid := first()
	if mid == "· Row 0" || strings.Contains(h.rows(), "Row 39") {
		t.Fatalf("the first frame does not stand between:\n%s", h.rows())
	}
	for frame := 2; frame <= glideFrames; frame++ {
		h.m.Update(glideMsg{h.m.glideGen, frame})
	}
	h.m.Update(glideMsg{h.m.glideGen, 0})
	if !strings.Contains(h.rows(), "▌ · Row 39") {
		t.Fatalf("the glide does not settle on the cursor:\n%s", h.rows())
	}
}

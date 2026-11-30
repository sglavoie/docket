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

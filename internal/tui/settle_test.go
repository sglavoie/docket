package tui

import (
	"strings"
	"testing"
	"time"
)

func moving(t *testing.T) {
	motionEvery = time.Millisecond
	t.Cleanup(func() { motionEvery = 0 })
}

// frame draws frame of the motion running.
func (h *harness) frame(n int) {
	h.m.Update(motionMsg{h.m.motion.gen, n})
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

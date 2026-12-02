package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestFinishingARowLightsIt(t *testing.T) {
	lit(t)
	h := project(t).wide()
	flash := h.m.colors().flash
	if strings.Contains(h.raw(), flash) {
		t.Fatal("a row is lit before anything is finished")
	}
	h.press("x")
	if !h.m.flashed[h.m.current()] || !strings.Contains(h.raw(), flash) {
		t.Fatalf("a row closed as done is not lit:\n%q", h.raw())
	}
	// The light goes out on its own.
	h.m.Update(flashMsg{h.m.flashGen})
	if strings.Contains(h.raw(), flash) {
		t.Fatal("the light stayed on")
	}
	// Undo, reopening and canceling light nothing.
	h.press("u")
	if len(h.m.flashed) > 0 {
		t.Fatal("an undo lit a row")
	}
	h.press("$", `"canceled"`, "enter")
	if len(h.m.flashed) > 0 {
		t.Fatal("canceling lit a row")
	}
	// A selection finished at once lights every row of it.
	h.press("$", `"open"`, "enter", "gg", "j", "v", "v", "x")
	if len(h.m.flashed) != 2 {
		t.Fatalf("lit %d rows of two", len(h.m.flashed))
	}
}

func TestAFinishedRowSweepsItsGlyphToTheCheck(t *testing.T) {
	lit(t)
	h := project(t).wide()
	accent := h.m.colors().accent
	h.press("x")
	id := h.m.current()
	// The circle fills, then turns to the check, each frame in the accent.
	for frame, glyph := range closeSweep {
		if frame > 0 {
			h.m.Update(sweepMsg{h.m.flashGen, frame + 1})
		}
		if raw := h.raw(); !strings.Contains(raw, accent+glyph) {
			t.Fatalf("frame %d does not draw %s in the accent:\n%q", frame+1, glyph, raw)
		}
	}
	// Once the light is out the check stays, dimmed, as any done row's.
	h.m.Update(flashMsg{h.m.flashGen})
	raw := h.raw()
	if h.m.closeFrame != 0 || strings.Contains(raw, accent+"✓") || strings.Contains(raw, "◉") {
		t.Fatalf("the sweep outlived the light:\n%q", raw)
	}
	if !strings.Contains(raw, h.m.colors().dim+"✓") || h.m.tree.Row(id).Fields["state"] != "done" {
		t.Fatalf("the row is not drawn done:\n%q", raw)
	}
	// A frame from an earlier light, arriving late, draws nothing.
	h.m.Update(sweepMsg{h.m.flashGen, 2})
	if strings.Contains(h.raw(), "◉") {
		t.Fatal("a late frame swept a row no longer lit")
	}
	// A copy lights what it took and sweeps no glyph.
	h.press("yy")
	if h.m.closeFrame != 0 {
		t.Fatal("a copy swept a glyph")
	}
}

// rings reports whether a command, run through its batches, rings the
// terminal's bell. Ticks are left unrun, so nothing waits on a timer.
func rings(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, child := range msg {
			if rings(child) {
				return true
			}
		}
	case tea.RawMsg:
		return msg.Msg == "\a"
	}
	return false
}

func TestFinishingARowRingsTheBellOnlyWhenAsked(t *testing.T) {
	h := project(t).wide()
	finish := func() bool {
		_, cmd := h.m.Update(key("x"))
		h.settle()
		h.m.View()
		return rings(cmd)
	}
	if finish() {
		t.Fatal("the bell rang with DOCKET_BELL unset")
	}
	h.press("u")
	h.m.Bell = true
	if !finish() {
		t.Fatal("finishing a row did not ring the bell")
	}
	// Reopening, undoing and canceling ring nothing.
	if finish() {
		t.Fatal("reopening a row rang the bell")
	}
	_, cmd := h.m.Update(key("u"))
	if rings(cmd) {
		t.Fatal("an undo rang the bell")
	}
}

// A copy lights what it took for a moment, rows beneath included, over the
// selection, and only its own timer puts the light out.
func TestACopyFlashesWhatItTook(t *testing.T) {
	h := work(t)
	c := h.m.colors()
	lit := func() []string {
		var out []string
		for _, l := range strings.Split(h.m.View().Content, "\n") {
			if strings.Contains(l, c.flash) {
				out = append(out, strings.TrimSpace(ansi.Strip(l)))
			}
		}
		return out
	}
	h.press("k", "y", "y")
	if got := lit(); len(got) != 2 || !strings.Contains(got[0], "Beta") || !strings.Contains(got[1], "Fix cache") {
		t.Fatalf("lit after yy on Beta = %q", got)
	}
	stale := h.m.flashGen
	h.press("j", "j", "j", "y", "j")
	if got := lit(); len(got) != 2 || !strings.Contains(got[0], "Fix login") || !strings.Contains(got[1], "Write docs") {
		t.Fatalf("lit after yj = %q", got)
	}
	h.m.Update(flashMsg{stale})
	if len(lit()) != 2 {
		t.Fatal("an earlier copy's timer put out a later copy's light")
	}
	h.m.Update(flashMsg{h.m.flashGen})
	if got := lit(); len(got) != 0 {
		t.Fatalf("still lit after its timer = %q", got)
	}
	if rows := strings.SplitN(h.m.View().Content, "\n", 2)[1]; !strings.Contains(rows, c.cursor) {
		t.Fatal("the cursor is not drawn once the light is out")
	}
}

// A copy inside a row lights the characters it took.
func TestACopyInsideARowFlashesItsSpan(t *testing.T) {
	h := textRow(t, `Call Ann now`)
	h.press("w", "w", "y", "i", "w")
	if h.m.edit.flash != [2]int{5, 8} {
		t.Fatalf("flash = %v", h.m.edit.flash)
	}
	if got := h.m.View().Content; !strings.Contains(got, sgrReverse+"Ann") {
		t.Fatalf("the copied word is not lit:\n%q", got)
	}
	h.m.Update(flashMsg{h.m.flashGen})
	if h.m.edit.flash != [2]int{} || strings.Contains(h.m.View().Content, sgrReverse) {
		t.Fatal("the word is still lit after its timer")
	}
}

// An undo lights the rows it brought back, as a copy lights what it took,
// so what came back is seen.
func TestUndoLightsWhatCameBack(t *testing.T) {
	flashFor = time.Second
	t.Cleanup(func() { flashFor = 0 })
	h := project(t)
	h.press("d", "d", "u")
	if !h.m.flashed[h.m.vis[h.m.cursor].id] {
		t.Fatalf("the row brought back is not lit: %v", h.m.flashed)
	}
	if raw := h.m.View().Content; !strings.Contains(raw, darkPalette.flash) {
		t.Fatalf("no row is drawn lit:\n%q", raw)
	}
	h.m.Update(flashMsg{h.m.flashGen})
	if len(h.m.flashed) != 0 {
		t.Fatal("the light stays")
	}
}

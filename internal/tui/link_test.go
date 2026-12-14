package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLinkPickerListsMatchesAboveThePrompt(t *testing.T) {
	h := places(t)
	h.press("f", `"bread"`, "enter", "L", `"milk"`)
	items := []string{"Buy milk (Alpha › Heading)", "Sell milk (Alpha › Heading)"}
	h.wantList(items, items[0])
	if got := h.bottom(); got != "Link to › milk" {
		t.Fatalf("prompt = %q", got)
	}
	h.press("down")
	h.wantList(items, items[1])
	h.press("up")
	h.wantList(items, items[0])
	h.press("x")
	h.wantList(nil, "")
	if got := h.bottom(); !strings.Contains(got, "nothing matches") {
		t.Fatalf("prompt = %q", got)
	}
	h.press("backspace", "down", "enter")
	h.wantList(nil, "")
	h.want("▌ ○ Buy bread → Sell milk")
}

func TestLinkPickerScrollsWithinThePane(t *testing.T) {
	h := countOutline(t, 5)
	h.press("G", "A").pasteText(strings.Repeat(" extra", 15)).press("esc", "gg")
	h.m.Update(tea.WindowSizeMsg{Width: 76, Height: 5})
	side, header := h.side(), h.header()
	h.press("L", `"task"`)
	h.wantList([]string{"Task 00 (Project)", "Task 01 (Project)", "Task 02 (Project)"}, "Task 00 (Project)")
	h.press("down", "down", "down")
	h.wantList([]string{"Task 01 (Project)", "Task 02 (Project)", "Task 03 (Project)"}, "Task 03 (Project)")
	if h.side() != side || h.header() != header {
		t.Fatal("the link picker covered the sidebar or header")
	}
	h.press("esc")
	h.wantList(nil, "")
}

func TestARowLinksToAnother(t *testing.T) {
	h := places(t)
	h.press("f", `"bread"`, "enter", "o", `"Eggs"`, "esc", "k")
	steps := len(h.m.undo)
	h.press("g", "l")
	if !strings.HasPrefix(h.status(), "this row has no link") {
		t.Fatalf("status = %q", h.status())
	}
	h.press("L", `"buy m"`, "enter")
	h.want("▌ ○ Buy bread → Buy milk", "  ○ Eggs")
	if h.status() != "linked to Buy milk: gl follows it" || len(h.m.undo) != steps+1 {
		t.Fatalf("status = %q", h.status())
	}
	// A link is made again with the dot.
	h.press("j", ".", "k")
	h.want("▌ ○ Buy bread → Buy milk", "  ○ Eggs → Buy milk")
	h.press("g", "l")
	h.want("▌ ○ Buy milk ← 2", "  ○ Sell milk")
	if h.header() != "Alpha › Heading  · 2 to do" {
		t.Fatalf("header = %q", h.header())
	}
	// Two rows link here, so gL names the filter that lists them.
	h.press("g", "L")
	if h.status() != "2 rows link here: /&. lists them" {
		t.Fatalf("status = %q", h.status())
	}
	// The link reads as the row reads now, and following it was a jump.
	h.press("A", `" today"`, "esc", "ctrl+o")
	h.want("▌ ○ Buy bread → Buy milk today", "  ○ Eggs → Buy milk today")
	h.press("j", "L", `"eggs"`, "enter")
	if h.status() != "a row cannot link to itself" {
		t.Fatalf("status = %q", h.status())
	}
	// A blank Link to offers none, which takes the link off.
	h.press("L")
	h.wantList([]string{"none", "Alpha", "Beta", "Alpha › Heading"}, "none")
	h.press("enter")
	h.want("  ○ Buy bread → Buy milk today", "▌ ○ Eggs")
	// A link to a row that is gone says so.
	h.press("k", "g", "l", "d", "d", "ctrl+o")
	h.want("▌ ○ Buy bread → gone", "  ○ Eggs")
	h.press("g", "l")
	if h.status() != "the linked row is gone" {
		t.Fatalf("status = %q", h.status())
	}
	h.press("u")
	h.want("▌ ○ Buy bread → Buy milk today", "  ○ Eggs")
}

func TestALinkedRowLeadsBack(t *testing.T) {
	h := places(t)
	h.press("f", `"bread"`, "enter", "L", `"buy m"`, "enter")
	h.press("f", `"call"`, "enter")
	// The row linked to names the one row that links to it.
	h.press("f", `"buy m"`, "enter")
	h.want("▌ ○ Buy milk ← Buy bread", "  ○ Sell milk")
	steps := len(h.m.undo)
	h.press("g", "l")
	if h.status() != "this row has no link: L makes one · gL goes back to the row linking here" {
		t.Fatalf("gl without a link = %q", h.status())
	}
	h.press("g", "L")
	h.want("▌ ○ Buy bread → Buy milk")
	if len(h.m.undo) != steps {
		t.Fatal("going back made an undo step")
	}
	// Going back was a jump.
	h.press("ctrl+o")
	h.want("▌ ○ Buy milk ← Buy bread", "  ○ Sell milk")
	// A row with its own link and a way back reaches both.
	h.press("L", `"call"`, "enter", "g", "l")
	if h.header() != "Alpha  · 3 to do" {
		t.Fatalf("header = %q", h.header())
	}
	h.press("ctrl+o", "g", "L")
	h.want("▌ ○ Buy bread → Buy milk")
	h.press("ctrl+o")
	// Once the link is gone, so is the way back.
	h.press("L", "enter", "f", `"bread"`, "enter", "L", "enter")
	h.press("f", `"buy m"`, "enter")
	h.want("▌ ○ Buy milk", "  ○ Sell milk")
	h.press("g", "L")
	if h.status() != "no row links here: L on another row makes one" {
		t.Fatalf("status = %q", h.status())
	}
}

func TestARowLinkOpensItsRowWhereverItWent(t *testing.T) {
	h := places(t)
	h.press("f", `"buy m"`, "enter", "g", "y")
	link := strings.TrimSuffix(strings.TrimPrefix(h.status(), "copied "), ": f opens it, as does Docket.app")
	if !strings.HasPrefix(link, "docket://row/") || strings.Contains(link, " ") {
		t.Fatalf("status = %q", h.status())
	}
	steps := len(h.m.undo)
	// Renamed and moved, with a twin of its old name left behind.
	h.press("A", `" now"`, "esc", "m", `"beta"`, "enter")
	h.press("f", `"call"`, "enter", "o", `"Buy milk"`, "esc")
	h.press("f", `"`+link+`"`)
	h.wantList([]string{"Buy milk now (Beta)"}, "Buy milk now (Beta)")
	h.press("enter")
	h.want("  ○ Buy bread", "▌ ○ Buy milk now")
	h.press("ctrl+o")
	h.want("  ▾ Heading: ───── 0/1", "    ○ Sell milk", "  ○ Call Ann", "▌ ○ Buy milk")
	if len(h.m.undo) != steps+3 {
		t.Fatalf("undo steps = %d, want %d", len(h.m.undo), steps+3)
	}
	// A link that is not whole, or names no row here, says so and opens nothing.
	h.press("f", `"docket://row/"`, "enter")
	if !strings.Contains(h.bottom(), "not a row link: one reads docket://row/<id>") {
		t.Fatalf("prompt = %q", h.bottom())
	}
	h.press("esc", "f", `"docket://row/0123456789"`, "enter")
	if !strings.Contains(h.bottom(), "no row has this link in this outline") {
		t.Fatalf("prompt = %q", h.bottom())
	}
	h.press("esc")
	h.want("  ▾ Heading: ───── 0/1", "    ○ Sell milk", "  ○ Call Ann", "▌ ○ Buy milk")
}

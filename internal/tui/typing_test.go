package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestSigilsAreColouredAsTheyAreTyped(t *testing.T) {
	h := work(t)
	h.press("o", `"Ship @fri #v2 $doing ! @firday #123 \#lit plain"`)
	raw := h.m.View().Content
	for _, w := range []string{"@fri", "#v2", "$doing", "!"} {
		if !strings.Contains(raw, darkPalette.accent+w+sgrReset) {
			t.Errorf("%s is not shown as a sigil:\n%q", w, raw)
		}
	}
	// A word that starts like a sigil and cannot be read is flagged: it
	// will stay in the text.
	for _, w := range []string{"@firday", "#123"} {
		if !strings.Contains(raw, darkPalette.warn+w+sgrReset) {
			t.Errorf("%s is not flagged as unread:\n%q", w, raw)
		}
	}
	for _, w := range []string{`\#lit`, "plain", "Ship"} {
		if strings.Contains(raw, darkPalette.accent+w) || strings.Contains(raw, darkPalette.warn+w) {
			t.Errorf("%s is coloured:\n%q", w, raw)
		}
	}
	// The note mark is a sigil only where it leads the line.
	for _, surface := range []string{surfaceRow, askCapture} {
		spans := h.m.styler(surface)("// call Bob // later")
		var marks []string
		for _, s := range spans {
			if s.text == sigil.NoteMark {
				marks = append(marks, s.style)
			}
		}
		if len(marks) != 2 || marks[0] != h.m.colors().accent || marks[1] != "" {
			t.Errorf("%s: note marks styled %q", surface, marks)
		}
	}
	if spans := h.m.styler(askFilter)("// x"); len(spans) > 0 && spans[0].style == h.m.colors().accent {
		t.Error("a filter does not read the note mark")
	}
}

func TestTheRightArrowCompletesASigil(t *testing.T) {
	h := work(t)
	// #bug is used three times and #docs once, so #bug is offered first.
	// The tags it could become hang under the word, over the rows below,
	// each with how many rows carry it.
	h.press("o", `"Tidy #"`)
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"▌   ○ Tidy #",
		"  ▾ Alpha   bug   3",
		"    ○ Fix l docs  1 ug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	if !strings.HasSuffix(h.status(), "→ completes") {
		t.Fatalf("status = %q", h.status())
	}
	if got := string(h.m.edit.buf); got != "Tidy #" {
		t.Fatalf("the suggestion was typed for me: %q", got)
	}
	h.press(`"d"`, "right", `" $wa"`, "right", `" @to"`, "right", "esc")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"▌   ◔ Tidy @today #docs",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)

	// With nothing to offer, or the caret inside the line, the arrow moves.
	h.press("A", "right", "left", "left", "right", `"X"`, "esc", "u")
	h.press("A", `" #zz"`, "right", "esc")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"▌   ◔ Tidy @today #docs #zz",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestPromptsColourAndCompleteInTheirOwnGrammar(t *testing.T) {
	h := work(t)

	// Stamp: the line is sigils only, so a plain word is flagged too.
	h.press("#", `"d"`, "right", `" oops -#b"`)
	raw := h.m.View().Content
	if !strings.Contains(raw, darkPalette.accent+"#docs"+sgrReset) || !strings.Contains(raw, darkPalette.warn+"oops"+sgrReset) {
		t.Fatalf("stamp line is not coloured:\n%q", raw)
	}
	if !strings.HasPrefix(h.bottom(), "Stamp › #docs oops -#b ") {
		t.Fatalf("stamp line = %q", h.bottom())
	}
	h.wantList([]string{"bug  3"}, "")
	h.press("esc")

	// Filter: completing a term narrows the pane at once.
	h.press("/", `"$"`, "tab", `" -#d"`, "right")
	if h.m.at.query != "$open -#docs" {
		t.Fatalf("query = %q", h.m.at.query)
	}
	h.press("esc")

	// Tab walks the values a sigil could become, and back to what was typed;
	// with nothing to complete it does nothing. Ctrl+T alone switches the
	// shape, so a Tab pressed once too often never flattens the pane.
	walk := func(keys []string, want string, switched bool) {
		t.Helper()
		was := h.m.at.flat
		h.press("/")
		h.press(keys...)
		if h.m.at.query != want || h.m.at.flat != (was != switched) {
			t.Fatalf("after %q: query %q, shape switched %t; want %q, %t", keys, h.m.at.query, h.m.at.flat != was, want, switched)
		}
		h.press("esc")
	}
	walk([]string{`"$d"`, "tab"}, "$doing", false)
	walk([]string{`"$d"`, "tab", "tab"}, "$done", false)
	walk([]string{`"$d"`, "tab", "tab", "tab"}, "$dodged", false)
	walk([]string{`"$d"`, "tab", "tab", "tab", "tab"}, "$d", false)
	walk([]string{`"$d"`, "shift+tab"}, "$dodged", false)
	walk([]string{`"$next|w"`, "tab"}, "$next|waiting", false) // the only value, finished at once
	walk([]string{`"$next|w"`, "tab", "tab"}, "$next|waiting", false)
	walk([]string{`"$next|w"`, "tab", "ctrl+t"}, "$next|waiting", true)
	walk([]string{`"$d"`, "ctrl+t"}, "$d", true)                       // the switch, even mid-sigil
	walk([]string{`"$d"`, "tab", "backspace", "tab"}, "$doing", false) // typing ends the walk
	walk([]string{"tab", `"word"`, "tab"}, "word", false)
	walk([]string{"ctrl+t", `"word"`}, "word", true)
	h.press("/", `"@to"`)
	if !strings.Contains(h.bottom(), "Tab completes") {
		t.Fatalf("hint = %q", h.bottom())
	}
	h.press("esc")

	// The values appear above the line while typing. Tab starts the walk,
	// reversing the written value, and the arrows continue it.
	ds := []string{"doing", "done", "dodged"}
	h.press("/", `"$d"`)
	h.wantList(ds, "")
	h.press("tab")
	h.wantList(ds, "doing")
	h.press("down")
	h.wantList(ds, "done")
	if h.m.at.query != "$done" {
		t.Fatalf("query = %q", h.m.at.query)
	}
	h.press("ctrl+n")
	h.wantList(ds, "dodged")
	h.press("ctrl+n")
	h.wantList(ds, "")
	h.press("up", "up")
	h.wantList(ds, "done")
	h.press("backspace")
	h.wantList([]string{"done"}, "")
	h.press("esc")
	h.press("/", `"$d"`, "tab").pasteText(" @to")
	h.wantList([]string{"today", "tomorrow"}, "")
	h.press("tab")
	if h.m.at.query != "$doing @today" {
		t.Fatalf("completion after paste = %q", h.m.at.query)
	}
	h.press("esc")
	h.press("/", `"$next|w"`, "tab") // one value lists nothing
	h.wantList(nil, "")
	h.press("esc")
	h.press("esc", "/", `"#do"`, "right")
	h.want(h.edge("▌ ○ Write docs", "@fri #docs · Alpha"))
	h.press("esc", "/", `"@ov"`, "right", `" @nope"`)
	raw = h.m.View().Content
	if !strings.Contains(raw, darkPalette.accent+"@overdue"+sgrReset) || !strings.Contains(raw, darkPalette.warn+"@nope"+sgrReset) {
		t.Fatalf("filter line is not coloured:\n%q", raw)
	}
	h.press("esc")

	// Capture: a %name is seen to resolve, or not, before Enter.
	h.press("a", `"Call back %alp"`)
	if !strings.HasSuffix(h.bottom(), "files in Alpha") || !strings.Contains(h.m.View().Content, darkPalette.accent+"%alp"+sgrReset) {
		t.Fatalf("capture line = %q", h.bottom())
	}
	h.press(`"x"`)
	if !strings.HasSuffix(h.bottom(), "files in Inbox · %alpx didn’t match") || !strings.Contains(h.m.View().Content, darkPalette.warn+"%alpx"+sgrReset) {
		t.Fatalf("capture line = %q", h.bottom())
	}
	h.press("backspace", "backspace", "backspace", "backspace", "backspace", "esc")
}

func TestLongCaptureKeepsItsDestinationAndCompletionsVisible(t *testing.T) {
	h := start(t)
	h.pasteText("Docket\n\tLaunch:\n\t\tExisting #docs")
	draft := strings.Repeat("Café release details ", 6)
	h.press("a").pasteText(draft + "%launch #do")
	for _, width := range []int{40, 76, 100} {
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: 12})
		lines := h.lines()
		popup := len(lines) - 2
		if strings.Contains(lines[popup], "→ Docket › Launch") {
			popup--
		} else if width == 40 || !strings.Contains(lines[len(lines)-1], "files in Docket › Launch") {
			t.Fatalf("no destination at %d columns:\n%s", width, strings.Join(lines, "\n"))
		}
		if !strings.Contains(lines[popup], "docs") {
			t.Fatalf("capture at %d columns:\n%s", width, strings.Join(lines, "\n"))
		}
		caret := h.m.View().Cursor
		if caret == nil || caret.Y != len(lines)-1 || caret.X >= width {
			t.Fatalf("caret at %d columns = %+v", width, caret)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > width {
				t.Fatalf("capture exceeds %d columns: %q", width, line)
			}
		}
	}
	h.press("tab", "enter")
	if got := h.bottom(); !strings.HasSuffix(got, "added to Docket › Launch") {
		t.Fatalf("capture receipt = %q", got)
	}

	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	h.pasteText(draft + "%launhc")
	lines := h.lines()
	if got := lines[len(lines)-2]; !strings.Contains(got, "→ Inbox · %launhc didn’t match") {
		t.Fatalf("unmatched destination = %q", got)
	}
	h.press("enter", "esc", "f", "enter")
	if got := h.on(); got != draft+"%launhc" {
		t.Fatalf("captured text = %q", got)
	}
}

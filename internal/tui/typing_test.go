package tui

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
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
	h.want("▌ ○ Write docs @fri #docs · Alpha")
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

func TestEnterSplitsAndBackspaceJoins(t *testing.T) {
	// Check fields and positions, including absence of a deletion marker;
	// Modified is intentionally not compared because undo is another write.
	type rowState struct {
		parent, pos string
		fields      map[string]string
	}
	snapshot := func(h *harness) map[string]rowState {
		rows := map[string]rowState{}
		var visit func(string)
		visit = func(parent string) {
			for _, id := range h.m.tree.Children(parent) {
				r := h.m.tree.Row(id)
				rows[id] = rowState{r.Parent, r.Pos, maps.Clone(r.Fields)}
				visit(id)
			}
		}
		visit("")
		return rows
	}
	restored := func(t *testing.T, h *harness, before map[string]rowState) {
		t.Helper()
		if got := snapshot(h); !reflect.DeepEqual(got, before) {
			t.Fatalf("rows = %#v; want %#v", got, before)
		}
	}
	t.Run("literal split and whole undo", func(t *testing.T) {
		h := start(t)
		h.press("o", `"Café Ship #bug $doing !"`, "esc")
		id := h.m.current()
		before, steps := snapshot(h), len(h.m.undo)
		h.press("A", "ctrl+a", "right", "right", "right", "right", "right", "enter")
		e := h.m.edit
		if e == nil || e.caret != 0 || string(e.buf) != "Ship ! #bug $doing" || h.m.tree.Row(id).Text() != "Café" {
			t.Fatalf("split: editor=%+v, original=%+v", e, h.m.tree.Row(id))
		}
		h.press("esc")
		h.want("  · Café", "▌ ● Ship ! #bug")
		if len(h.m.undo) != steps+1 {
			t.Fatal("split was not one undo step")
		}
		h.press("u")
		restored(t, h, before)
		h.press("ctrl+r")
		h.want("  · Café", "▌ ● Ship ! #bug")
	})
	t.Run("split then backspace", func(t *testing.T) {
		h := start(t)
		h.press("o", `"First Second"`, "esc")
		before := snapshot(h)
		h.press("A", "ctrl+a")
		for range 6 {
			h.press("right")
		}
		h.press("enter")
		fresh := h.m.edit.row
		h.press("backspace")
		if h.m.tree.Row(fresh) != nil || string(h.m.edit.buf) != "First Second" || h.m.edit.caret != 5 {
			t.Fatalf("joined editor = %+v", h.m.edit)
		}
		h.press("esc")
		restored(t, h, before)
		h.press("u")
		restored(t, h, before)
	})
	t.Run("existing join fields and undo survive reopen", func(t *testing.T) {
		h := start(t).wide()
		h.press("o", `"First #old $open"`, "enter", `"Second #new $waiting @fri !"`, "esc")
		second := h.m.current()
		first := h.m.vis[h.m.cursor-1].id
		before, steps := snapshot(h), len(h.m.undo)
		h.press("A", "ctrl+a", "backspace")
		if h.m.edit.row != first || h.m.edit.caret != len([]rune("First $open #old")) || !h.m.tree.Row(second).Deleted() {
			t.Fatalf("join editor = %+v", h.m.edit)
		}
		h.press("esc")
		h.want("▌ ◔ First Second ! @fri #old #new")
		fields := h.m.tree.Row(first).Fields
		if fields[sigil.FieldState] != sigil.Waiting || fields[sigil.FieldTags] != "old new" || fields[sigil.FieldDue] != "2026-11-20" || fields[sigil.FieldFlag] != "1" {
			t.Fatalf("joined fields = %v", fields)
		}
		if len(h.m.undo) != steps+1 {
			t.Fatal("join was not one undo step")
		}
		h = reopen(t, h)
		h.press("u")
		restored(t, h, before)
		if _, found := h.m.tree.Row(second).Fields[outline.FieldDeleted]; found {
			t.Fatal("undo kept deletion marker")
		}
	})
	t.Run("fresh join undo", func(t *testing.T) {
		h := project(t)
		before, steps := snapshot(h), len(h.m.undo)
		h.press("o", `"More #new $doing"`)
		fresh := h.m.edit.row
		h.press("ctrl+a", "backspace", "esc")
		if h.m.tree.Row(fresh) != nil {
			t.Fatal("fresh joined row was not forgotten")
		}
		h.want("  ▾ Project", "    ○ First", "▌   ● Second More #new")
		if len(h.m.undo) != steps+1 {
			t.Fatal("fresh join was not one undo step")
		}
		h.press("u")
		restored(t, h, before)
	})
	t.Run("displayed predecessor rather than sibling", func(t *testing.T) {
		h := start(t)
		h.press("o", `"Parent"`, "enter", "tab", `"Child"`, "enter", "shift+tab", `"Next"`, "esc")
		before := snapshot(h)
		h.press("A", "ctrl+a", "backspace", "esc")
		h.want("  ▾ Parent", "▌   ○ Child Next")
		h.press("u")
		restored(t, h, before)
	})
	t.Run("split placement open and folded parent", func(t *testing.T) {
		h := start(t)
		h.press("o", `"First Second"`, "enter", "tab", `"Child"`, "esc", "k")
		before := snapshot(h)
		for _, folded := range []bool{false, true} {
			if folded {
				h.press("h")
			}
			h.press("A", "ctrl+a")
			for range 6 {
				h.press("right")
			}
			h.press("enter", "esc")
			if folded {
				h.want("  ▸ First +1", "▌ · Second")
			} else {
				h.want("  ▾ First", "▌   ○ Second", "    ○ Child")
			}
			h.press("u")
			restored(t, h, before)
		}
	})
	t.Run("children and first row refuse silently", func(t *testing.T) {
		h := project(t)
		h.press("k", "o", `"Parent"`, "enter", "tab", `"Child"`, "esc", "k")
		for _, first := range []bool{false, true} {
			if first {
				h.press("esc", "g", "g")
			}
			h.press("A", "ctrl+a")
			before, steps, ed := snapshot(h), len(h.m.undo), *h.m.edit
			h.press("backspace")
			restored(t, h, before)
			if !reflect.DeepEqual(*h.m.edit, ed) || len(h.m.undo) != steps || h.msg() != "" {
				t.Fatal("refusal changed editor or history")
			}
		}
	})
	t.Run("blank fresh disappears", func(t *testing.T) {
		h := project(t)
		before, steps := snapshot(h), len(h.m.undo)
		h.press("o")
		fresh := h.m.edit.row
		h.press("backspace")
		restored(t, h, before)
		if h.m.edit != nil || h.m.tree.Row(fresh) != nil || len(h.m.undo) != steps {
			t.Fatal("blank fresh row did not disappear cleanly")
		}
	})
	for _, view := range []string{"list", "filter"} {
		t.Run(view+" refuses both operations", func(t *testing.T) {
			h := start(t)
			h.press("o", `"First #match $waiting"`, "enter", `"Second #match $waiting"`, "esc")
			if view == "list" {
				h.press("f", `"Waiting"`, "enter")
				if h.m.at.list == "" {
					t.Fatal("fixture is not a list")
				}
			} else {
				h.press("/", `"#match"`, "enter")
				if h.m.at.query == "" {
					t.Fatal("fixture is not a filter")
				}
			}
			h.press("G")
			if h.m.cursor == 0 {
				t.Fatal("fixture has no visible predecessor")
			}
			before, steps := snapshot(h), len(h.m.undo)
			h.press("A", "ctrl+a", "right", "enter")
			restored(t, h, before)
			if h.m.edit != nil || len(h.m.undo) != steps {
				t.Fatal("Enter split or failed to keep row")
			}
			h.press("A", "ctrl+a")
			ed, drawn := *h.m.edit, h.rows()
			h.press("backspace")
			restored(t, h, before)
			if !reflect.DeepEqual(*h.m.edit, ed) || h.rows() != drawn || len(h.m.undo) != steps || h.msg() != "" {
				t.Fatal("Backspace changed editor, rows or undo")
			}
		})
	}
	t.Run("endpoint enter behavior", func(t *testing.T) {
		h := start(t)
		h.press("o", `"First"`, "esc")
		before := snapshot(h)
		h.press("A", "ctrl+a", "enter", "A", "enter")
		restored(t, h, before)
		if h.m.edit != nil {
			t.Fatal("existing endpoint created a row")
		}
		h.press("o", `"Second"`, "ctrl+a", "enter")
		if h.m.edit == nil || !h.m.edit.fresh || len(h.m.edit.buf) != 0 {
			t.Fatal("fresh endpoint did not chain")
		}
	})
	t.Run("fresh split and repeated split share undo", func(t *testing.T) {
		h := start(t)
		before, steps := snapshot(h), len(h.m.undo)
		h.press("o", `"One Two Three"`, "ctrl+a")
		for range 4 {
			h.press("right")
		}
		h.press("enter")
		for range 4 {
			h.press("right")
		}
		h.press("enter", "esc")
		h.want("  · One", "  · Two", "▌ · Three")
		if len(h.m.undo) != steps+1 {
			t.Fatal("fresh splits made multiple undo steps")
		}
		h.press("u")
		restored(t, h, before)
	})
	t.Run("first leaf has no predecessor", func(t *testing.T) {
		h := start(t)
		h.press("o", `"Only"`, "esc", "A", "ctrl+a")
		before, steps, ed := snapshot(h), len(h.m.undo), *h.m.edit
		h.press("backspace")
		restored(t, h, before)
		if !reflect.DeepEqual(*h.m.edit, ed) || len(h.m.undo) != steps || h.msg() != "" {
			t.Fatal("first leaf changed")
		}
	})
	t.Run("join save failure restores both rows", func(t *testing.T) {
		h := project(t)
		before, steps := snapshot(h), len(h.m.undo)
		h.m.backend = &flaky{Backend: h.m.backend, fail: true}
		h.press("A", "ctrl+a", "backspace", "esc")
		restored(t, h, before)
		if len(h.m.undo) != steps || !strings.Contains(h.msg(), "disk full") {
			t.Fatal("failed join changed history or hid error")
		}
	})
	t.Run("paste after split remains one undo", func(t *testing.T) {
		h := start(t)
		h.press("o", `"First Second"`, "esc")
		before, steps := snapshot(h), len(h.m.undo)
		h.press("A", "ctrl+a")
		for range 6 {
			h.press("right")
		}
		h.press("enter")
		h.m.Update(tea.PasteMsg{Content: "More\nLast"})
		if len(h.m.undo) != steps+1 {
			t.Fatal("paste broke split undo")
		}
		h.press("u")
		restored(t, h, before)
	})
}

// wantList checks the completions listed above the bottom line, top to
// bottom, and which is reversed as the one written; none for an empty want.
func (h *harness) wantList(items []string, chosen string) {
	h.t.Helper()
	lines := h.lines()
	raw := strings.Split(h.m.View().Content, "\n")
	if len(items) == 0 {
		if strings.Contains(strings.Join(raw[:len(raw)-1], "\n"), sgrReverse+sgrBold) {
			h.t.Fatalf("a list is shown:\n%s", strings.Join(lines, "\n"))
		}
		return
	}
	at := len(lines) - 1 - len(items)
	for i, it := range items {
		if !strings.Contains(lines[at+i], " "+it+" ") {
			h.t.Fatalf("list row %d is %q, want %q:\n%s", i, lines[at+i], it, strings.Join(lines, "\n"))
		}
		if reversed := strings.Contains(raw[at+i], sgrReverse+sgrBold+" "+it+" "); reversed != (it == chosen) {
			h.t.Fatalf("%q reversed %t, want %t", it, reversed, it == chosen)
		}
	}
}

func TestALongListScrollsToWhatIsWritten(t *testing.T) {
	// A short pane shows as many as fit below its header.
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 6})
	h.press("/", `"$"`)
	values, _, _ := h.m.valueList(&h.m.ask.ed, askFilter)
	if len(values) < 6 {
		t.Fatalf("only %d values", len(values))
	}
	h.wantList(values[:4], "")
	h.press("tab")
	h.wantList(values[:4], values[0])
	h.press("tab", "tab", "tab", "tab")
	h.wantList(values[1:5], values[4])
	h.press("shift+tab", "shift+tab", "shift+tab", "shift+tab", "shift+tab", "shift+tab")
	h.wantList(values[len(values)-4:], values[len(values)-1])
}

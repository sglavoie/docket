package tui

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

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

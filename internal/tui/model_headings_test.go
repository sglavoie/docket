package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestHeadingsNotesAndFoldedTasks(t *testing.T) {
	h := project(t)
	h.press("o", `"Later:"`, "enter", "tab", `"Idea"`, "enter", `"a plain remark $note"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ▾ Later: ───── 0/1",
		"      ○ Idea",
		"▌     · a plain remark",
	)
	// A folded task keeps its state glyph and counts what it hides.
	h.press(">", ">", "h", "h")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"    ○ Second",
		"    ▾ Later: ───── 0/1",
		"▌     ○ Idea +1",
	)
}

func TestOverdueAndTodayAreColouredUntilTheRowCloses(t *testing.T) {
	h := project(t)
	h.press("o", `"Late @2026-11-10"`, "enter", `"Now @today"`, "esc")
	raw := h.m.View().Content
	if !strings.Contains(raw, darkPalette.alert+sgrBold+"@Nov 10") || !strings.Contains(raw, darkPalette.warn+"@today") {
		t.Fatalf("deadlines are not coloured:\n%q", raw)
	}
	h.press("x", "k", "x")
	raw = h.m.View().Content
	if strings.Contains(raw, darkPalette.alert) || strings.Contains(raw, darkPalette.warn) {
		t.Fatalf("a closed row still raises an alarm:\n%q", raw)
	}
}

// The alert colour is kept for alarms, so a flag is bold in the warning
// colour and a flagged row raises none.
func TestAFlagIsNoAlarm(t *testing.T) {
	h := project(t)
	h.press("!")
	raw := h.m.View().Content
	if !strings.Contains(raw, darkPalette.warn+sgrBold+"!") || strings.Contains(raw, darkPalette.alert) {
		t.Fatalf("a flag is drawn as an alarm:\n%q", raw)
	}
}

func TestARowUnderATaskIsATask(t *testing.T) {
	for _, state := range []string{"open", "doing", "waiting", "done", "canceled", "parked"} {
		t.Run("parent "+state, func(t *testing.T) {
			h := project(t)
			h.press("$", `"`+state+`"`, "enter", "o", `"Detail"`, "tab", "esc")
			if got := h.rows(); !strings.Contains(got, "▌     ○ Detail") {
				t.Fatalf("child should draw as an open task:\n%s", got)
			}
			h.press("A")
			if got := string(h.m.edit.buf); got != "Detail" {
				t.Fatalf("subtask edit line = %q", got)
			}
			h.press("esc", "I", `"// "`, "esc", "A")
			if got := string(h.m.edit.buf); got != "// Detail" {
				t.Fatalf("note edit line = %q", got)
			}
			h.press("esc")
			if got := h.rows(); !strings.Contains(got, "▌     · Detail") {
				t.Fatalf("explicit note keeps a state glyph:\n%s", got)
			}
			h.press("I", `"Some "`, "esc")
			if got := h.m.tree.Row(h.m.current()).Fields; got["text"] != "Some Detail" || got["state"] != "" {
				t.Fatalf("I on a note should type after its mark: %v", got)
			}
			h.press("c", "c", `"Other"`, "esc")
			if got := h.m.tree.Row(h.m.current()).Fields; got["text"] != "Other" || got["state"] != "" {
				t.Fatalf("cc on a note should keep it a note: %v", got)
			}
		})
	}

	t.Run("children of notes are tasks", func(t *testing.T) {
		for _, parent := range []string{"Heading:", "Plain note $note"} {
			h := project(t)
			h.press("o", `"`+parent+`"`, "enter", "tab", `"Child"`, "esc")
			if got := h.rows(); !strings.Contains(got, "▌     ○ Child") {
				t.Fatalf("child of %q should be a task:\n%s", parent, got)
			}
		}
		h := start(t)
		h.press("a", `"Inbox task"`, "esc", "f", `"Inbox"`, "enter")
		h.want("▌ ○ Inbox task")
	})

	t.Run("existing state survives moves edits and restart", func(t *testing.T) {
		h := project(t)
		id := h.m.current()
		h.press("A", "tab", "esc") // Rendered as a task before moving under First.
		h.want("  ▾ Project", "    ○ First", "▌     ○ Second")
		h = open(t, h.path)
		h.m.seek(id)
		h.press("A")
		if got := string(h.m.edit.buf); got != "Second" {
			t.Fatalf("stored task after restart = %q", got)
		}
		h.press("esc", "<", "<", ">", ">")
		h.want("  ▾ Project", "    ○ First", "▌     ○ Second")
		h = project(t) // The restart harness reuses fixture IDs; create new rows in a new database.
		h.press("o", "tab", `"// Note"`, "esc", "A", "shift+tab", "esc", "A")
		if got := string(h.m.edit.buf); got != "// Note" {
			t.Fatalf("existing note changed when outdented during editing: %q", got)
		}
	})

	for _, tc := range []struct{ paste, line, state, glyph string }{
		{"[ ] child", "child $open", "open", "○"},
		{"[x] child", "child $done", "done", "✓"},
		{"- [ ] child", "child $open", "open", "○"},
		{"* [X] child", "child $done", "done", "✓"},
		{"+ [ ] child $done", "child $done $open", "open", "○"},
		{"• [x] child $open", "child $open $done", "done", "✓"},
	} {
		t.Run("paste "+tc.paste, func(t *testing.T) {
			h := project(t)
			h.press("o", "tab")
			id, steps := h.m.edit.row, len(h.m.undo)
			h.m.Update(tea.PasteMsg{Content: tc.paste})
			if h.m.edit == nil || h.m.edit.row != id || string(h.m.edit.buf) != tc.line || len(h.m.undo) != steps {
				t.Fatal("single checkbox paste must normalize in the same open editor")
			}
			h.press("esc")
			fields := h.m.tree.Row(id).Fields
			if fields["text"] != "child" || fields["state"] != tc.state {
				t.Fatalf("pasted fields = %v", fields)
			}
			h.want("  ▾ Project", "    ○ First", "    ○ Second", "▌     "+tc.glyph+" child")
			h.press("u")
			h.want("  ▾ Project", "    ○ First", "▌   ○ Second")
		})
	}

	t.Run("ordinary insertion keeps spaces at the caret", func(t *testing.T) {
		h := project(t)
		h.press("A", "ctrl+a", "right")
		h.m.Update(tea.PasteMsg{Content: "  plain   text  "})
		if got := string(h.m.edit.buf); got != "S  plain   text  econd" {
			t.Fatalf("ordinary paste buffer = %q", got)
		}
		h.press("esc")
	})
}

func TestCaptureUsesTheDestinationDefault(t *testing.T) {
	h := start(t)
	h.press("o", `"Task $open"`, "esc", "a", `"Detail %Task"`, "esc", "f", `"Task"`, "enter")
	h.want("▌ ○ Detail")
	h.press("A")
	if got := string(h.m.edit.buf); got != "Detail" {
		t.Fatalf("captured child of task = %q", got)
	}
	h.press("esc", "a", `"// Aside %Task"`, "esc")
	h.want("▌ ○ Detail", "  · Aside")
}

// outlineToGather is a project of five rows, one holding a child, and a
// second project with one task.
func outlineToGather(t *testing.T) *harness {
	h := start(t)
	h.press("o", `"Alpha"`, "enter", "tab", `"A1 $open"`, "enter", `"A2 $open"`, "enter", "tab", `"A2a $open"`, "enter", "shift+tab", `"A3 $open"`, "enter", `"A4 $open"`, "esc")
	h.press("g", "g", "O", `"Beta"`, "enter", "tab", `"B1 $open"`, "esc")
	return h
}

func TestMoveHereGathersTheSelection(t *testing.T) {
	t.Run("scattered rows gather after the cursor", func(t *testing.T) {
		h := outlineToGather(t)
		h.press("f", `"alpha"`, "enter", "v", "j", "j", "v", "k", "k")
		h.want(
			" ┃○ A1",
			"  ○ A2",
			"▌   ○ A2a",
			" ┃○ A3",
			"  ○ A4",
		)
		h.press("m")
		h.wantList([]string{"here", "Inbox", "Beta", "Alpha"}, "here")
		steps := len(h.m.undo)
		h.press("enter")
		if h.msg() != "moved here" || len(h.m.undo) != steps+1 {
			t.Fatalf("msg = %q, undo steps %d", h.msg(), len(h.m.undo)-steps)
		}
		// The cursor stays on its row, and the selection is kept.
		h.want(
			"  ○ A2",
			"▌   ○ A2a",
			" ┃  ○ A1",
			" ┃  ○ A3",
			"  ○ A4",
		)
		// One undo puts every row back.
		h.press("u")
		h.want(
			"▌┃○ A1",
			"  ○ A2",
			"    ○ A2a",
			" ┃○ A3",
			"  ○ A4",
		)
	})

	t.Run("an open parent takes them as first children", func(t *testing.T) {
		h := outlineToGather(t)
		h.press("f", `"alpha"`, "enter", "v", "j", "j", "j", "v", "k", "k", "k", "m", "enter")
		h.want(
			"▌ ○ A2",
			" ┃  ○ A1",
			" ┃  ○ A4",
			"    ○ A2a",
			"  ○ A3",
		)
	})

	t.Run("a folded parent takes them after it", func(t *testing.T) {
		h := outlineToGather(t)
		h.press("f", `"alpha"`, "enter", "v", "j", "j", "j", "v", "k", "k", "k", "h", "m", "enter")
		h.want(
			"▌ ○ A2 +1",
			" ┃○ A1",
			" ┃○ A4",
			"  ○ A3",
		)
	})

	t.Run("across projects in Projects", func(t *testing.T) {
		h := outlineToGather(t)
		// A2a is selected under A2, so it travels with it.
		h.press("j", "j", "j", "v", "v", "g", "g", "j", "m", "enter")
		h.want(
			"  ▾ Beta",
			"▌   ○ B1",
			" ┃  ○ A2",
			" ┃    ○ A2a",
			"  ▾ Alpha",
			"    ○ A1",
			"    ○ A3",
			"    ○ A4",
		)
		h.press("u")
		h.want(
			"  ▾ Beta",
			"    ○ B1",
			"  ▾ Alpha",
			"    ○ A1",
			"▌┃  ○ A2",
			" ┃    ○ A2a",
			"    ○ A3",
			"    ○ A4",
		)
	})

	t.Run("not offered on or under the selection", func(t *testing.T) {
		h := outlineToGather(t)
		items := []string{"Inbox", "Beta", "Alpha"}
		h.press("f", `"alpha"`, "enter", "j", "v", "m")
		h.wantList(items, "Inbox")
		h.press("esc", "k", "m")
		h.wantList(items, "Inbox")
	})

	t.Run("not offered in a filter or a list, nor without a selection", func(t *testing.T) {
		h := outlineToGather(t)
		items := []string{"Inbox", "Beta", "Alpha"}
		h.press("f", `"alpha"`, "enter", "m")
		h.wantList(items, "Inbox")
		h.press("esc", "/", `"A"`, "enter", "j", "v", "m")
		h.wantList(items, "Inbox")
		h.press("esc", "esc", "esc", "t", "j", "t", "f", `"today"`, "enter", "v", "m")
		h.wantList(items, "Inbox")
	})

	t.Run("typing a name still moves to it", func(t *testing.T) {
		h := outlineToGather(t)
		h.press("f", `"alpha"`, "enter", "v", "j", "m", `"beta"`)
		h.wantList([]string{"Beta"}, "Beta")
		h.wantStatus("Move to › beta")
		h.press("enter")
		if h.msg() != "moved to Beta" {
			t.Fatalf("msg = %q", h.msg())
		}
	})
}

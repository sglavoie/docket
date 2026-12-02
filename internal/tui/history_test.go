package tui

import (
	"strings"
	"testing"
)

func TestUndoAndRedoSayWhatTheyReversed(t *testing.T) {
	h := project(t)
	h.press("x")
	h.press("u")
	h.wantStatus("Undo · Second reopened")
	h.press("ctrl+r")
	h.wantStatus("Redo · Second finished")

	h.press("k", "d", "d")
	h.press("u")
	h.wantStatus("Undo · First restored")
	h.press("ctrl+r")
	h.wantStatus("Redo · First removed")
	h.press("u")

	h.press("J")
	h.press("u")
	h.wantStatus("Undo · First moved")

	h.press("#", `"home"`, "enter", "!")
	h.press("2", "u")
	h.wantStatus("undo: 2 steps")
	h.press("u", "u", "u", "u", "u", "u", "u", "u")
	h.wantStatus("nothing to undo")
}

func TestAFailedSaveChangesNothing(t *testing.T) {
	h := work(t)
	disk := &flaky{Backend: h.m.backend, fail: true}
	h.m.backend = disk
	before := h.rows()
	steps := len(h.m.undo)

	for _, keys := range [][]string{
		{"x"},
		{"o", `"Lost"`, "esc"},
		{"A", `" more"`, "esc"},
		{"d", "d"},
		{"<", "<"},
		{"a", `"Lost too"`, "enter", "enter"},
		{"u"},
	} {
		h.press(keys...)
		if !strings.HasPrefix(h.m.msg, "not saved, nothing changed: disk full") && keys[0] != "a" {
			t.Fatalf("%v: msg = %q", keys, h.m.msg)
		}
		if h.rows() != before {
			t.Fatalf("%v changed the screen:\n%s", keys, h.rows())
		}
	}
	if len(h.m.undo) != steps || len(h.m.tree.Children(inboxID)) != 0 {
		t.Fatal("a failed save left something behind")
	}

	disk.fail = false
	h.press("x")
	h.want(
		"  ▾ Beta",
		"▌   ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestUndoAndRedoSurviveARestart(t *testing.T) {
	h := work(t)
	h.press("x", "j", "j", "d", "d", "u")
	again := reopen(t, h)
	again.press("u")
	again.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	again.press("ctrl+r", "ctrl+r")
	again.want(
		"  ▾ Beta",
		"▌   ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

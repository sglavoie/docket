package tui

import (
	"strings"
	"testing"

	"github.com/sglavoie/docket/internal/outline"
)

func TestTutorReads(t *testing.T) {
	h := start(t).wide()
	lines := readPaste(tutorText)
	// A body line is written under its row after "> " and is no row.
	rows := strings.Count(tutorText, "\n") - strings.Count(tutorText, "\t> ") - strings.Count(tutorText, "\t>\n")
	if len(lines) < 150 || len(lines) != rows {
		t.Fatalf("tutorial has %d parsed rows for %d lines", len(lines), rows)
	}
	for i, line := range lines {
		if i == 0 {
			if line.level != 0 || line.text != "Welcome" {
				t.Fatalf("tutorial root = %+v", line)
			}
		} else if line.level < 1 || line.level > 3 {
			t.Fatalf("stray tutorial line %d: %+v", i+1, line)
		}
		for _, word := range strings.Fields(line.text) {
			for _, span := range h.m.styler(surfaceRow)(word) {
				if span.style == h.m.colors().warn {
					t.Errorf("tutorial line %d warns on %q", i+1, word)
				}
			}
		}
	}
	h.press(":", `"tutor"`, "enter")
	text, n := h.m.writeRows([]string{h.m.at.root})
	if n != len(lines) || text != tutorText {
		t.Fatalf("tutorial does not round-trip through import/export (%d rows):\n%s", n, text)
	}
	if got := h.m.tree.Row(h.m.current()).Text(); got != "Essentials:" || !strings.Contains(h.rows(), "Press j and k") {
		t.Fatalf("tutorial did not open its first exercises: %s", h.rows())
	}
}

func TestTutorStepsHold(t *testing.T) {
	step := func(t *testing.T, prefix string) *harness {
		t.Helper()
		h := start(t).wide()
		h.press(":", `"tutor"`, "enter")
		for range readPaste(tutorText) {
			if strings.HasPrefix(h.m.tree.Row(h.m.current()).Text(), prefix) {
				return h
			}
			h.press("j")
		}
		t.Fatalf("tutorial step %q missing", prefix)
		return nil
	}
	for _, tc := range []struct {
		name, prefix, field, want string
		keys                      []string
	}{
		{"repeat flag", "Press ! here, j then .", "flag", "1", []string{"!", "j", "."}},
		{"sweep close", "Press V then j", "state", "done", []string{"V", "j", "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := step(t, tc.prefix)
			first := h.m.current()
			h.press(tc.keys...)
			second := h.m.current()
			a, b := h.m.tree.Row(first), h.m.tree.Row(second)
			if first == second || a.Parent != b.Parent || b.Fields["state"] == "" || strings.HasSuffix(b.Text(), ":") {
				t.Fatalf("step reached %q instead of a sibling task", b.Text())
			}
			for _, row := range []*outline.Row{a, b} {
				if row.Fields[tc.field] != tc.want {
					t.Errorf("%q: %s = %q, want %q", row.Text(), tc.field, row.Fields[tc.field], tc.want)
				}
			}
			if !strings.Contains(h.rows(), tc.prefix) || !strings.Contains(h.rows(), b.Text()) {
				t.Fatalf("exercise rows disappeared:\n%s", h.rows())
			}
		})
	}
	t.Run("zoom shows a body", func(t *testing.T) {
		h := step(t, "Press Enter on this row to zoom")
		zoomed := h.m.current()
		h.press("enter")
		if h.status() != "k edits its body" {
			t.Fatalf("zoomed in, status says %q", h.status())
		}
		h.press("k")
		if !strings.Contains(h.status(), "in the body") {
			t.Fatalf("k did not step into the body: %q", h.status())
		}
		h.press("esc", "esc")
		if h.m.current() != zoomed {
			t.Fatal("Esc twice did not return to the exercise")
		}
	})
	t.Run("split and join", func(t *testing.T) {
		h := step(t, "Press o and type two words")
		h.press("o", `"two words"`, "left", "enter", "backspace", "esc")
		if got := h.m.tree.Row(h.m.current()).Text(); got != "two word s" {
			t.Fatalf("join should insert a space at the split: %q", got)
		}
	})
	t.Run("read where work was left off", func(t *testing.T) {
		h := step(t, "Press $ then doing and Enter on this row.")
		row := h.m.current()
		h.press("$", `"doing"`, "enter", "R", `"Check the price in paragraph three"`, "enter", "j", "k")
		if h.m.current() != row || !strings.Contains(h.status(), "Check the price in paragraph three") {
			t.Fatalf("return to exercise did not show its note: %q", h.status())
		}
		h.press("$", `"open"`, "enter", "R", "ctrl+u", "enter")
		fields := h.m.tree.Row(row).Fields
		if fields["state"] != "open" || fields[fieldResume] != "" {
			t.Fatalf("exercise cleanup left fields %v", fields)
		}
	})
	t.Run("add a project", func(t *testing.T) {
		h := step(t, "Press f, type Projects and Enter, then H until")
		welcome := h.m.at.root
		tops := len(h.m.tree.Children(""))
		h.press("f", `"Projects"`, "enter")
		for range 8 {
			if h.m.current() == welcome {
				break
			}
			h.press("H")
		}
		if h.m.current() != welcome {
			t.Fatalf("H did not reach Welcome: %q", h.m.tree.Row(h.m.current()).Text())
		}
		h.press("O", `"Garden"`, "esc")
		added := h.m.tree.Row(h.m.current())
		if added.Parent != "" || added.Text() != "Garden" || len(h.m.tree.Children("")) != tops+1 {
			t.Fatalf("O did not add a top-level row: %+v", added)
		}
		if !strings.Contains(h.side(), "Garden") {
			t.Fatalf("the sidebar does not list the new project:\n%s", h.side())
		}
		h.press("u", "ctrl+o")
		if len(h.m.tree.Children("")) != tops || h.m.at.root != welcome {
			t.Fatal("u and Ctrl+O did not restore the outline and return")
		}
	})
	t.Run("focus on an outcome", func(t *testing.T) {
		h := step(t, "Press gw on this outcome")
		row := h.m.current()
		h.press("g", "w", "j", "x", "f", `"This week"`, "enter")
		if h.m.at.list != kindWeek || h.m.current() != row || !strings.Contains(h.rows(), "1/2") {
			t.Fatalf("This week does not show the outcome half done:\n%s", h.rows())
		}
		h.press("ctrl+o")
		if h.m.at.list != "" {
			t.Fatal("Ctrl+O did not return to the tutorial")
		}
		h.press("f", `"This week"`, "enter", "a", `"Learn to sail"`, "enter", "esc")
		if !strings.Contains(h.rows(), "Learn to sail") || h.field("Learn to sail", fieldWeek) == "" {
			t.Fatalf("the captured outcome is not in focus:\n%s", h.rows())
		}
		h = step(t, "Press gm on this row, then Tab")
		row = h.m.current()
		h.press("g", "m", "tab")
		for range 20 {
			if h.m.at.list == kindMonth {
				break
			}
			h.press("k")
		}
		if h.m.at.list != kindMonth {
			t.Fatalf("k did not reach This month:\n%s", h.side())
		}
		h.press("enter", "ctrl+o", "g", "m")
		if h.m.current() != row || h.m.tree.Row(row).Fields[fieldMonth] != "" || strings.Contains(h.side(), "This month") {
			t.Fatal("Ctrl+O and gm did not put the row back as it was")
		}
	})
	t.Run("sidebar travel", func(t *testing.T) {
		h := step(t, "Press Tab to focus the sidebar")
		welcome, row := h.m.at.root, h.m.current()
		h.press("tab", "k", "enter")
		if h.m.sideFocus || h.m.at.root == welcome {
			t.Fatal("k did not visit another place from Welcome")
		}
		h.press("ctrl+o")
		if h.m.at.root != welcome || h.m.current() != row {
			t.Fatal("Ctrl+O did not return to the tutorial step")
		}
	})
}

func TestTutorCommand(t *testing.T) {
	for _, where := range []string{"projects", "project", "zoom", "inbox", "list", "filter", "selection", "sidebar"} {
		t.Run(where, func(t *testing.T) {
			h := start(t).wide()
			h.pasteText("Existing\n\tHeading:\n\t\tTask\nLast")
			h.press("g", "g")
			switch where {
			case "project":
				h.press("enter")
			case "zoom":
				h.press("enter", "enter")
			case "inbox":
				h.press("f", "enter")
			case "list":
				h.press("f", `"Today"`, "enter")
			case "filter":
				h.press("/", `"Task"`, "ctrl+t", "enter")
			case "selection":
				h.press("v")
			case "sidebar":
				h.press("tab")
			}
			before, count := h.m.writeRows(h.m.tree.Children(""))
			steps := len(h.m.undo)
			h.press(":", `"tutor"`, "enter")
			root := h.m.at.root
			roots := h.m.tree.Children("")
			if root != roots[len(roots)-1] || h.m.tree.Row(root).Text() != "Welcome" || h.m.tree.Row(h.m.current()).Parent != root {
				t.Fatalf("tutorial not opened as last project: root=%q current=%q", root, h.m.current())
			}
			if h.m.sideFocus || h.m.at.query != "" || h.m.at.list != "" || len(h.m.picked) != 0 || len(h.m.zoom) != 0 {
				t.Fatal("tutorial retained the previous place or selection")
			}
			if len(h.m.undo) != steps+1 {
				t.Fatalf("tutorial added %d undo steps", len(h.m.undo)-steps)
			}
			h.press("u")
			if got, n := h.m.writeRows(h.m.tree.Children("")); got != before || n != count {
				t.Fatalf("one undo did not restore the outline:\n%s", got)
			}
			h.press("ctrl+r", ":", `"tutor"`, "enter")
			if h.m.at.root == root || !h.m.live(root) || len(h.m.undo) != steps+2 {
				t.Fatal("a second tutorial was not a fresh independent copy")
			}
		})
	}
	t.Run("save failure", func(t *testing.T) {
		h := start(t).wide()
		before, _ := h.m.writeRows(h.m.tree.Children(""))
		h.m.backend = &flaky{Backend: h.st, fail: true}
		h.press(":", `"tutor"`, "enter")
		after, _ := h.m.writeRows(h.m.tree.Children(""))
		if after != before || len(h.m.undo) != 0 || !strings.Contains(h.bottom(), "disk full") {
			t.Fatal("failed tutorial import was not rolled back")
		}
	})
}

func TestFirstLaunchSeedsTutor(t *testing.T) {
	launch := func(h *harness) {
		t.Helper()
		tree, err := h.st.Load()
		if err != nil {
			t.Fatal(err)
		}
		h.m = Launch(tree, h.st, nil, h.now)
		h.wide()
	}
	t.Run("empty and restart", func(t *testing.T) {
		h := start(t).wide()
		if h.shown() != "" {
			t.Fatal("New seeded the model")
		}
		launch(h)
		if h.m.tree.Row(h.m.at.root).Text() != "Welcome" || len(h.m.undo) != 1 || !strings.Contains(h.rows(), "Press j and k") {
			t.Fatal("first launch did not open the tutorial in one undo step")
		}
		before, n := h.m.writeRows(h.m.tree.Children(""))
		h = reopen(t, h)
		launch(h)
		if got, count := h.m.writeRows(h.m.tree.Children("")); got != before || count != n || len(h.m.undo) != 1 {
			t.Fatal("restart seeded a second tutorial")
		}
		h.press("u")
		if got := h.shown(); got != "" {
			t.Fatalf("seed undo was not kept across restart: %s", got)
		}
	})
	for _, fixture := range []string{"project", "closed project", "inbox"} {
		t.Run(fixture, func(t *testing.T) {
			h := start(t).wide()
			switch fixture {
			case "project":
				h.pasteText("Existing")
			case "closed project":
				h.pasteText("Existing $done")
			case "inbox":
				h.press("a", `"Captured"`, "enter", "esc")
			}
			before, _ := h.m.writeRows(h.m.tree.Children(""))
			steps := len(h.m.undo)
			launch(h)
			if got, _ := h.m.writeRows(h.m.tree.Children("")); got != before || len(h.m.undo) != steps {
				t.Fatal("launch changed an occupied database")
			}
		})
	}
	t.Run("shell commands", func(t *testing.T) {
		h := start(t)
		List(h.m.tree, h.st, "", h.now)
		if got := h.m.tree.Children(""); len(got) != 2 {
			t.Fatalf("List added projects: %v", got)
		}
		if _, err := Capture(h.m.tree, h.st, []string{"Captured"}, h.now); err != nil {
			t.Fatal(err)
		}
		if len(h.m.tree.Children("")) != 2 || len(h.m.tree.Children(inboxID)) != 1 {
			t.Fatal("Capture added a tutorial")
		}
	})
}

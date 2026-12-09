package tui

import (
	"strings"
	"testing"
)

func TestEditingMovesByWord(t *testing.T) {
	h := work(t)
	h.press("o", `"one two three"`, "alt+left", "alt+left", `"X"`)
	if got := string(h.m.edit.buf); got != "one Xtwo three" {
		t.Fatalf("buf = %q", got)
	}
	h.press("alt+backspace", "alt+right", `"!"`, "alt+b", "alt+b", "alt+f", `"?"`)
	if got := string(h.m.edit.buf); got != "one? two! three" {
		t.Fatalf("buf = %q", got)
	}
	// Alt with a letter is a command, never text.
	h.press("alt+x", "esc")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"▌   ○ one? two! three",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestFindStepsIntoTheTextOnTheMatch(t *testing.T) {
	h := work(t)
	h.press("g", "n")
	h.wantStatus("nothing to find: keep a filter with / and Enter first")
	h.press("/", `"cache|login"`, "enter", "esc", "g", "g", "g", "n")
	h.wantTyping("Fix cache #bug", 4)
	h.press("n")
	h.wantTyping("Fix login ! #bug", 4)
	h.press("N")
	h.wantTyping("Fix cache #bug", 4)
	// The change made on one match is made again on the next.
	h.press("c", "w", `"queue"`, "esc", "n", ".")
	h.wantTyping("Fix queue ! #bug", 8)
	h.press("n")
	h.wantStatus("no match further on")
	h.press("esc")
	h.want(
		"  ▾ Beta",
		"    ○ Fix queue #bug",
		"  ▾ Alpha",
		"▌   ○ Fix queue ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	// Each row was its own undo step.
	h.press("u")
	if got := h.on(); got != "Fix login" {
		t.Fatalf("one undo took back %q", got)
	}

	// A tag the filter names is a place to land, and gN reads backwards.
	h.press("/", `"#docs"`, "enter", "esc", "G", "g", "N")
	line, at := h.typing()
	if !strings.HasPrefix(line, "Write docs") || at != strings.Index(line, "#docs") {
		t.Fatalf("gN landed at %d of %q", at, line)
	}
	// As a motion for an operator it stays in the row.
	h.press("esc", "/", `"docs|#docs"`, "enter", "esc", "g", "n", "d", "n")
	if line, _ := h.typing(); !strings.HasPrefix(line, "Write #docs") {
		t.Fatalf("dn took %q", line)
	}
	h.press("u", "esc", "/", `"$open"`, "enter", "esc", "g", "n")
	h.wantStatus("the filter names no word or tag to land on: w steps into the text")
}

func TestTypeAgainWhereTypingEnded(t *testing.T) {
	h := textRow(t, "one two")
	h.press("O", `"top"`, "esc", "j", "w", "a", `"X"`, "esc", "esc", "k")
	if h.on() != "top" || h.m.edit != nil {
		t.Fatalf("setup left the cursor on %q", h.on())
	}
	h.press("g", "i")
	if got, at := h.typing(); got != "oXne two" || at != 2 || h.m.edit.normal {
		t.Fatalf("gi is typing %q at %d (normal %v)", got, at, h.m.edit.normal)
	}
	h.press(`"Y"`, "esc")
	if h.on() != "oXYne two" || h.m.edit != nil {
		t.Fatalf("gi typed into %q", h.on())
	}
	h.press("d", "d", "g", "i")
	if !strings.Contains(h.status(), "the row last typed in is gone") {
		t.Fatalf("status = %q", h.status())
	}
	if h := start(t); h.press("g", "i") != nil && !strings.Contains(h.status(), "nothing typed yet") {
		t.Fatalf("status = %q", h.status())
	}
}

func TestBackToAWordsEnd(t *testing.T) {
	h := textRow(t, "one two three")
	h.press("b", "g", "e")
	h.wantTyping("one two three", 6)
	h.press("g", "e")
	h.wantTyping("one two three", 2)
	h.press("w", "d", "g", "e")
	h.wantTyping("onwo three", 2)

	h = textRow(t, "a-b c")
	h.press("b", "g", "e")
	h.wantTyping("a-b c", 2)
	h.press("g", "e")
	h.wantTyping("a-b c", 1)
	h.press("$", "g", "E")
	h.wantTyping("a-b c", 2)
}

func TestMatchingBracket(t *testing.T) {
	h := textRow(t, "do (a (b) c) now")
	h.press("w", "%")
	h.wantTyping("do (a (b) c) now", 11)
	h.press("%")
	h.wantTyping("do (a (b) c) now", 3)
	h.press("5", "l", "%")
	h.wantTyping("do (a (b) c) now", 6)
	h.press("0", "d", "%")
	h.wantTyping(" now", 0)
}

func TestCaseOperators(t *testing.T) {
	h := textRow(t, "one two")
	h.press("w", "g", "U", "w")
	h.wantTyping("ONE two", 0)
	h.press("w", "g", "~", "e")
	h.wantTyping("ONE TWO", 4)
	h.press("g", "u", "u")
	h.wantTyping("one two", 0)
	h.press("g", "U", "g", "U")
	h.wantTyping("ONE TWO", 0)
	h.press("g", "u", "i", "w")
	h.wantTyping("one TWO", 0)
	if !strings.Contains(h.press("g", "U").status(), "gUw gUe gU$ through a motion") {
		t.Fatalf("a waiting gU said %q", h.status())
	}
	h.press("esc", "esc")
	if h.on() != "one TWO" {
		t.Fatalf("the row kept %q", h.on())
	}
	h.press("u")
	if h.on() != "one two" {
		t.Fatalf("one undo left %q", h.on())
	}
}

func TestCaseOfASelection(t *testing.T) {
	h := textRow(t, "one two")
	h.press("w", "v", "e", "U")
	h.wantTyping("ONE two", 0)
	if h.m.edit.sel {
		t.Fatal("U did not end the selection")
	}
	h.press("w", ".")
	h.wantTyping("ONE TWO", 4)
	h.press("0", "v", "$", "u")
	h.wantTyping("one two", 0)
	h.press("v", "e", "g", "~")
	h.wantTyping("ONE two", 0)
}

func TestAddToANumber(t *testing.T) {
	h := textRow(t, "call 3 times")
	h.press("w", "ctrl+a")
	h.wantTyping("call 4 times", 5)
	h.press("5", "ctrl+x")
	h.wantTyping("call -1 times", 6)
	h.press("ctrl+a")
	h.wantTyping("call 0 times", 5)
	h.press("0", ".")
	h.wantTyping("call 1 times", 5)

	h = textRow(t, "due 2026-11-09")
	h.press("w", "$", "ctrl+a")
	h.wantTyping("due 2026-11-10", 13)
	h.press("u", "9", "ctrl+x")
	h.wantTyping("due 2026-11-00", 13)

	h = textRow(t, "no digits")
	h.press("w", "ctrl+a")
	h.wantTyping("no digits", 0)
	if !strings.Contains(h.status(), "no number at or after the caret") {
		t.Fatalf("status = %q", h.status())
	}
}

func TestCaseAndBracketsInABody(t *testing.T) {
	h := inProject(t)
	h.press("k", "A", `"ab (c"`, "enter", `"d) ef"`, "esc", "g", "g", "%")
	if got, at := h.typing(); got != "ab (c\nd) ef" || at != 7 {
		t.Fatalf("%% in the body: %q at %d", got, at)
	}
	h.press("g", "U", "U")
	if got, _ := h.typing(); got != "ab (c\nD) EF" {
		t.Fatalf("gUU in the body: %q", got)
	}
	h.press("g", "g", "g", "U", "j")
	if got, _ := h.typing(); got != "AB (C\nD) EF" {
		t.Fatalf("gUj in the body: %q", got)
	}
	h.press("j", "$", "g", "e", "g", "e", "g", "e")
	if got, at := h.typing(); at != 4 {
		t.Fatalf("ge in the body: %q at %d", got, at)
	}
	h.press("esc")
	if h.body() != "AB (C\nD) EF" {
		t.Fatalf("body is %q", h.body())
	}
}

func TestFieldObjects(t *testing.T) {
	line := "Fix sink @2030-12-04 @@2030-12-01 *2w #home ##house $doing"
	t.Run("they name the field the caret is on or reaches", func(t *testing.T) {
		h := textRow(t, "Fix sink @2030-12-04 @@2030-12-01 #home ##house $doing *2w")
		got, _ := h.press("w").typing()
		if got != line {
			t.Fatalf("canonical line = %q, want %q", got, line)
		}
		// The first after the caret, else the last before it; inside leaves
		// out what starts it, around takes the blank after.
		for _, step := range []struct{ keys, line string }{
			{"di@", "Fix sink @ @@2030-12-01 *2w #home ##house $doing"},
			{"u$di@", "Fix sink @2030-12-04 @@ *2w #home ##house $doing"},
			{"u0da#", "Fix sink @2030-12-04 @@2030-12-01 *2w ##house $doing"},
			{"u$di#", "Fix sink @2030-12-04 @@2030-12-01 *2w #home ## $doing"},
			{"u0da*", "Fix sink @2030-12-04 @@2030-12-01 #home ##house $doing"},
			{"u$da$", "Fix sink @2030-12-04 @@2030-12-01 *2w #home ##house"},
			{"uyi$0P", "doingFix sink @2030-12-04 @@2030-12-01 *2w #home ##house $doing"},
		} {
			for _, r := range step.keys {
				h.press(string(r))
			}
			if got, _ := h.typing(); got != step.line {
				t.Fatalf("%s: %q, want %q", step.keys, got, step.line)
			}
		}
	})
	t.Run("ci@ retypes the date and keeps it a field", func(t *testing.T) {
		h := textRow(t, "Pay rent @2030-12-04 #home")
		h.press("w", "c", "i", "@", `"2030-12-09"`, "esc")
		h.wantTyping("Pay rent @2030-12-09 #home", 19)
		h.press("esc")
		if due := h.m.tree.Row(h.m.current()).Fields["due"]; due != "2030-12-09" {
			t.Fatalf("due = %q", due)
		}
	})
	t.Run("dot repeats it and v selects it", func(t *testing.T) {
		h := textRow(t, "Two tags #a #b")
		h.press("w", "d", "a", "#", ".")
		h.wantTyping("Two tags", 7)
		h.press("A", `" #long"`, "esc", "0", "v", "i", "#", "d")
		h.wantTyping("Two tags #", 9)
	})
	t.Run("text that looks like a field is passed over", func(t *testing.T) {
		h := textRow(t, `Email a@b about \#5`)
		h.press("w", "d", "i", "@")
		if got, _ := h.typing(); got != `Email a@b about \#5` {
			t.Fatalf("line = %q", got)
		}
		if !strings.Contains(h.status(), "no deadline or start in this row") {
			t.Fatalf("status = %q", h.status())
		}
		h.press("d", "i", "#")
		if !strings.Contains(h.status(), "no tag or context in this row: # on the stamp line sets one") {
			t.Fatalf("status = %q", h.status())
		}
	})
	t.Run("a waiting object names them", func(t *testing.T) {
		h := textRow(t, "Buy milk #food")
		h.press("w", "c", "i")
		if !strings.Contains(h.bottom(), "ci@ # $ ~ * a field") {
			t.Fatalf("ci = %q", h.bottom())
		}
	})
}

func TestOSwapsTheEndsOfATextSelection(t *testing.T) {
	h := textRow(t, "one two three")
	h.press("w", "w", "v", "e", "o")
	if e := h.m.edit; e.caret != 4 || e.anchor != 6 {
		t.Fatalf("caret %d anchor %d, want 4 and 6", e.caret, e.anchor)
	}
	h.press("b", "d")
	h.wantTyping(" three", 0)
}

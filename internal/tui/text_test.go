package tui

import (
	"strings"
	"testing"
)

func TestSelectingInsideARow(t *testing.T) {
	t.Run("motions extend it and an operator takes it", func(t *testing.T) {
		h := textRow(t, "one two three")
		h.press("w", "v")
		if !strings.HasPrefix(h.status(), "selecting") {
			t.Fatalf("status = %q", h.status())
		}
		h.press("e")
		if !strings.Contains(h.m.View().Content, sgrReverse+"one"+sgrReset) {
			t.Fatal("the selection is not drawn")
		}
		h.press("d")
		h.wantTyping(" two three", 0)
		if h.m.textRegister != "one" || h.m.edit.sel {
			t.Fatalf("register %q, still selecting %v", h.m.textRegister, h.m.edit.sel)
		}
		// The dot key takes as many characters again from the caret.
		h.press("w", ".")
		h.wantTyping("  three", 1)
		h.press("u", "u")
		h.wantTyping("one two three", 0)
	})

	t.Run("backwards, text objects, change, case and copy", func(t *testing.T) {
		h := textRow(t, "one two three")
		h.press("b", "v", "b", "b", "y")
		h.wantTyping("one two three", 0)
		if h.m.textRegister != "one two t" {
			t.Fatalf("register = %q", h.m.textRegister)
		}
		h.press("w", "v", "i", "w", "c", `"2"`, "esc")
		h.wantTyping("one 2 three", 4)
		h.press("w", "v", "$", "~")
		h.wantTyping("one 2 THREE", 10)
		h.press("0", "v", "2", "l", "x")
		h.wantTyping(" 2 THREE", 0)
		h.press("esc")
		h.want("▌ ○ 2 THREE")
	})

	t.Run("Esc and v end it without leaving the row", func(t *testing.T) {
		h := textRow(t, "one two")
		h.press("w", "v", "w", "esc")
		h.wantTyping("one two", 4)
		if h.m.edit.sel {
			t.Fatal("Esc left the selection on")
		}
		h.press("v", "v", "v", "p", "ctrl+r", "D")
		if !h.m.edit.sel {
			t.Fatal("a key that is no part of selecting ended it")
		}
		h.wantTyping("one two", 4)
		h.press("esc", "esc")
		if h.m.edit != nil {
			t.Fatal("the row was not left")
		}
	})
}

func TestStarFiltersByTheWordUnderTheCaret(t *testing.T) {
	h := work(t)
	h.press("b", "*")
	if h.m.edit != nil || h.header() != "Projects  · 3 to do  / #bug" {
		t.Fatalf("header = %q", h.header())
	}
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Refactor auth #bug",
	)
	// It is the filter n and N read, and one the filter line recalls.
	h.press("esc", "n")
	if h.on() != "Fix login" {
		t.Fatalf("n went to %q", h.on())
	}
	h.press("/", "up")
	if !strings.HasPrefix(h.bottom(), "Filter › #bug") {
		t.Fatalf("recall = %q", h.bottom())
	}
	h.press("esc")
	// A word of the text is read without what is around it, and a change
	// made on the way in is kept.
	h.press("g", "g", "j", "w", "x", "w", "*")
	if h.header() != "Projects  · 1 to do  / cache" || h.on() != "ix cache" {
		t.Fatalf("header %q on %q", h.header(), h.on())
	}
	h.press("esc", "j", "j", "w", "f", " ", "*")
	if !strings.HasPrefix(h.status(), "no word under the caret") || h.m.edit == nil {
		t.Fatalf("status = %q", h.status())
	}
}

func TestUpAndDownKeepTypingInTheNextRow(t *testing.T) {
	h := start(t)
	h.press("o", `"One"`, "enter", `"Two"`, "enter", `"Three"`, "esc")
	steps := len(h.m.undo)

	// Each arrow keeps the row and opens its neighbour at the same column.
	h.press("A", `"X"`, "up", `"Y"`, "up", "left", "left", `"Z"`)
	if h.m.edit == nil || string(h.m.edit.buf) != "OZne" {
		t.Fatalf("edit = %+v", h.m.edit)
	}
	// At either end the line stays as it is.
	h.press("up")
	if h.m.edit == nil || string(h.m.edit.buf) != "OZne" || h.m.cursor != 0 {
		t.Fatal("Up on the first row left the line")
	}
	h.press("down")
	if string(h.m.edit.buf) != "TwoY" || h.m.edit.caret != 2 {
		t.Fatalf("Down opened %q at %d", string(h.m.edit.buf), h.m.edit.caret)
	}
	h.press("esc")
	h.want("  · OZne", "▌ · TwoY", "  · ThreeX")
	if len(h.m.undo) != steps+3 {
		t.Fatalf("%d undo steps for three rows", len(h.m.undo)-steps)
	}
	h.press("u", "u", "u")
	h.want("  · One", "  · Two", "▌ · Three")

	// A fresh row left blank disappears on the way.
	h.press("k", "o", "up")
	if h.m.edit == nil || string(h.m.edit.buf) != "Two" {
		t.Fatalf("edit = %+v", h.m.edit)
	}
	h.press("esc", "G", "O", "down")
	if h.m.edit == nil || string(h.m.edit.buf) != "Three" {
		t.Fatalf("edit = %+v", h.m.edit)
	}
	h.press("esc")
	h.want("  · One", "  · Two", "▌ · Three")

	// A list keeps its rows, so the arrows walk it too.
	h.press("k", "enter", "o", `"Task"`, "enter", `"Other"`, "esc", "g", "g", "t", "j", "t")
	h.press("f", `"today"`, "enter", "A", `"!"`, "down", `"?"`, "esc")
	h.want("  ○ Task! · Two", "▌ ○ Other? · Two")
}

func TestWordMotionsStepIntoTheRow(t *testing.T) {
	t.Run("a count lands on that word and cw changes it in one undo step", func(t *testing.T) {
		h := textRow(t, "Buy oat milk today")
		steps := len(h.m.undo)
		h.press("3", "w")
		h.wantTyping("Buy oat milk today", 8)
		if !strings.HasPrefix(h.status(), "in the row") {
			t.Fatalf("status = %q", h.status())
		}
		if c := h.m.View().Cursor; c == nil || c.Shape != 0 {
			t.Fatalf("the caret inside a row is not a block: %+v", c)
		}
		// Typing opened inside the row ends inside it: the caret is back on
		// a character, and a second Esc leaves.
		h.press("c", "w", `"soy"`, "esc")
		h.wantTyping("Buy oat soy today", 10)
		h.press("esc")
		h.want("▌ ○ Buy oat soy today")
		if h.m.edit != nil || len(h.m.undo) != steps+1 {
			t.Fatal("Esc did not keep the row as one undo step")
		}
		h.press("u")
		h.want("▌ ○ Buy oat milk today")
	})

	t.Run("each word motion enters from its own side", func(t *testing.T) {
		h := textRow(t, "Buy oat milk today")
		for _, tc := range []struct {
			keys  []string
			caret int
		}{
			{[]string{"w"}, 0}, {[]string{"2", "w"}, 4}, {[]string{"9", "w"}, 17},
			{[]string{"e"}, 2}, {[]string{"2", "e"}, 6},
			{[]string{"b"}, 13}, {[]string{"2", "b"}, 8}, {[]string{"9", "b"}, 0},
			{[]string{"W"}, 0}, {[]string{"E"}, 2}, {[]string{"B"}, 13},
		} {
			h.press(tc.keys...)
			h.wantTyping("Buy oat milk today", tc.caret)
			h.press("esc")
		}
		if len(h.m.undo) != 2 {
			t.Fatal("stepping in and out made undo steps")
		}
	})

	t.Run("motions inside the row", func(t *testing.T) {
		h := textRow(t, "alpha beta-gamma delta")
		h.press("w")
		for _, tc := range []struct {
			keys  string
			caret int
		}{
			{"w", 6}, {"w", 10}, {"w", 11}, {"W", 17}, {"w", 21}, {"b", 17}, {"B", 6}, {"e", 9}, {"E", 15},
			{"0", 0}, {"$", 21}, {"^", 0}, {"3l", 3}, {"h", 2}, {"9h", 0}, {"fa", 4}, {";", 9}, {";", 12}, {",", 9},
			{"ta", 11}, {"Fb", 6}, {"Tl", 2}, {"fz", 2}, {"2fa", 9},
		} {
			for _, r := range tc.keys {
				h.press(string(r))
			}
			h.wantTyping("alpha beta-gamma delta", tc.caret)
		}
	})

	t.Run("acts on characters, and u inside the row", func(t *testing.T) {
		h := textRow(t, "Buy soy milk")
		h.press("w", "x")
		h.wantTyping("uy soy milk", 0)
		h.press("r", "B")
		h.wantTyping("By soy milk", 0)
		h.press("~")
		h.wantTyping("by soy milk", 1)
		h.press("u")
		h.wantTyping("By soy milk", 0)
		h.press("u")
		h.wantTyping("uy soy milk", 0)
		h.press("ctrl+r")
		h.wantTyping("By soy milk", 0)
		h.press("f", "m", "D")
		h.wantTyping("By soy ", 6)
		h.press("x")
		h.wantTyping("By soy", 5)
		h.press("2", "X")
		h.wantTyping("By y", 3)
		h.press("u", "u", "u", "u", "u", "u")
		h.wantTyping("Buy soy milk", 0)
		if !strings.HasPrefix(h.status(), "nothing to undo inside this row") {
			t.Fatalf("status = %q", h.status())
		}
		h.press("3", "x", "esc")
		h.want("▌ ○ soy milk")
	})

	t.Run("operators take motions and text objects", func(t *testing.T) {
		h := textRow(t, `Call "Ann Lee" (urgent, today) now`)
		h.press("w", "f", "L", "c", "i", `"`, `"Bob"`, "esc", "esc")
		h.want(`▌ ○ Call "Bob" (urgent, today) now`)
		h.press("w", "f", "u", "d", "i", "(")
		h.wantTyping(`Call "Bob" () now`, 12)
		h.press("d", "a", "b")
		h.wantTyping(`Call "Bob"  now`, 11)
		h.press("d", "B")
		h.wantTyping(`Call  now`, 5)
		h.press("w", "d", "a", "w")
		h.wantTyping(`Call`, 3)
		h.press("y", "i", "w", "P")
		h.wantTyping(`CallCall`, 3)
		if h.m.textRegister != "Call" {
			t.Fatalf("text register = %q", h.m.textRegister)
		}
		h.press("0", "d", "t", "l", "d", "$")
		h.wantTyping(``, 0)
		h.press("u", "u")
		h.wantTyping(`CallCall`, 0)
		// A doubled operator belongs to the outline: here it only cancels.
		h.press("d", "d", "c", "c", "y", "y", "d", "esc", "2", "esc")
		h.wantTyping(`CallCall`, 0)
		h.press("esc")
		h.want("▌ ○ CallCall")
	})

	t.Run("the dot key repeats the last change inside a row", func(t *testing.T) {
		h := textRow(t, "one two three four")
		steps := len(h.m.undo)
		h.press("w", ".")
		if !strings.HasPrefix(h.status(), "nothing to repeat inside a row") {
			t.Fatalf("status = %q", h.status())
		}
		h.press("c", "i", "w", `"X"`, "esc", "esc")
		h.want("▌ ○ X two three four")
		h.press("2", "w", ".")
		h.wantTyping("X X three four", 2)
		h.press("w", ".", "u")
		h.wantTyping("X X three four", 4)
		h.press("d", "w", ".", "0", ".")
		h.wantTyping("X ", 0)
		h.press("esc")
		h.want("▌ ○ X")
		if len(h.m.undo) != steps+2 {
			t.Fatal("each visit to the row should be one undo step")
		}
	})

	t.Run("sigils are words of the line", func(t *testing.T) {
		h := textRow(t, "Ship it #work @2026-11-20")
		h.press("B")
		h.wantTyping("Ship it @2026-11-20 #work", 20)
		h.press("d", "a", "W", "esc")
		h.want("▌ ○ Ship it @fri")
		h.press("B", "c", "W", `"@tom"`, "esc", "esc")
		h.want("▌ ○ Ship it @tomorrow")
	})

	t.Run("i a I A open typing, Esc returns to the caret and Esc again to the outline", func(t *testing.T) {
		for _, tc := range []struct {
			key, want string
			caret     int
		}{
			{"i", "one _two", 4}, {"a", "one t_wo", 5}, {"I", "_one two", 0}, {"A", "one two_", 7},
		} {
			h := textRow(t, "one two")
			steps := len(h.m.undo)
			h.press("2", "w", tc.key)
			if !strings.HasPrefix(h.status(), "Esc back to the caret") {
				t.Fatalf("status = %q", h.status())
			}
			h.press("_", "esc")
			h.wantTyping(tc.want, tc.caret)
			h.press("esc")
			h.want("▌ ○ " + tc.want)
			if h.m.edit != nil || len(h.m.undo) != steps+1 {
				t.Fatal("the second Esc did not leave the row as one undo step")
			}
		}
	})

	t.Run("a row takes several changes on one visit", func(t *testing.T) {
		h := textRow(t, "one two three four")
		steps := len(h.m.undo)
		h.press("w", "c", "w", `"1"`, "esc", "w", "c", "w", `"2"`, "esc", "w", ".", "$", "a", `"!"`, "esc")
		h.wantTyping("1 2 2 four!", 10)
		// u inside the row takes back each change, typing included.
		h.press("u")
		h.wantTyping("1 2 2 four", 9)
		h.press("u", "u")
		h.wantTyping("1 two three four", 2)
		h.press("ctrl+r", "i", "esc")
		h.wantTyping("1 2 three four", 3)
		h.press("u")
		h.wantTyping("1 two three four", 2)
		h.press("esc")
		h.want("▌ ○ 1 two three four")
		if len(h.m.undo) != steps+1 {
			t.Fatal("one visit should be one undo step")
		}
		// Typing opened from the outline still ends in the outline.
		h.press("A", `"."`, "esc")
		if h.m.edit != nil {
			t.Fatal("Esc after A stayed in the row")
		}
	})

	t.Run("selections are refused; lists and filters are not", func(t *testing.T) {
		h := textRow(t, "one two")
		h.press("v", "k", "w")
		if h.m.edit != nil || !strings.HasPrefix(h.status(), "that works on one row") {
			t.Fatalf("a selection was entered: %q", h.status())
		}
		h.press("esc", "t", "f", `"today"`, "enter", "w", "x", "esc")
		h.want("▌ ○ ne two · Project")
		h.press("/", `"two"`, "enter", "e", "s", `"N"`, "esc", "esc")
		if got := h.m.tree.Row(h.m.current()).Text(); got != "nN two" {
			t.Fatalf("text = %q", got)
		}
	})

	t.Run("j and k move by drawn line, then into the next row", func(t *testing.T) {
		h := start(t)
		h.press("o", `"Project"`, "esc", "enter", "o", `"`+strings.Repeat("word ", 12)+`"`, "esc", "o", `"Below"`, "esc", "k")
		h.press("w", "j")
		if _, at := h.typing(); at == 0 {
			t.Fatal("j did not move down a drawn line")
		}
		h.press("9", "j")
		if !h.m.edit.normal || h.m.tree.Row(h.m.edit.row).Text() != "Below" {
			t.Fatal("j did not go on into the row below")
		}
		h.press("j", "k")
		if line, at := h.typing(); !strings.HasPrefix(line, "word") || at < 30 {
			t.Fatalf("k did not come back to the last line of the row above: %q %d", line, at)
		}
		h.press("9", "k")
		if line, at := h.typing(); !strings.HasPrefix(line, "word") || at > 30 {
			t.Fatalf("k did not climb to the first line and stop: %q %d", line, at)
		}
		// A selection stays in its row.
		h.press("$", "v", "9", "j")
		if h.m.tree.Row(h.m.edit.row).Text() == "Below" {
			t.Fatal("a selection left the row")
		}
	})
}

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

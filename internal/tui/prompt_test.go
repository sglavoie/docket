package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestTypingATagNamesTheTagsInUse(t *testing.T) {
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	h.press("o", `"Plan #home #est=2h"`, "enter", `"Shop #home #est=1h"`, "enter", `"Call #work"`, "esc")
	h.press("/", `"#"`)
	h.wantList([]string{"home    2", "est=1h  1", "est=2h  1", "work    1"}, "")
	if got := h.status(); !strings.HasSuffix(got, "Tab completes") {
		t.Fatalf("filter: %q", got)
	}
	h.press(`"h"`)
	h.wantList([]string{"home  2"}, "")
	// Typed in full, the one tag it names offers nothing more: its count
	// would stand beside the count of matches as if one contradicted the
	// other, so the line is read back in words.
	h.press(`"ome"`)
	if got := h.status(); strings.Contains(got, "#home 2") || !strings.HasSuffix(got, "   2 matches · in context · "+readBack("#home", h.m.today())) {
		t.Fatalf("filter: %q", got)
	}
	// The stamp line lists the values over the rows, each with its count,
	// so the line itself does not repeat them.
	h.press("esc", "esc", "#")
	h.press(`"w"`)
	if got := h.status(); strings.Contains(got, "#work 1") || !strings.Contains(h.above(), "work  1") {
		t.Fatalf("stamp: %q\n%s", got, h.above())
	}
	// The stamp line has no count of matches, so a tag typed in full
	// still says how many rows carry it already.
	h.press(`"ork"`)
	if got := h.status(); !strings.HasSuffix(got, "#work 1") {
		t.Fatalf("stamp: %q", got)
	}
	h.press("backspace", "backspace", "backspace")
	h.press(`"x"`)
	if got := h.status(); !strings.HasSuffix(got, "a new tag") {
		t.Fatalf("stamp: %q", got)
	}
	h.press("esc", "A", `" #e"`)
	if got := h.status(); got != "Enter next row · Esc done · Tab indent · → completes" || !strings.Contains(h.above(), "est=1h  1") || !strings.Contains(h.above(), "est=2h  1") {
		t.Fatalf("typing: %q\n%s", got, h.above())
	}
}

// Enter on a name that only one command starts runs that command; a name
// several start, or one given with words after it, is still refused.
func TestCommandEnterTakesTheOneLeft(t *testing.T) {
	h := start(t)
	h.command("hel")
	if !h.m.help {
		t.Fatal(":hel did not open help")
	}
	h = start(t)
	h.command("num")
	if !h.m.numbers {
		t.Fatal(":num did not show row numbers")
	}
	h = start(t)
	h.command("s")
	if !strings.HasPrefix(h.msg(), "no command s: ") {
		t.Fatalf(":s msg = %q", h.msg())
	}
	h = start(t)
	h.command("hel x")
	if h.m.help || !strings.HasPrefix(h.msg(), "no command hel: ") {
		t.Fatalf(":hel x help=%v msg = %q", h.m.help, h.msg())
	}
}

func TestTabCompletesACommandName(t *testing.T) {
	h := start(t)
	typed := func() string { return string(h.m.ask.ed.buf) }
	step := func(key, want string) {
		t.Helper()
		h.press(key)
		if typed() != want {
			t.Fatalf("%s gave %q, want %q", key, typed(), want)
		}
	}

	// Each key writes the next command the letters could become, and past
	// the last the line as it was typed.
	h.press(":", `"s"`)
	h.wantList([]string{"s/old/new", "sort [keys]", "save name", "sync [folder|off]"}, "")
	step("tab", "s/")
	h.wantList([]string{"s/old/new", "sort [keys]", "save name", "sync [folder|off]"}, "s/old/new")
	if got, want := h.bottom(), ": s/   change text in the row or the se…"; got != want {
		t.Fatalf("walking shows %q, want %q", got, want)
	}
	step("down", "sort ")
	h.wantList([]string{"s/old/new", "sort [keys]", "save name", "sync [folder|off]"}, "sort [keys]")
	step("ctrl+n", "save ")
	step("tab", "sync ")
	step("tab", "s")
	step("shift+tab", "sync ")
	step("up", "save ")
	step("ctrl+p", "sort ")
	step("shift+tab", "s/")
	step("shift+tab", "s")
	// Back at the typed line the list stays, with nothing written from it.
	h.wantList([]string{"s/old/new", "sort [keys]", "save name", "sync [folder|off]"}, "")
	// Ctrl+J and Ctrl+K walk nothing, here or anywhere.
	h.press("ctrl+j", "ctrl+k")
	if typed() != "s" {
		t.Fatalf("Ctrl+J and Ctrl+K wrote %q", typed())
	}

	// Typing starts the walk again from the new line.
	h.press("tab", "tab", `"@"`)
	if typed() != "sort @" || h.m.ask.choice != 0 {
		t.Fatalf("typed %q, choice %d", typed(), h.m.ask.choice)
	}
	h.wantList(nil, "")
	h.press("esc")

	// A name one command answers is finished at once, and runs.
	h.press(":", `"hel"`)
	step("tab", "help")
	h.press("esc", ":", `"arc"`)
	step("down", "archive")
	h.press("esc", ":", `"so"`)
	step("tab", "sort ")
	h.press("esc", ":", `"num"`, "tab", "enter")
	if !h.m.numbers {
		t.Fatal("the completed command did not run")
	}

	// A blank line walks every command; one that starts none stays put.
	h.press(":")
	step("tab", "q")
	step("up", "")
	step("up", "backup ")
	h.press("esc", ":", `"zz"`)
	step("tab", "zz")
	h.press("esc")
}

// A prompt's list keeps to the pane: the line's caret stands under the
// sidebar, and a list hung there would hide the names it is read beside.
func TestAPromptsListLeavesTheSidebarWhole(t *testing.T) {
	h := work(t).wide()
	before := h.side()
	h.press("#")
	if !strings.Contains(h.above(), "bug   3") {
		t.Fatalf("no list over the rows:\n%s", h.above())
	}
	if got := h.side(); got != before {
		t.Fatalf("the list covers the sidebar:\n%s\n\nwas:\n%s", got, before)
	}
	h.press("esc", ":")
	if got := h.side(); got != before {
		t.Fatalf("the command list covers the sidebar:\n%s\n\nwas:\n%s", got, before)
	}
}

func TestPickerArrowsWalkTheMatches(t *testing.T) {
	h := work(t)
	h.press("f")
	items := []string{"Inbox", "Today", "Projects", "Beta", "Alpha"}
	h.wantList(items, "Inbox")
	h.wantStatus("Go to ›")
	h.press("up", "down", "down")
	h.wantList(items, "Projects")
	h.press("enter")
	if h.header() != "Projects  · 4 to do" {
		t.Fatalf("header = %q", h.header())
	}
	// Typing starts over from the best match, and the walk stops at the end.
	h.press("f", "down", `"a"`, "down", "down", "down", "enter")
	if h.header() != "Beta  · 1 to do" {
		t.Fatalf("header = %q", h.header())
	}
}

// The command line names its commands as it is typed, so none has to be
// remembered: all of them at first, then fewer, then the one with what it does.
func TestTheCommandLineNamesItsCommands(t *testing.T) {
	h := work(t).wide()
	last := func() string { l := h.lines(); return strings.TrimSpace(l[len(l)-1]) }
	h.press(":")
	if got := last(); got != ":    Tab next · Shift+Tab back" {
		t.Fatalf("blank line = %q", got)
	}
	h.wantList([]string{"q", "help", "tutor", "closed", "numbers", "all", "s/old/new", "sort [keys]", "archive", "ack"}, "")
	h.press(`"s"`)
	h.wantList([]string{"s/old/new", "sort [keys]", "save name", "sync [folder|off]"}, "")
	for typed, want := range map[string]string{
		"so":     "order siblings once",
		"sort @": "sort [keys]: order siblings once",
		"s/a":    "s/old/new: change text",
		"qui":    "quit",
		"h":      "the keys",
		"sorted": "no such command",
	} {
		h.press("ctrl+u", `"`+typed+`"`)
		if got := last(); !strings.Contains(got, want) {
			t.Errorf(":%s says %q, want %q in it", typed, got, want)
		}
	}
	h.press("ctrl+u", `"nonsense"`, "enter")
	if !strings.HasPrefix(h.status(), "no command nonsense: q, help, tutor, closed, numbers, all, s/old/new, ") {
		t.Fatalf("status = %q", h.status())
	}
}

// A blank filter line hides nothing, so it counts nothing and names what it
// reads; a blank capture line names the one word only it reads.
func TestBlankPromptsNameWhatTheyRead(t *testing.T) {
	h := work(t)
	h.press("/")
	if got, want := h.bottom(), "Filter ›    in context · Ctrl+T switches · words, #tag, $state, @date, ! · - excludes"; got != want {
		t.Fatalf("filter = %q, want %q", got, want)
	}
	h.press("ctrl+t")
	if !strings.HasPrefix(h.bottom(), "Filter ›    flat · ") {
		t.Fatalf("flat = %q", h.bottom())
	}
	h.press("esc", "a")
	if got, want := h.bottom(), "Inbox ›    %name files it in a project or heading"; got != want {
		t.Fatalf("capture = %q, want %q", got, want)
	}
	h.press("esc", ":")
	if !strings.Contains(h.bottom(), "Tab next") {
		t.Fatalf("command = %q", h.bottom())
	}
}

// A line that stays open after Enter says what the key did, or why it did
// nothing, on the line itself: the status line is the prompt meanwhile.
func TestAPromptSaysWhatItsEnterDid(t *testing.T) {
	h := work(t)
	h.press("@", `"firday"`, "enter")
	if got := h.bottom(); got != "Stamp › @firday   cannot read @firday: a day reads as @fri, @+3d, @dec4 or @2026-12-04" {
		t.Fatalf("stamp = %q", got)
	}
	// The next key takes the message away and the hint comes back.
	h.press("backspace")
	if got := h.bottom(); got != "Stamp › @firda   1 row · -#tag and -@ remove" {
		t.Fatalf("stamp after a key = %q", got)
	}
	h.press("esc")
	for word, way := range map[string]string{
		"$d":      "a state is $open, $doing, $waiting, $done, $canceled, $parked or $note",
		"*often":  "an interval reads as *3d, *2w or *monthly",
		"#1":      "a tag starts with a letter",
		"##1":     "a context is a word starting with a letter, as ##home",
		"-$open":  "a state is set, not taken off, as $open or $note",
		"-@fri":   "-@, -@@, -* and -~ take the whole field off",
		"soon":    "the line reads #tag, ##context, @date, $state, *interval, ~colour and !",
		"-*2w":    "-@, -@@, -* and -~ take the whole field off",
		"@@never": "a day reads as @fri, @+3d, @dec4 or @2026-12-04",
	} {
		if got := unreadStamp(word); got != "cannot read "+word+": "+way {
			t.Errorf("%s: %q", word, got)
		}
	}

	h.press("m", `"zzz"`, "enter")
	if got := h.bottom(); got != "Move to › zzz   nothing matches zzz" {
		t.Fatalf("picker = %q", got)
	}
	h.press("esc")

	// The capture line stays open for the next thought and says where the
	// last one went, which a %name makes worth knowing.
	h.press("a", `"Ring the bank %alp"`, "enter")
	if got := h.bottom(); got != "Inbox ›    added to Alpha" {
		t.Fatalf("capture = %q", got)
	}
	h.press(`"x"`)
	if got := h.bottom(); got != "Inbox › x   files in Inbox" {
		t.Fatalf("capture typing = %q", got)
	}
}

// A command name typed with Shift or Caps Lock held is still the command,
// on the line as it is typed and on Enter; what follows the name is kept
// as typed.
func TestACommandNameReadsInAnyCase(t *testing.T) {
	h := work(t).wide()
	last := func() string { l := h.lines(); return strings.TrimSpace(l[len(l)-1]) }
	h.press(":", `"Q"`)
	if got := last(); !strings.Contains(got, "q: quit") {
		t.Fatalf(":Q says %q", got)
	}
	h.press("ctrl+u", `"WQ"`)
	if got := last(); !strings.Contains(got, "every change is saved as it is made") {
		t.Fatalf(":WQ says %q", got)
	}
	h.press("ctrl+u", `"NUMBERS"`, "enter")
	if !h.m.numbers {
		t.Fatalf(":NUMBERS did not show numbers: %q", h.status())
	}
	h.press(":", `"Clo"`, "tab")
	if got := string(h.m.ask.ed.buf); got != "closed" {
		t.Fatalf("Tab wrote %q", got)
	}
	h.press("esc", ":", `"Help"`, "enter")
	if !h.m.help {
		t.Fatal(":Help did not open help")
	}
}

func TestPromptsRecallWhatTheyWereGiven(t *testing.T) {
	h := branches(t)
	typed := func() string { return string(h.m.ask.ed.buf) }
	h.press("/", `"milk"`, "enter", "esc", "/", `"gamma"`, "enter", "esc")
	h.press("/", "up")
	if typed() != "gamma" || h.shown() != "Gamma" {
		t.Fatalf("up gave %q showing %q", typed(), h.shown())
	}
	h.press("up")
	if typed() != "milk" {
		t.Fatalf("second up gave %q", typed())
	}
	h.press("up", "down", "down")
	if typed() != "" || len(h.m.vis) != 9 {
		t.Fatalf("down gave %q", typed())
	}
	// Only lines beginning with what was typed come back.
	h.press(`"m"`, "up")
	if typed() != "milk" {
		t.Fatalf("m then up gave %q", typed())
	}
	h.press("up", "down")
	if typed() != "m" {
		t.Fatalf("back down gave %q", typed())
	}
	h.press("esc")

	h.command("numbers")
	h.command("numbers")
	// A command line recalls once its name is finished; before that the
	// same keys complete the name.
	h.command("sort @")
	h.press(":", `"sort "`, "up")
	if typed() != "sort @" {
		t.Fatalf("command up gave %q", typed())
	}
	h.press("esc", "#", `"home"`, "enter", "@", `"fri"`, "enter", "#", "up")
	if typed() != "#home" {
		t.Fatalf("stamp up gave %q", typed())
	}
	// A picker's arrows still walk its matches.
	h.press("esc", "f", `"a"`, "down")
	if h.m.ask.choice != 1 || typed() != "a" {
		t.Fatalf("picker: choice %d, typed %q", h.m.ask.choice, typed())
	}
	h.press("esc")

	// The lines are this machine's and outlast the session.
	h = reopen(t, h)
	h.press("/", "up")
	if got := string(h.m.ask.ed.buf); got != "gamma" {
		t.Fatalf("after a restart up gave %q", got)
	}
	// Up still recalls the latest matching line when completions are visible.
	h.press("esc", "/", `"$done"`, "enter", "esc", "/", `"$d"`)
	h.wantList([]string{"doing", "done", "dodged"}, "")
	h.press("up")
	if typed() != "$done" {
		t.Fatalf("up with suggestions gave %q", typed())
	}
}

// On a filter, Ctrl+N and Ctrl+P walk the values a sigil lists as soon as
// the list appears, as on every other line, while Up and Down still recall
// until a walk is begun; with no list, Ctrl+N and Ctrl+P recall.
func TestFilterCtrlNAndCtrlPWalkTheValuesListed(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tOne ##home #work\n\tTwo ##phone #wait")
	h.m.remember(askFilter, "#wait")
	line := func() string { return string(h.m.ask.ed.buf) }
	h.press("/", `"##"`, "ctrl+n")
	if got := line(); got != "##home" && got != "##phone" {
		t.Fatalf("Ctrl+N on ## wrote %q", got)
	}
	first := line()
	h.press("ctrl+n")
	if got := line(); got == first || !strings.HasPrefix(got, "##") {
		t.Fatalf("Ctrl+N again wrote %q", got)
	}
	h.press("ctrl+p")
	if got := line(); got != first {
		t.Fatalf("Ctrl+P wrote %q, want %q", got, first)
	}
	h.press("esc", "/", `"#w"`, "up")
	if got := line(); got != "#wait" {
		t.Fatalf("Up with no walk begun recalled %q", got)
	}
	h.m.remember(askFilter, "One #work")
	h.press("esc", "/", `"One"`, "ctrl+p")
	if got := line(); got != "One #work" {
		t.Fatalf("Ctrl+P with no list recalled %q", got)
	}
}

// A picker's Tab and Shift+Tab walk its matches, as its arrows do.
func TestPickerTabWalksTheMatches(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tOne\n\tTwo\n\tThree")
	h.press("f")
	h.press("tab", "tab")
	if h.m.ask.choice != 2 {
		t.Fatalf("Tab twice chose %d", h.m.ask.choice)
	}
	h.press("shift+tab")
	if h.m.ask.choice != 1 {
		t.Fatalf("Shift+Tab chose %d", h.m.ask.choice)
	}
	h.press("down")
	if h.m.ask.choice != 2 {
		t.Fatalf("Down chose %d", h.m.ask.choice)
	}
}

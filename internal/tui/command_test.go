package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestCommands(t *testing.T) {
	h := work(t)
	out := filepath.Join(t.TempDir(), "out.txt")
	h.press(":", `"export `+out+`"`, "enter")
	if h.msg() != "exported 7 rows to "+out {
		t.Fatalf("msg = %q", h.msg())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "Inbox\nBeta\n\tFix cache #bug\nAlpha\n\tFix login ! #bug\n\tWrite docs @2026-11-20 #docs\n\tRefactor auth #bug\n"
	if string(got) != want {
		t.Fatalf("export:\n%s\nwant:\n%s", got, want)
	}
	h.press(":", `"nonsense"`, "enter")
	if !strings.HasPrefix(h.msg(), "no command nonsense: q, help, tutor, closed, ") {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press(":", `"q"`, "enter")
	if !h.m.quit {
		t.Fatal(":q did not quit")
	}
}

func TestExportSpellsStatesAgainstParentDefaults(t *testing.T) {
	h := project(t)
	h.press("o", "tab", `"// Detail"`, "enter", `"Subtask"`, "esc")
	out := filepath.Join(t.TempDir(), "out.txt")
	h.press(":", `"export `+out+`"`, "enter")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "Inbox\nProject\n\tFirst\n\tSecond\n\t\t// Detail\n\t\tSubtask\n"
	if string(got) != want {
		t.Fatalf("export:\n%s\nwant:\n%s", got, want)
	}
}

func TestExportPreservesEmptyNotesAndEscapes(t *testing.T) {
	h, _, _ := copyFixture(t, sigil.Open, []copyRow{
		{-1, sigil.Line{}},
		{0, sigil.Line{Text: "Child", State: sigil.Open}},
		{-1, sigil.Line{Text: `\#tag`, State: sigil.Open}},
		{-1, sigil.Line{Text: `prefix \#tag`, State: sigil.Open}},
		{-1, sigil.Line{Text: "[ ] literal", State: sigil.Open}},
		{-1, sigil.Line{Text: "// literal", State: sigil.Open}},
	})
	path := filepath.Join(t.TempDir(), "outline.txt")
	h.press(":", `"export `+path+`"`, "enter")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "Inbox\nSource: $open\n\t//\n\t\tChild\n\t" + `\\\#tag` + "\n\t" + `prefix \\#tag` + "\n\t" + `\[ ] literal` + "\n\t" + `\\// literal` + "\nDestination: $open\n"
	if string(got) != want {
		t.Fatalf("export = %q, want %q", got, want)
	}
}

func TestAllSelectsEveryRowThePaneShows(t *testing.T) {
	t.Run("outline leaves folded rows out", func(t *testing.T) {
		h := work(t)
		h.press("g", "g", "h")
		h.command("all")
		if got := h.selected(); got != "Beta, Alpha, Fix login, Write docs, Refactor auth" {
			t.Fatalf("selected = %q", got)
		}
		if !strings.HasSuffix(h.bottom(), "5 selected · Esc clears") {
			t.Fatalf("status = %q", h.bottom())
		}
		h.press("esc")
		if len(h.m.picked) != 0 {
			t.Fatal("Esc left the selection")
		}
	})

	t.Run("filter in context leaves ancestors out", func(t *testing.T) {
		h := work(t)
		h.press("/", `"#bug"`, "enter")
		h.command("all")
		if got := h.selected(); got != "Fix cache, Fix login, Refactor auth" {
			t.Fatalf("selected = %q", got)
		}
		// Retagging is the selection and one stamp, in one undo step.
		steps := len(h.m.undo)
		h.press("-", `"#bug #auth"`, "enter")
		if len(h.m.undo) != steps+1 {
			t.Fatalf("%d undo steps for one stamp", len(h.m.undo)-steps)
		}
		h.press("esc", "esc")
		h.want(
			"  ▾ Beta",
			"▌   ○ Fix cache #auth",
			"  ▾ Alpha",
			"    ○ Fix login ! #auth",
			"    ○ Write docs @fri #docs",
			"    ○ Refactor auth #auth",
		)
		h.press("u")
		h.want(
			"  ▾ Beta",
			"▌   ○ Fix cache #bug",
			"  ▾ Alpha",
			"    ○ Fix login ! #bug",
			"    ○ Write docs @fri #docs",
			"    ○ Refactor auth #bug",
		)
	})

	t.Run("flat filter replaces an earlier selection", func(t *testing.T) {
		h := work(t)
		h.press("j", "j", "j", "v") // Write docs
		h.press("/", `"#bug"`, "ctrl+t", "enter")
		h.command("all")
		if got := h.selected(); got != "Fix cache, Fix login, Refactor auth" {
			t.Fatalf("selected = %q", got)
		}
		steps := len(h.m.undo)
		h.press("x")
		if len(h.m.undo) != steps+1 {
			t.Fatalf("%d undo steps for x", len(h.m.undo)-steps)
		}
		h.want(
			h.edge("▌┃✓ Fix cache", "#bug · Beta"),
			h.edge(" ┃✓ Fix login !", "#bug · Alpha"),
			h.edge(" ┃✓ Refactor auth", "#bug · Alpha"),
		)
	})

	t.Run("list", func(t *testing.T) {
		h := work(t)
		h.press("t", "j", "j", "t", "f", `"Today"`, "enter")
		h.command("all")
		if got := h.selected(); got != "Fix cache, Fix login" {
			t.Fatalf("selected = %q", got)
		}
	})

	t.Run("empty pane", func(t *testing.T) {
		h := work(t)
		h.press("/", `"nothing"`, "enter")
		h.command("all")
		if h.msg() != "nothing to select" || len(h.m.picked) != 0 {
			t.Fatalf("msg = %q, %d selected", h.msg(), len(h.m.picked))
		}
	})
}

func TestSubstituteChangesTextAcrossRows(t *testing.T) {
	h := work(t)
	steps := len(h.m.undo)
	h.command("s/Fix/Mend")
	if h.on() != "Mend cache" || h.status() != "changed 1 row" {
		t.Fatalf("on %q, status %q", h.on(), h.status())
	}
	// The dot key makes it again, on the row or the selection.
	h.press("j", "j", ".")
	if h.on() != "Mend login" {
		t.Fatalf("dot: %q", h.on())
	}
	h.press("u", "u")
	h.command("all")
	h.command("s/Fix/Mend/")
	if !strings.HasPrefix(h.status(), "changed 2 rows") || len(h.m.undo) != steps+1 {
		t.Fatalf("status %q", h.status())
	}
	h.press("esc")
	h.want(
		"  ▾ Beta",
		"▌   ○ Mend cache #bug",
		"  ▾ Alpha",
		"    ○ Mend login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	h.press("u")
	// Any mark may stand for the slash, every match in a row is changed,
	// and new may be nothing or end in a blank.
	h.press("g", "g", "j")
	h.command("s,c,k,")
	h.command("s|kak|a |")
	h.command("s/Fix //")
	if h.on() != "a he" {
		t.Fatalf("on %q", h.on())
	}
	// Fields are not text, and a line that is not whole changes nothing.
	for line, want := range map[string]string{
		"s/bug/pest": "no row here holds bug",
		"s/he":       "write it as s/old/new",
		"s//x":       "write it as s/old/new",
		"s/a/b/c":    "write it as s/old/new",
	} {
		h.command(line)
		if !strings.HasPrefix(h.status(), want) {
			t.Fatalf("%s: status = %q", line, h.status())
		}
	}
	if h.on() != "a he" || h.field("a he", "tags") != "bug" {
		t.Fatal("a refused line changed the row")
	}
}

func TestArchiveMovesClosedWorkUnderAHeading(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tBuild:\n\t\tShipped $done\n\t\t\t// A detail\n\t\tHalf $done\n\t\t\tStill open $open\n\t\tLive\n\tDropped $canceled\nBeta\n\tOld $done")
	h.press("g", "g")
	steps := len(h.m.undo)
	h.command("archive")
	if h.msg() != "archived 3 rows under Archive:" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.want(
		"▌ ▾ Alpha",
		"    ▾ Build: ━━─── 1/3",
		"      ✓ Half",
		"        ○ Still open",
		"      ○ Live",
		"    ▾ Archive: ━━━━━ 1/1",
		"      ✓ Shipped",
		"        · A detail",
		"      ✕ Dropped",
		"  ▾ Beta",
		"    ▾ Archive: ━━━━━ 1/1",
		"      ✓ Old",
	)
	if len(h.m.undo) != steps+1 {
		t.Fatal("archive is one undo step")
	}
	// What is archived stays there, and a second pass reuses the heading.
	h.command("archive")
	if h.msg() != "nothing closed to archive" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("j", "j", "j", "x")
	h.command("archive")
	h.want(
		"  ▾ Alpha",
		"    ▾ Build: ───── 0/1",
		"      ○ Live",
		"    ▾ Archive: ━━━━━ 3/3",
		"      ✓ Shipped",
		"        · A detail",
		"      ✕ Dropped",
		"      ✓ Half",
		"▌       ✓ Still open",
		"  ▾ Beta",
		"    ▾ Archive: ━━━━━ 1/1",
		"      ✓ Old",
	)
	h.press("u", "u", "u", "g", "g")
	h.want(
		"▌ ▾ Alpha",
		"    ▾ Build: ━━━── 2/4",
		"      ✓ Shipped",
		"        · A detail",
		"      ✓ Half",
		"        ○ Still open",
		"      ○ Live",
		"    ✕ Dropped",
		"  ▾ Beta",
		"    ✓ Old",
	)

	// Inside a project only that project is swept; lists and the Inbox refuse.
	h.press("G", "k", "enter")
	h.command("archive")
	h.want("  ▾ Archive: ━━━━━ 1/1", "▌   ✓ Old")
	h.press("k", "enter")
	h.command("archive")
	if h.msg() != "nothing closed to archive" {
		t.Fatalf("inside the archive: msg = %q", h.msg())
	}
	h.press("f", `"alpha"`, "enter")
	h.want("▌ ▾ Build: ━━━── 2/4", "    ✓ Shipped", "      · A detail", "    ✓ Half", "      ○ Still open", "    ○ Live", "  ✕ Dropped")
	for _, place := range []string{"inbox", "waiting"} {
		h.press("f", `"`+place+`"`, "enter")
		gen := h.m.tree.Gen()
		h.command("archive")
		if h.m.tree.Gen() != gen || !strings.Contains(h.msg(), "archive") {
			t.Fatalf("%s: msg = %q", place, h.msg())
		}
	}
}

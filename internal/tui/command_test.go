package tui

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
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
			"▌┃✓ Fix cache #bug · Beta",
			" ┃✓ Fix login ! #bug · Alpha",
			" ┃✓ Refactor auth #bug · Alpha",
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

func TestSortReadsATagsValue(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tA #p=3\n\tB #p=1\n\tC\n\tD #p\n\tE #p=10")
	h.press("g", "g", "j", ":", `"sort #p"`, "enter")
	if got := h.shown(); got != "Alpha, B, A, E, D, C" {
		t.Fatalf("sorted = %q", got)
	}
	h.press(":", `"sort #p=2"`, "enter")
	h.wantStatus("unknown sort key: #p=2: the keys are @ ! $ ~ ~~ #tag, or none for text")
}

func TestSortPutsSiblingsInOrder(t *testing.T) {
	fixture := func(t *testing.T, rows string) *harness {
		h := start(t).wide()
		h.pasteText("Project\n\t" + strings.ReplaceAll(rows, "\n", "\n\t"))
		h.press("g", "g", "enter", "g", "g")
		return h
	}
	for _, tc := range []struct {
		name, rows, command string
		want                []string
	}{
		{"deadline and children", "Late @+3d\n\tZ child\n\tA child\nUndated\nSoon @today\nTie @today\nAlso undated", "sort @", []string{
			"  ○ Soon @today", "  ○ Tie @today", "▌ ○ Late @wed", "    ○ Z child", "    ○ A child", "  ○ Undated", "  ○ Also undated",
		}},
		{"flag then deadline", "Plain late @+3d\nFlag late ! @+3d\nPlain early @today\nFlag missing !\nFlag early ! @today\nPlain missing", "sort ! @", []string{
			"  ○ Flag early ! @today", "  ○ Flag late ! @wed", "  ○ Flag missing !", "  ○ Plain early @today", "▌ ○ Plain late @wed", "  ○ Plain missing",
		}},
		{"state", "Canceled $canceled\nDone $done\nParked $parked\nNote $note\nWaiting $waiting\nOpen\nDoing $doing\nDoing again $doing", "sort $", []string{
			"  ● Doing", "  ● Doing again", "  ○ Open", "  ◔ Waiting", "  · Note", "  ◌ Parked", "  ✓ Done", "▌ ✕ Canceled",
		}},
		{"text and case ties", "zebra\nBeta\nalpha\nALPHA\nbeta", "sort", []string{
			"  ○ alpha", "  ○ ALPHA", "  ○ Beta", "  ○ beta", "▌ ○ zebra",
		}},
		{"three keys", "Open ! @today\nDoing ! @today $doing\nEarlier @2026-11-14\nLater ! @+3d $doing", "sort ! @ $", []string{
			"  ● Doing ! @today", "▌ ○ Open ! @today", "  ● Later ! @wed", "  ○ Earlier @Nov 14",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := fixture(t, tc.rows)
			parent, cur, steps := h.m.at.root, h.m.current(), len(h.m.undo)
			before := slices.Clone(h.m.tree.Children(parent))
			h.command(tc.command)
			h.want(tc.want...)
			if h.m.current() != cur || len(h.m.undo) != steps+1 || h.msg() != "sorted "+fmt.Sprint(len(before))+" rows" {
				t.Fatalf("sort lost cursor, undo grouping or count: %q", h.msg())
			}
			ordered, gen := h.rows(), h.m.tree.Gen()
			h.command(tc.command)
			if h.rows() != ordered || h.m.tree.Gen() != gen || len(h.m.undo) != steps+1 || h.msg() != "already in order" {
				t.Fatal("sorting an ordered span changed rows or recorded an undo step")
			}
			h.press("u")
			if !slices.Equal(h.m.tree.Children(parent), before) || len(h.m.undo) != steps {
				t.Fatal("one undo did not restore sibling order")
			}
		})
	}

	t.Run("selected span with selected descendants", func(t *testing.T) {
		h := fixture(t, "Before\nZulu\n\tZ child\n\tA child\nAlpha\nAfter")
		h.press("j", "v", "v", "v", "v", "k", "k", "k")
		cur, picked, steps := h.m.current(), maps.Clone(h.m.picked), len(h.m.undo)
		kids := slices.Clone(h.m.tree.Children(h.m.at.root))
		left, right := *h.m.tree.Row(kids[0]), *h.m.tree.Row(kids[len(kids)-1])
		h.command("sort")
		h.want("  ○ Before", " ┃○ Alpha", " ┃○ Zulu", "▌┃  ○ Z child", " ┃  ○ A child", "  ○ After")
		if h.m.current() != cur || !maps.Equal(h.m.picked, picked) || len(h.m.undo) != steps+1 || len(h.m.undo[steps]) != 2 || h.msg() != "sorted 2 rows" {
			t.Fatal("sort lost cursor/selection or moved descendants separately")
		}
		if h.m.tree.Row(left.ID).Pos != left.Pos || h.m.tree.Row(right.ID).Pos != right.Pos {
			t.Fatal("sort moved a row outside the selected span")
		}
		if h.m.tree.Row(kids[2]).Pos <= left.Pos || h.m.tree.Row(kids[1]).Pos >= right.Pos {
			t.Fatal("sort escaped the original span")
		}
		h.press("u")
		if !slices.Equal(h.m.tree.Children(h.m.at.root), kids) {
			t.Fatal("undo did not restore selected span")
		}
	})

	for _, place := range []string{"gap", "different parents", "list", "filter", "flat filter", "unknown key"} {
		t.Run("refuses "+place, func(t *testing.T) {
			h := fixture(t, "Zulu\n\tChild\nBeta\nAlpha")
			command, message := "sort", "select rows that sit together to move them"
			switch place {
			case "gap":
				h.press("v", "j", "j", "v")
			case "different parents":
				h.press("j", "v", "v")
			case "list":
				h.press("t", "f", `"today"`, "enter")
				message = "a list has no order"
			case "filter", "flat filter":
				h.press("/", `"a"`)
				if place == "flat filter" {
					h.press("ctrl+t")
				}
				h.press("enter")
				message = "clear the filter first"
			case "unknown key":
				command, message = "sort @ ! bogus", "unknown sort key: bogus"
			}
			before, gen, steps, picked := h.rows(), h.m.tree.Gen(), len(h.m.undo), maps.Clone(h.m.picked)
			h.command(command)
			if !strings.Contains(h.status(), message) || h.rows() != before || h.m.tree.Gen() != gen || len(h.m.undo) != steps || !maps.Equal(picked, h.m.picked) {
				t.Fatalf("refusal changed rows or had wrong message: %q\n%s", h.status(), h.rows())
			}
		})
	}

	t.Run("Projects keeps reserved roots in place", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("Zulu\nAlpha\nBeta")
		h.press("/", `"a"`, "enter")
		h.command("save letters") // Ensure the reserved filters row exists too.
		h.press("esc", "g", "g")
		inbox, filters := *h.m.tree.Row(inboxID), *h.m.tree.Row(filtersID)
		h.command("sort")
		h.want("  · Alpha", "  · Beta", "▌ · Zulu")
		if h.m.tree.Row(inboxID).Pos != inbox.Pos || h.m.tree.Row(filtersID).Pos != filters.Pos || h.msg() != "sorted 3 rows" {
			t.Fatal("sort included a reserved root")
		}
	})

	t.Run("empty outline", func(t *testing.T) {
		h := start(t)
		gen, steps := h.m.tree.Gen(), len(h.m.undo)
		h.command("sort")
		if h.msg() != "nothing to sort" || h.m.tree.Gen() != gen || len(h.m.undo) != steps {
			t.Fatal("sorting an empty pane changed it")
		}
	})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImportReadsWhatExportWrote(t *testing.T) {
	h := work(t)
	h.press("a", `"Loose end #home"`, "enter", "esc")
	out := filepath.Join(t.TempDir(), "out.txt")
	h.command("export " + out)

	fresh := start(t).wide()
	fresh.press("a", `"Already here"`, "enter", "esc")
	fresh.command("import " + out)
	if fresh.msg() != "imported 7 rows from "+out {
		t.Fatalf("msg = %q", fresh.msg())
	}
	fresh.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"▌   ○ Refactor auth #bug",
	)
	// The Inbox line is the Inbox again, not a project of that name.
	fresh.press("f", "enter")
	fresh.want("▌ ○ Already here", "  ○ Loose end #home")
	back := filepath.Join(t.TempDir(), "back.txt")
	fresh.command("export " + back)
	if a, b := readFile(t, out), readFile(t, back); strings.Replace(b, "\tAlready here\n", "", 1) != a {
		t.Fatalf("round trip:\n%s\nwant:\n%s", b, a)
	}
	// It is one undo step.
	fresh.press("u", "f", `"Projects"`, "enter")
	if len(fresh.m.vis) != 0 || len(fresh.m.tree.Children(inboxID)) != 1 {
		t.Fatalf("undo left:\n%s", fresh.rows())
	}

	// Inside a project the lines are rows after the cursor, Inbox included.
	h.press("f", `"Alpha"`, "enter")
	h.command("import " + out)
	if got := h.shown(); !strings.HasPrefix(got, "Fix login, Inbox, Loose end, Beta, Fix cache, Alpha, Fix login") {
		t.Fatalf("imported into a project: %q", got)
	}
	h.press("u")
	for _, refused := range []string{"import", "import " + filepath.Join(t.TempDir(), "missing.txt")} {
		h.command(refused)
		if len(h.m.vis) != 3 || h.msg() == "" {
			t.Fatalf(":%s gave %q", refused, h.msg())
		}
	}
	h.press("/", `"docs"`, "enter")
	h.command("import " + out)
	if h.msg() != "import into an outline, with nothing selected" {
		t.Fatalf("msg = %q", h.msg())
	}
}

func TestReadingAnOutlineAgainSaysNothingIsHeld(t *testing.T) {
	h := start(t)
	h.pasteText("Docket\n\tFirst")
	h.command("e")
	for line, want := range map[string]string{
		"e":           "nothing held here: an outline is read as it changes",
		"e notes.txt": ":e reads the pane's rows again; it opens no file",
	} {
		h.command(line)
		if got := h.msg(); got != want {
			t.Fatalf(":%s says %q, want %q", line, got, want)
		}
	}
}

func TestReadingAnOutlineAgainLetsAHeldClosedRowGo(t *testing.T) {
	h := start(t)
	h.pasteText("Docket\n\tFirst\n\tSecond")
	h.press("f", `"docket"`, "enter")
	h.command("closed")
	h.press("gg", "x") // First closes and stays where it stood
	if !strings.Contains(h.rows(), "First") {
		t.Fatalf("a row closed here left at once: %q", h.rows())
	}
	h.command("e")
	if got := h.msg(); got != "read again · 1 gone" {
		t.Fatalf("message = %q", got)
	}
	if strings.Contains(h.rows(), "First") || !strings.Contains(h.rows(), "Second") {
		t.Fatalf(":e kept the closed row: %q", h.rows())
	}
}

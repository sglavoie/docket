package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

// work is a wide screen over two projects holding four tasks.
func work(t *testing.T) *harness {
	h := start(t).wide()
	h.press("o", `"Alpha"`, "enter", "tab", `"Fix login #bug !"`, "enter", `"Write docs #docs @fri"`, "enter", `"Refactor auth #bug"`, "esc")
	h.press("g", "g", "O", `"Beta"`, "enter", "tab", `"Fix cache #bug"`, "esc")
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	return h
}

func (h *harness) bottom() string {
	lines := h.lines()
	return strings.TrimSpace(lines[len(lines)-1])
}

func TestFilterNarrowsAsItIsTypedAndKeepsContext(t *testing.T) {
	h := work(t)
	h.press("/", `"#bug"`)
	// The cursor is on what was found, not on the row kept above it.
	h.want(
		"  ▾ Beta",
		h.edge("▌   ○ Fix cache", "#bug"),
		"  ▾ Alpha",
		h.edge("    ○ Fix login !", "#bug"),
		h.edge("    ○ Refactor auth", "#bug"),
	)
	if h.bottom() != "Filter › #bug   3 matches · in context · #bug" {
		t.Fatalf("prompt = %q", h.bottom())
	}
	h.press("ctrl+t")
	h.want(
		h.edge("▌ ○ Fix cache", "#bug · Beta"),
		h.edge("  ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	h.press("enter")
	if h.header() != "Projects  · 3 to do  / #bug  (flat)" {
		t.Fatalf("header = %q", h.header())
	}

	// A row that stops matching stays until the query changes, and the
	// tree cannot be restructured through a filter.
	h.press("x", "-", `"#bug"`, "enter")
	h.want(
		h.edge("▌ ✓ Fix cache", "Beta"),
		h.edge("  ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	h.press("o")
	if h.msg() != "clear the filter first (Esc)" {
		t.Fatalf("msg = %q", h.msg())
	}

	// Enter works inside a match and Esc returns to the same filter; a
	// second Esc clears it and keeps the cursor on its row.
	h.press("j", "enter")
	if h.header() != "Alpha › Fix login" {
		t.Fatalf("header = %q", h.header())
	}
	h.press("esc")
	h.want(
		h.edge("  ✓ Fix cache", "Beta"),
		h.edge("▌ ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	h.press("esc")
	h.want(
		"  ▾ Beta",
		"    ✓ Fix cache",
		"  ▾ Alpha",
		"▌   ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestFilterWrapsStatusInContextAndFlat(t *testing.T) {
	h := work(t)
	h.m.Update(tea.WindowSizeMsg{Width: 24, Height: 16})
	h.press("/", `"#docs"`)
	h.want("  ▾ Alpha", "▌   ○ Write docs", h.edge("▌", "@fri #docs"))
	h.press("ctrl+t")
	h.want("▌ ○ Write docs", h.edge("▌", "@fri #docs · Alpha"))
}

func TestFilterGrammar(t *testing.T) {
	h := work(t)
	h.press("x", "/", "ctrl+t", "esc") // Fix cache is done; filters are flat from here
	cases := map[string][]string{
		"fix":          {"Fix login", "Fix cache"}, // a closed row goes last
		"FIX -cache":   {"Fix login"},
		"fix !":        {"Fix login"},
		"-! #bug":      {"Refactor auth", "Fix cache"},
		"#bug -$done":  {"Fix login", "Refactor auth"},
		"$done":        {"Fix cache"},
		"$note":        {"Beta", "Alpha"},
		"@":            {"Write docs"},
		"-@ $open":     {"Fix login", "Refactor auth"},
		"@fri":         {"Write docs"},
		"@week":        {"Write docs"},
		"@overdue":     nil,
		"@nonsense":    nil,
		"#docs #bug":   nil,
		"auth -#docs":  {"Refactor auth"},
		"refactor   $": {"Refactor auth"},
	}
	for query, want := range cases {
		h.press("/", `"`+query+`"`)
		var got []string
		for _, v := range h.m.vis {
			got = append(got, h.m.tree.Row(v.id).Text())
		}
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Errorf("filter %q = %v, want %v", query, got, want)
		}
		h.press("esc")
	}
	h.press("/", `"@overdue"`, "enter")
	h.want("  Nothing matches. Esc drops the filter.")
}

func TestSelectionActsOnEveryRowAndStampsSigils(t *testing.T) {
	h := work(t)
	h.press("j", "j", "v", "v")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		" ┃  ○ Fix login ! #bug",
		" ┃  ○ Write docs @fri #docs",
		"▌   ○ Refactor auth #bug",
	)
	if !strings.HasSuffix(h.bottom(), "2 selected · Esc clears") {
		t.Fatalf("status = %q", h.bottom())
	}

	h.press("#")
	h.wantList([]string{"bug   3", "docs  1"}, "")
	h.wantStatus("Stamp › #   2 rows · -#tag and -@ remove")
	h.press(`"urgent @tom $w"`, "enter", "-", `"#bug -@ -#docs"`, "enter", "!")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		" ┃  ◔ Fix login ! #urgent",
		" ┃  ◔ Write docs ! #urgent",
		"▌   ○ Refactor auth #bug",
	)
	// All flagged now, so ! clears both; x closes both and reopens both.
	h.press("!", "x")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		" ┃  ✓ Fix login #urgent",
		" ┃  ✓ Write docs #urgent",
		"▌   ○ Refactor auth #bug",
	)
	h.press("x")

	// What works on one row is refused, not quietly aimed at the cursor.
	for _, k := range []string{"A", "o", "O", "enter"} {
		h.press(k)
		if !strings.Contains(h.msg(), "clear the selection") {
			t.Fatalf("%s: msg = %q", k, h.msg())
		}
	}

	// A bulk act is one undo step.
	h.press("d", "d")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		"▌   ○ Refactor auth #bug",
	)
	h.press("u", "esc")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		"▌   ○ Fix login #urgent",
		"    ○ Write docs #urgent",
		"    ○ Refactor auth #bug",
	)
}

func TestAStampThatCannotBeReadChangesNothing(t *testing.T) {
	h := work(t)
	h.press("@", `"fri #ok @nonsense"`, "enter")
	if h.msg() != "cannot read @nonsense: a day reads as @fri, @+3d, @dec4 or @2026-12-04" || h.m.ask == nil {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("esc")
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	h.press("$", `"p"`, "enter")
	h.want(
		"  ▾ Beta",
		"▌   ◌ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestSelectedRowsMoveTogetherInOrder(t *testing.T) {
	h := work(t)
	h.press("j", "j", "v", "v", "m", `"beta"`, "enter")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		" ┃  ○ Fix login ! #bug",
		" ┃  ○ Write docs @fri #docs",
		"  ▾ Alpha",
		"▌   ○ Refactor auth #bug",
	)
	h.press("u")
	h.want(
		"  ▾ Beta",
		"    ○ Fix cache #bug",
		"  ▾ Alpha",
		"▌┃  ○ Fix login ! #bug",
		" ┃  ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestFilteringDropsTheSelection(t *testing.T) {
	h := work(t)
	h.press("j", "j", "v", "v", "/", `"cache"`, "enter", "j", "x")
	h.want(
		"  ▾ Beta",
		h.edge("▌   ✓ Fix cache", "#bug"),
	)
	h.press("esc")
	h.want(
		"  ▾ Beta",
		"▌   ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
}

func TestAListCanBeFiltered(t *testing.T) {
	h := work(t)
	h.press("$", `"w"`, "enter", "j", "j", "$", `"w"`, "enter", "f", `"waiting"`, "enter")
	h.want(
		h.edge("▌ ◔ Fix cache", "#bug · Beta  0d waiting"),
		h.edge("  ◔ Fix login !", "#bug · Alpha  0d waiting"),
	)
	h.press("/", `"login"`, "enter")
	h.want(h.edge("▌ ◔ Fix login !", "#bug · Alpha  0d waiting"))
	h.press("esc")
	h.want(
		h.edge("  ◔ Fix cache", "#bug · Beta  0d waiting"),
		h.edge("▌ ◔ Fix login !", "#bug · Alpha  0d waiting"),
	)
}

// projectsWithNext is four projects whose rows test what a next action is.
func projectsWithNext(t *testing.T) *harness {
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	h.press("o", `"Alpha"`, "enter", "tab",
		`"Later thing @@+3d"`, "enter",
		`"Parked thing $parked"`, "enter", "tab", `"Hidden child $open"`, "enter", "shift+tab",
		`"Chase Bob $waiting"`, "enter",
		`"Fix login $doing #home"`, "enter",
		`"Write docs #home"`, "enter", "shift+tab",
		`"Beta"`, "enter", "tab", `"Spec:"`, "enter", "tab", `"Draft spec"`, "enter", "shift+tab", `"Other"`, "enter", "shift+tab",
		`"Gamma $parked"`, "enter", "tab", `"Ship it $open"`, "enter", "shift+tab",
		`"Delta"`, "enter", "tab", `"Old thing $done"`, "esc",
		"a", `"Inbox task"`, "enter", "esc")
	h.want(
		"  ▾ Alpha",
		"    ○ Later thing @@wed",
		"    ◌ Parked thing",
		"      ○ Hidden child",
		"    ◔ Chase Bob",
		"    ● Fix login #home",
		"    ○ Write docs #home",
		"  ▾ Beta",
		"    ▾ Spec: ───── 0/1",
		"      ○ Draft spec",
		"    ○ Other",
		"  ◌ Gamma",
		"    ○ Ship it",
		"  ▾ Delta",
		"▌   ✓ Old thing",
	)
	return h
}

func TestNextIsTheFirstWorkableRowOfEachProject(t *testing.T) {
	h := projectsWithNext(t)
	h.press("/", `"$next"`)
	h.want(
		"  ▾ Alpha",
		h.edge("▌   ● Fix login", "#home"),
		"  ▾ Beta",
		"    ▾ Spec: ───── 0/1",
		"      ○ Draft spec",
	)
	h.press("ctrl+t")
	h.want(
		h.edge("▌ ● Fix login", "#home · Alpha"),
		h.edge("  ○ Draft spec", "Beta"),
	)
	h.press("esc")

	cases := map[string][]string{
		"$next":         {"Fix login", "Draft spec"},
		"$next #home":   {"Fix login"},
		"-$next #home":  {"Write docs"},
		"$next|waiting": {"Chase Bob", "Fix login", "Draft spec"},
		"$n -$parked":   {"Alpha", "Beta", "Spec:", "Delta"}, // $n is still $note
		"$ne":           nil,                                 // a prefix of next is not next
	}
	for query, want := range cases {
		h.press("/", `"`+query+`"`) // flat since the Tab above
		var got []string
		for _, v := range h.m.vis {
			got = append(got, h.m.tree.Row(v.id).Text())
		}
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Errorf("filter %q = %v, want %v", query, got, want)
		}
		h.press("esc")
	}
}

func TestClosingTheNextActionKeepsItUntilTheQueryIsRead(t *testing.T) {
	h := projectsWithNext(t)
	h.press("/", `"$next"`, "ctrl+t", "enter", "x")
	h.want(
		h.edge("▌ ✓ Fix login", "#home · Alpha"),
		h.edge("  ○ Draft spec", "Beta"),
	)
	h.press("/", "backspace", `"t"`, "enter")
	h.want(
		h.edge("▌ ○ Write docs", "#home · Alpha"),
		h.edge("  ○ Draft spec", "Beta"),
	)
}

func TestNextIsOfferedOnTheFilterLineOnly(t *testing.T) {
	h := projectsWithNext(t)
	h.press("/", `"$nex"`)
	h.wantList([]string{"next"}, "")
	h.press("esc", "o", `"$nex"`)
	if names, _, _ := h.m.valueList(h.m.edit, surfaceRow); len(names) != 0 {
		t.Fatalf("row offers %v", names)
	}
}

// deadlines is two projects whose rows are due on either side of Friday.
// The clock reads Sunday 2026-11-15, so fri is 2026-11-20.
func deadlines(t *testing.T) *harness {
	h := start(t)
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	h.press("o", `"Alpha"`, "enter", "tab",
		`"Late @12-31"`, "enter",
		`"Soon @fri"`, "enter",
		`"None"`, "enter",
		`"Now @today"`, "enter",
		`"Shut @tom $done"`, "enter",
		`"Also fri @11-20"`, "enter", "shift+tab",
		`"Beta"`, "enter", "tab",
		`"Past @2026-11-01"`, "enter",
		`"Week @+1w"`, "esc")
	return h
}

func (h *harness) shown() string {
	var got []string
	for _, v := range h.m.vis {
		got = append(got, h.m.tree.Row(v.id).Text())
	}
	return strings.Join(got, ", ")
}

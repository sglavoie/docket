package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Refactor auth #bug",
	)
	if h.bottom() != "Filter › #bug   3 matches · in context · #bug" {
		t.Fatalf("prompt = %q", h.bottom())
	}
	h.press("ctrl+t")
	h.want(
		"▌ ○ Fix cache #bug · Beta",
		"  ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
	)
	h.press("enter")
	if h.header() != "Projects  · 3 to do  / #bug  (flat)" {
		t.Fatalf("header = %q", h.header())
	}

	// A row that stops matching stays until the query changes, and the
	// tree cannot be restructured through a filter.
	h.press("x", "-", `"#bug"`, "enter")
	h.want(
		"▌ ✓ Fix cache · Beta",
		"  ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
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
		"  ✓ Fix cache · Beta",
		"▌ ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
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
		"▌   ✓ Fix cache #bug",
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
		h.edge("▌ ◔ Fix cache #bug · Beta", "0d waiting"),
		h.edge("  ◔ Fix login ! #bug · Alpha", "0d waiting"),
	)
	h.press("/", `"login"`, "enter")
	h.want(h.edge("▌ ◔ Fix login ! #bug · Alpha", "0d waiting"))
	h.press("esc")
	h.want(
		h.edge("  ◔ Fix cache #bug · Beta", "0d waiting"),
		h.edge("▌ ◔ Fix login ! #bug · Alpha", "0d waiting"),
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
		"▌   ● Fix login #home",
		"  ▾ Beta",
		"    ▾ Spec: ───── 0/1",
		"      ○ Draft spec",
	)
	h.press("ctrl+t")
	h.want(
		"▌ ● Fix login #home · Alpha",
		"  ○ Draft spec · Beta",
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
		"▌ ✓ Fix login #home · Alpha",
		"  ○ Draft spec · Beta",
	)
	h.press("/", "backspace", `"t"`, "enter")
	h.want(
		"▌ ○ Write docs #home · Alpha",
		"  ○ Draft spec · Beta",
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

func TestDeadlineRangesHoldForOpenRowsSoonestFirst(t *testing.T) {
	h := deadlines(t)
	h.press("/", "ctrl+t", "esc") // flat from here
	byFri := "Past, Now, Soon, Also fri"
	cases := map[string]string{
		"@<fri":           byFri,
		"@<11-20":         byFri,
		"@<2026-11-20":    byFri,
		"@<+5d":           byFri,
		"@<+0w":           "Past, Now", // the boundary day is included
		"@<today":         "Past, Now",
		"@<tom":           "Past, Now", // a closed row is left out
		"@>fri":           "Soon, Also fri, Week, Late",
		"@>+1w":           "Week, Late",
		"@>TOM":           "Soon, Also fri, Week, Late",
		"@<fri|overdue":   byFri,
		"-@<fri":          "Alpha, Late, None, Beta, Week, Shut", // no deadline included, outline order, closed last
		"@<fri -@overdue": "Now, Soon, Also fri",
		"@fri":            "Soon, Also fri",
		"@ -$done":        "Past, Now, Soon, Also fri, Week, Late",
		"$open -@<fri":    "Late, None, Week", // negated: outline order
		"@<firday":        "",
		"@<":              "",
	}
	for query, want := range cases {
		h.press("/", `"`+query+`"`)
		if got := h.shown(); got != want {
			t.Errorf("filter %q = %q, want %q", query, got, want)
		}
		h.press("esc")
	}

	// In context the order is the outline's, ancestors kept.
	h.press("/", `"@<fri"`, "ctrl+t")
	if got := h.shown(); got != "Alpha, Soon, Now, Also fri, Beta, Past" {
		t.Errorf("in context = %q", got)
	}
	h.press("esc")

	// Nothing in the outline moves.
	h.want(
		"▌ ▾ Alpha",
		"    ○ Late @Dec 31",
		"    ○ Soon @fri",
		"    ○ None",
		"    ○ Now @today",
		"    ✓ Shut @tomorrow",
		"    ○ Also fri @fri",
		"  ▾ Beta",
		"    ○ Past @Nov 1",
		"    ○ Week @Nov 22",
	)
}

func TestAListFilterKeepsTheListOrder(t *testing.T) {
	h := deadlines(t)
	h.press("k", "t", "g", "g", "j", "j", "t", "f", `"Today"`, "enter")
	if got := h.shown(); got != "Past, Soon" {
		t.Fatalf("today = %q", got)
	}
	h.press("/", `"@<fri"`)
	if got := h.shown(); got != "Past, Soon" {
		t.Errorf("filtered today = %q", got)
	}
}

func TestDeadlineRangesAreColouredOnTheFilterLine(t *testing.T) {
	h := deadlines(t)
	h.press("/", `"@<+30d @<firday"`)
	raw := h.m.View().Content
	if !strings.Contains(raw, darkPalette.accent+"@<+30d"+sgrReset) {
		t.Errorf("@<+30d is not shown as a sigil:\n%q", raw)
	}
	if !strings.Contains(raw, darkPalette.warn+"@<firday"+sgrReset) {
		t.Errorf("@<firday is not flagged:\n%q", raw)
	}
}

// selected names the selected rows in the order the pane shows them.
func (h *harness) selected() string {
	var got []string
	for _, v := range h.m.vis {
		if h.m.picked[v.id] {
			got = append(got, h.m.tree.Row(v.id).Text())
		}
	}
	if len(got) != len(h.m.picked) {
		h.t.Fatalf("%d selected, %d of them shown", len(h.m.picked), len(got))
	}
	return strings.Join(got, ", ")
}

// A flat filter puts closed rows last when the query is read; a row closed
// while it shows stays where it is until the query is read again.
func TestAFlatFilterSinksClosedRows(t *testing.T) {
	h := work(t)
	h.press("/", "ctrl+t", `"#bug"`, "enter")
	h.want(
		"▌ ○ Fix cache #bug · Beta",
		"  ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
	)
	h.press("x")
	h.want(
		"▌ ✓ Fix cache #bug · Beta",
		"  ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
	)
	h.press("esc", "/", `"#bug"`, "enter")
	h.want(
		"▌ ○ Fix login ! #bug · Alpha",
		"  ○ Refactor auth #bug · Alpha",
		"  ✓ Fix cache #bug · Beta",
	)
}

func TestFilterPhrase(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tPer the spec: $note\n\t\tBuild it $open\n\tWork PER THE SPEC today $open\n\tThe spec per review $open\n\tCut 5\" board $open\n\tRead a|b ( c ) $open")
	filter := func(query string) {
		h.press("/")
		// Send quotes as keys: the harness's quoted tokens trim edge quotes.
		for _, r := range query {
			h.press(string(r))
		}
	}
	h.press("/", "ctrl+t", "esc")
	for query, want := range map[string]string{
		`"per the spec"`:                        "Per the spec:, Work PER THE SPEC today",
		`"PER THE SPEC"`:                        "Per the spec:, Work PER THE SPEC today",
		`$ -"per the spec"`:                     `Build it, The spec per review, Cut 5" board, Read a|b ( c )`,
		`"per the spec`:                         "Per the spec:, Work PER THE SPEC today",
		`^"per the spec"`:                       "Build it",
		`<"per the spec"`:                       "Build it",
		`_"build it"`:                           "Project, Per the spec:",
		`>"build it"`:                           "Per the spec:",
		`"per the spec" $open`:                  "Work PER THE SPEC today",
		`"per the spec"|"build it"`:             "Per the spec:, Build it, Work PER THE SPEC today",
		`"a|b ( c )"`:                           "Read a|b ( c )",
		`5" board`:                              `Cut 5" board`,
		`"per  the spec"`:                       "",
		`( "per the spec" | "build it" ) $open`: "Build it, Work PER THE SPEC today",
	} {
		filter(query)
		if got := h.shown(); got != want {
			t.Errorf("filter %q = %q, want %q", query, got, want)
		}
		h.press("esc")
	}
	// Keep, recall, and find with the same phrase, including after restart.
	filter(`"per the spec"`)
	h.press("enter", ":", `"save phrase"`, "enter", "esc", "g", "g", "n")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "Per the spec:" {
		t.Fatalf("n found %q", got)
	}
	h.press("n")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "Work PER THE SPEC today" {
		t.Fatalf("second n found %q", got)
	}
	h.press("N")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "Per the spec:" {
		t.Fatalf("N found %q", got)
	}
	again := reopen(t, h)
	again.press("F", `"/phrase"`, "enter")
	if got := again.shown(); got != "Per the spec:, Work PER THE SPEC today" {
		t.Fatalf("saved phrase = %q", got)
	}
	if got := strings.Join(List(h.m.tree, h.st, `"per the spec" $open`, h.now), "|"); got != "Work PER THE SPEC today $open\tProject" {
		t.Fatalf("List phrase = %q", got)
	}
}

func TestFilterPhraseEmptyPassedOver(t *testing.T) {
	h := work(t)
	filter := func(query string) {
		h.press("/")
		for _, r := range query {
			h.press(string(r))
		}
	}
	for _, flat := range []bool{false, true} {
		h.press("/")
		if flat {
			h.press("ctrl+t")
		}
		h.press(`"$ "`)
		want := h.rows()
		h.press("esc")
		for _, prefix := range []string{"", "-", "^", "-^", "_", "-_", "<", "-<", ">", "->"} {
			for _, phrase := range []string{`"`, `""`, `""|""`} {
				query := "$ " + prefix + phrase
				filter(query)
				if got := h.rows(); got != want {
					t.Errorf("filter %q (flat %t) =\n%s\nwant:\n%s", query, flat, got, want)
				}
				h.press("enter")
				if got := h.rows(); got != want {
					t.Errorf("kept filter %q changed rows: %s", query, got)
				}
				h.press("esc")
				if got, want := strings.Join(List(h.m.tree, h.st, query, h.now), "\n"), strings.Join(List(h.m.tree, h.st, "$", h.now), "\n"); got != want {
					t.Errorf("List %q = %q, want %q", query, got, want)
				}
			}
		}
	}
	// An empty alternative must not override a populated phrase. As soon
	// as a negated phrase has text, it narrows the pane, even before closing.
	for query, want := range map[string]string{
		`$ ""|"fix"`: "Fix cache, Fix login",
		`$ "fix"|"`:  "Fix cache, Fix login",
		`$ -"fix`:    "Write docs, Refactor auth",
		`$ -"fix"`:   "Write docs, Refactor auth",
	} {
		filter(query)
		if got := h.shown(); got != want {
			t.Errorf("filter %q = %q, want %q", query, got, want)
		}
		h.press("esc")
	}
}

func TestFilterPhraseNotStyledAsSigils(t *testing.T) {
	for _, tc := range []struct {
		query, styled, rest string
	}{
		{query: `"costs $5 total`},
		{query: `"costs $5 total"`},
		{query: `"call $wa`},
		{query: `"call $wa"`},
		{query: `"call #do`},
		{query: `"call @to`},
		{query: `"call $open #docs @today ! ( ) | @nope"`},
		{query: `-^"call $wa`},
		{query: `_"call $wa"`},
		{query: `<"call $wa`},
		{query: `>"call $wa"`},
		{query: `plain|"call $wa`},
		{query: `"call |$wa`},
		{query: `"call |$wa"`},
		{query: `"call $wa"|"costs $5 total"`},
		{query: `"café  $open   #docs"`},
		{query: `"call $wa" $open`, styled: `"call $wa" ` + darkPalette.accent + "$open" + sgrReset},
		{query: `"call $wa"|$open`, styled: `"call $wa"|` + darkPalette.accent + "$open" + sgrReset},
		{query: `"call $wa" $wa`, styled: `"call $wa" ` + darkPalette.accent + "$wa" + sgrReset, rest: "iting"},
		{query: `"call $wa"|$wa`, styled: `"call $wa"|` + darkPalette.accent + "$wa" + sgrReset, rest: "iting"},
		{query: `"call $wa"|@nope`, styled: `"call $wa"|` + darkPalette.warn + "@nope" + sgrReset},
		{query: `5" $wa`, styled: `5" ` + darkPalette.accent + "$wa" + sgrReset, rest: "iting"},
	} {
		// TempDir uses the test name; keep URI fragments out of SQLite paths.
		t.Run(strings.ReplaceAll(tc.query, "#", "tag"), func(t *testing.T) {
			h := work(t)
			h.press("/")
			for _, r := range tc.query {
				h.press(string(r))
			}
			want := tc.styled
			if want == "" {
				want = tc.query
			}
			lines := strings.Split(h.m.View().Content, "\n")
			if got := strings.ReplaceAll(lines[len(lines)-1], darkPalette.text, ""); !strings.HasPrefix(got, darkPalette.accent+"Filter › "+sgrReset+want+"   ") {
				t.Errorf("filter line = %q; want typed text %q", got, want)
			}
			if tc.rest != "" {
				h.wantList([]string{"waiting"}, "")
			} else if items, _, _ := h.m.promptItems(h.m.ask); len(items) != 0 {
				t.Errorf("filter offered %v", items)
			}
			h.press("right")
			if got := h.m.at.query; got != tc.query+tc.rest {
				t.Errorf("right arrow produced %q; want %q", got, tc.query+tc.rest)
			}
		})
	}
	t.Run("phrase begins before visible window", func(t *testing.T) {
		h := start(t)
		h.press("/")
		for _, r := range `"a very long phrase with a price of $5 and state $open` {
			h.press(string(r))
		}
		line, _, _ := h.m.statusLine(28, "", false)
		text := strings.TrimPrefix(line, darkPalette.accent+"Filter › "+sgrReset)
		if !strings.Contains(text, "$open") || strings.Contains(text, darkPalette.accent) || strings.Contains(text, darkPalette.warn) {
			t.Fatalf("scrolled phrase = %q", text)
		}
	})
}

func TestFilterFirst(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tLater @@9999-12-31 $open\n\tParked $parked\n\t\tHidden $open\n\tWaiting $waiting\n\tFirst #home $doing\n\t\tChild $open\n\t\tSecond child $open\n\tSecond #home $open\n\tHeading: $note\n\t\tFuture @@9999-12-31 $open\n\t\tFinished $done\n\t\tCanceled $canceled\n\t\tHeading first $open\n\t\tHeading second $doing\nOther\n\tOther first $open\nClosed $done\n\tClosed child $open\nCanceled project $canceled\n\tCanceled child $open\nParked project $parked\n\tParked child $open")
	h.press("a", `"Inbox first"`, "enter", `"Inbox second"`, "enter", "esc")
	h.filters(map[string]string{
		"$first":         "First, Child, Heading first, Other first",
		"$FIRST":         "First, Child, Heading first, Other first",
		"$first -<$":     "First, Heading first, Other first",
		"$first #home":   "First",
		"-$first #home":  "Second",
		"$first|waiting": "Waiting, First, Child, Heading first, Other first",
		"$next":          "First, Other first",
	})
	h.press("/", `"$fir"`)
	h.wantList([]string{"first"}, "")
	h.press("right")
	if !strings.Contains(h.m.View().Content, darkPalette.accent+"$first"+sgrReset) {
		t.Fatal("$first is not coloured as a filter word")
	}
	h.press("enter", ":", `"save first"`, "enter", "esc", "g", "g", "n")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "First" {
		t.Fatalf("n found %q", got)
	}
	h.press("n", "N")
	if got := h.m.tree.Row(h.m.current()).Text(); got != "First" {
		t.Fatalf("N found %q", got)
	}
	again := reopen(t, h)
	again.press("F", `"/first"`, "enter")
	if got := again.shown(); got != "First, Child, Heading first, Other first" {
		t.Fatalf("saved first = %q", got)
	}
	want := "Inbox first $open\tInbox|First #home $doing\tProject|Heading first $open\tProject › Heading|Other first $open\tOther"
	if got := strings.Join(List(h.m.tree, h.st, "$first -<$", h.now), "|"); got != want {
		t.Fatalf("List first = %q, want %q", got, want)
	}
	// A held filter keeps its rows; rereading it advances each parent's pick.
	again.press("g", "g", "x")
	if got := again.shown(); got != "First, Child, Heading first, Other first" {
		t.Fatalf("held first = %q", got)
	}
	again.press("/", "backspace", `"t"`, "enter")
	if got := again.shown(); got != "Child, Second, Heading first, Other first" {
		t.Fatalf("reread first = %q", got)
	}
	// Filter words remain text on the row and stamp surfaces.
	if _, bad := parseStamp("$first", h.m.today()); bad != "$first" {
		t.Fatal("$first became a stamp state")
	}
}

// $project holds for the top-level rows, so the parked projects the sidebar
// counts can be listed by name.
func TestFilterProject(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tTask $open\n\tShelved $parked\nBeta $parked\n\tInside $open\nGamma $done")
	h.press("a", `"Inbox row"`, "enter", "esc")
	h.press("f", `"Projects"`, "enter")
	h.filters(map[string]string{
		"$project":         "Alpha, Beta, Gamma",
		"$PROJECT":         "Alpha, Beta, Gamma",
		"$parked $project": "Beta",
		"$parked":          "Shelved, Beta",
		"-$project $open":  "Task, Inside",
		"$project|done":    "Alpha, Beta, Gamma",
		"$p":               "Shelved, Beta", // still a state's prefix
	})
	h.press("/", `"$parked $project"`)
	if !strings.Contains(h.bottom(), "a project") {
		t.Fatalf("read back = %q", h.bottom())
	}
	h.press("esc", "/", `"$pr"`)
	h.wantList([]string{"project"}, "")
	h.press("esc")
	if got := strings.Join(List(h.m.tree, h.st, "$parked $project", h.now), "|"); got != "Beta $parked\t" {
		t.Fatalf("List = %q", got)
	}
	if _, bad := parseStamp("$project", h.m.today()); bad != "$project" {
		t.Fatal("$project became a stamp state")
	}
}

func TestAFilterDrawsWhatItFoundOnItsMatches(t *testing.T) {
	h := start(t)
	h.press("o", `"Plan"`, "enter", "tab", `"Ask about the grant budget #money"`, "enter",
		`"Grant writing workshop"`, "enter", `"Pay rent -- per the spec"`, "esc")
	h.press("/", `"grant"`)
	if got := h.marked(); !slices.Equal(got, []string{"grant", "Grant"}) {
		t.Fatalf("marked %q", got)
	}
	// A phrase marks every word it covers, and a tag the tag it names.
	h.press("esc", "/", `"`, `"per the"`, `"`, `" spec | #money"`)
	if got := h.marked(); !slices.Equal(got, []string{"#money", "per", "the", "spec"}) {
		t.Fatalf("marked %q", got)
	}
	// What a term excludes, or finds on other rows, is not drawn.
	h.press("esc", "/", `"-grant ^plan rent"`)
	if got := h.marked(); !slices.Equal(got, []string{"rent"}) {
		t.Fatalf("marked %q", got)
	}
	h.press("esc", "/", `"budget -( rent | workshop )"`)
	if got := h.marked(); !slices.Equal(got, []string{"budget"}) {
		t.Fatalf("marked %q", got)
	}
	// Without a filter nothing is marked.
	h.press("esc", "esc")
	if got := h.marked(); len(got) != 0 {
		t.Fatalf("marked %q", got)
	}
}

func TestFilterGroupsWithBarsAndBrackets(t *testing.T) {
	h := work(t)
	h.filters(map[string]string{
		// A bar standing alone splits the terms around it into alternatives.
		"#docs | !":          "Fix login, Write docs",
		"#bug cache | #docs": "Fix cache, Write docs",
		"fix | docs | auth":  "Fix cache, Fix login, Write docs, Refactor auth",
		// Brackets standing alone set a part off as one term.
		"fix ( #docs | cache )":      "Fix cache",
		"#bug -( cache | ! )":        "Refactor auth",
		"( #bug ! ) | ( docs @fri )": "Write docs, Fix login", // a deadline term: soonest first
		"( ( fix ) -( login ) )":     "Fix cache",
		"-( #bug ) $":                "Write docs",
		// A bar inside a word still offers alternatives for that word.
		"#docs|bug -( fix )": "Write docs, Refactor auth",
		// A part left open or empty while typing is passed over.
		"#docs |":   "Write docs",
		"| #docs":   "Write docs",
		"( #docs":   "Write docs",
		"#docs )":   "Write docs",
		"#docs ( )": "Write docs",
		"( )":       "",
	})
	// The marks are coloured as part of the grammar.
	h.press("/", `"( #bug | ! )"`)
	if !strings.Contains(h.m.View().Content, darkPalette.accent+"("+sgrReset) || !strings.Contains(h.m.View().Content, darkPalette.accent+"|"+sgrReset) {
		t.Fatal("a bracket or a bar standing alone is not drawn as grammar")
	}
}

func TestFilterReadsTheParentAndTheChildren(t *testing.T) {
	h := branches(t)
	h.filters(map[string]string{
		// ^ is any ancestor and < the parent only.
		"^alpha": "a1, a2, deep, a3",
		"<alpha": "a1, a2, a3",
		"<a2":    "deep",
		// _ is any row beneath and > the rows directly under.
		"_deep":                  "Alpha:, a2",
		">deep":                  "a2",
		">a1|b1":                 "Alpha:, Beta:",
		"-<alpha|beta":           "Alpha:, deep, Beta:, Gamma, Delta milk:",
		"->a a":                  "a1, a2, a3, Beta:, Gamma, Delta milk:", // holding an a, with no child that does
		"<alpha -a2":             "a1, a3",
		"< a1":                   "a1", // a bare mark is still being typed
		"<<a":                    "",   // doubled, it is text
		"( <alpha | <beta ) -a1": "a2, a3, b1 milk",
	})
	// The parent may sit above the pane's root.
	h.press("g", "g", "enter")
	h.filters(map[string]string{"<alpha": "a1, a2, a3", "<project": ""})
}

func TestFilterReadsToday(t *testing.T) {
	h := work(t)
	h.press("t")
	h.filters(map[string]string{
		"$today":         "Fix cache",
		"-$today #bug":   "Fix login, Refactor auth",
		"$today|next":    "Fix cache, Fix login",
		"_$today":        "Beta",
		"$today | #docs": "Fix cache, Write docs",
	})
	h.press("/", `"$to"`)
	h.wantList([]string{"today"}, "")
}

func TestFilterReadsMissedPicks(t *testing.T) {
	h := work(t)
	h.press("t", "j", "j", "t", "j", "t", "j", "t")
	h.press("k", "x") // Write docs is closed on the day it was picked
	h.clock = h.clock.Add(24 * time.Hour)
	// What was left undone is carried into the new day; what was closed is not.
	h.filters(map[string]string{
		"$missed":      "Fix cache, Fix login, Refactor auth",
		"$today":       "Fix cache, Fix login, Refactor auth",
		"$missed #bug": "Fix cache, Fix login, Refactor auth",
		"-$missed $":   "Write docs",
	})
	// t lets a carried pick go, and a row picked today was not carried.
	for _, row := range []string{"fix login", "write docs", "refactor"} {
		h.press("f", `"`+row+`"`, "enter", "t")
	}
	for query, want := range map[string]string{
		// f zoomed into Alpha, so Beta is out of the pane.
		"$missed": "",
		"$today":  "Write docs",
	} {
		h.press("/", `"`+query+`"`, "ctrl+t")
		if got := h.shown(); got != want {
			t.Errorf("filter %q = %q, want %q", query, got, want)
		}
		h.press("esc")
	}
	h.press("/", `"$mi"`)
	h.wantList([]string{"missed"}, "")
}

func TestAFilterShowsMatchesInsideFoldedRows(t *testing.T) {
	h := work(t)
	h.press("G", "h", "h", "h")
	h.want("  ▾ Beta", "    ○ Fix cache #bug", "▌ ▸ Alpha +3")
	h.press("/", `"#docs"`, "enter")
	h.want("  ▾ Alpha", "▌   ○ Write docs @fri #docs")
	// The outline's fold never hides a match: h on a row with nothing
	// under it steps to its parent.
	h.press("h")
	h.want("▌ ▾ Alpha", "    ○ Write docs @fri #docs")
	h.press("l")
	h.want("  ▾ Alpha", "▌   ○ Write docs @fri #docs")
	h.press("h", "h")
	// The filter folds on its own, counting the rows it found under the fold.
	h.want("▌ ▸ Alpha +1")
	h.press("l")
	h.want("▌ ▾ Alpha", "    ○ Write docs @fri #docs")
	h.press("h")
	h.want("▌ ▸ Alpha +1")
	// Its folds are never saved, and the outline's are kept for afterwards.
	if folds, _ := h.st.Folds(); len(folds) != 1 {
		t.Fatalf("stored folds = %v", folds)
	}
	h.press("esc")
	h.want("  ▾ Beta", "    ○ Fix cache #bug", "▌ ▸ Alpha +3")
	// A changed query starts with no folds of its own.
	h.press("/", `"#docs"`, "enter")
	h.want("  ▾ Alpha", "▌   ○ Write docs @fri #docs")
}

func TestFilterAlternativesAndChangedSince(t *testing.T) {
	h := work(t)
	filter := func(q string, rows ...string) {
		t.Helper()
		h.press("esc", "/", `"`+q+`"`)
		if !h.m.at.flat {
			h.press("ctrl+t")
		}
		h.want(rows...)
		h.press("esc")
	}
	h.press("x") // Fix cache is done today
	filter("#docs|nothere", "▌ ○ Write docs @fri #docs · Alpha")
	filter("$done|doing", "▌ ✓ Fix cache #bug · Beta")
	filter("login|cache", "▌ ○ Fix login ! #bug · Alpha", "  ✓ Fix cache #bug · Beta")
	filter("-login|cache #bug", "▌ ○ Refactor auth #bug · Alpha")
	// An alternative the sigil cannot read leaves the word as text.
	filter("$done|zzz", "  Nothing matches.")

	// Ten days on, another row is closed: ~ reads when the state changed.
	h.clock = h.clock.Add(10 * 24 * time.Hour)
	h.press("G", "x")
	// A flat list ordered by change reads in days, under a rule naming each.
	today, nov15 := ruleNamed(h, "Today · 1 done"), ruleNamed(h, "Sun Nov 15 · 1 done")
	filter("$done ~7d", today, "▌ ✓ Refactor auth #bug · Alpha")
	filter("$done ~today", today, "▌ ✓ Refactor auth #bug · Alpha")
	filter("$done -~1w", "▌ ✓ Fix cache #bug · Beta")
	filter("$done ~2w", today, "▌ ✓ Refactor auth #bug · Alpha", nov15, "  ✓ Fix cache #bug · Beta")
	filter("$done ~1m", today, "▌ ✓ Refactor auth #bug · Alpha", nov15, "  ✓ Fix cache #bug · Beta")

	// The alternative being typed is completed like the first.
	h.press("/", `"$open|do"`, "right")
	if h.m.at.query != "$open|doing" {
		t.Fatalf("query = %q", h.m.at.query)
	}
}

func TestBlockedHoldsForWorkWaitingOnAnOpenLink(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tShip\n\tReview\n\tNotes:")
	h.press("g", "g", "j", "L", `"Review"`, "enter")
	h.press("j", "j", "L", `"Ship"`, "enter") // a note pointing at work is not blocked
	h.press("F", `"/blocked"`, "enter")
	if got := h.shown(); got != "Ship" {
		t.Fatalf("/blocked = %q", got)
	}
	h.press("esc", "/", `"$blocked"`)
	if got := h.bottom(); !strings.Contains(got, "waiting on a linked task still to do") {
		t.Fatalf("read back = %q", got)
	}
	h.press("esc")
	// Once the work it waits on is done, it is no longer blocked.
	h.press("f", `"Review"`, "enter", "x")
	h.press("F", `"/blocked"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("/blocked after review = %q", got)
	}
}

func TestTheFilterAndSortReadWhenARowWasEdited(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tOne\n\tTwo\n\tThree")
	h.clock = h.clock.AddDate(0, 0, 3)
	h.tick()
	// Two is renamed; One is only moved, which is no edit.
	h.press("g", "g", "j", "j", "A", `" again"`, "esc", "k", "J")
	h.filters(map[string]string{
		"~~1d":  "Two again",
		"-~~1d": "Alpha, One, Three",
		"~1d":   "", // its state did not change
	})
	h.press("/", `"~~1d"`)
	if got := h.bottom(); !strings.Contains(got, "edited since") {
		t.Fatalf("read back = %q", got)
	}
	h.press("esc", "f", `"Alpha"`, "enter", "j", ":", `"sort ~~"`, "enter")
	if got := h.shown(); got != "Two again, One, Three" {
		t.Fatalf("sorted = %q", got)
	}
	// A sort moves rows and edits none, so it is still in order.
	h.press(":", `"sort ~~"`, "enter")
	h.wantStatus("already in order")
	// The edit is read from the stored stamps after a restart.
	again := resume(t, h.path, h.st, h.clock)
	again.wide()
	again.filters(map[string]string{"~~1d": "Two again"})
}

func TestAFilterTestsTheRowsBelow(t *testing.T) {
	h := work(t)
	h.press("/", `"_#bug"`, "ctrl+t", "enter")
	h.want("▌ · Beta +1", "  · Alpha +3")
	h.press("/", "ctrl+u", `"_@"`, "enter")
	h.want("▌ · Alpha +3")
	h.press("/", "ctrl+u", `"-_#docs"`, "enter")
	h.want("▌ · Beta +1", "  ○ Fix cache #bug · Beta", "  ○ Fix login ! #bug · Alpha", "  ○ Write docs @fri #docs · Alpha", "  ○ Refactor auth #bug · Alpha")
	// Rows below at any depth count, and every term must hold.
	h.press("esc", "G", "o", `"Deep #docs"`, "tab", "esc")
	h.press("/", `"_#docs|bug -_!"`, "enter")
	h.want("▌ · Beta +1", "  ○ Refactor auth #bug +1 · Alpha")
	// In context a match keeps its ancestors, and n finds it afterwards.
	h.press("/", "ctrl+u", `"_#docs alpha"`, "ctrl+t", "enter", "esc", "g", "g", "n")
	if h.on() != "Alpha" {
		t.Fatalf("n landed on %q", h.on())
	}
	// A bare underscore waits for typing and a doubled one is text.
	h.press("/", `"_"`)
	if !strings.Contains(h.bottom(), "no match") {
		t.Fatalf("bare underscore = %q", h.bottom())
	}
	h.press(`"#bug"`)
	if !strings.Contains(h.bottom(), "2 match") {
		t.Fatalf("typed underscore term = %q", h.bottom())
	}
	h.press("esc", "/", `"__x"`)
	if !strings.Contains(h.bottom(), "no match") {
		t.Fatalf("doubled underscore = %q", h.bottom())
	}
}

func TestATagCarriesAValue(t *testing.T) {
	h := start(t).wide()
	h.press("o", `"Project"`, "esc", "enter")
	h.press("o", `"Small #est=2 #who=Ann"`, "enter", `"Large #est=10"`, "enter", `"Rough #est"`, "enter", `"None"`, "esc", "g", "g")
	h.want("▌ ○ Small #est=2 #who=Ann", "  ○ Large #est=10", "  ○ Rough #est", "  ○ None")
	for query, want := range map[string]string{
		"#est":     "Small Large Rough",
		"#est=2":   "Small",
		"#est>3":   "Large",
		"#est<2":   "Small",
		"#est>2":   "Small Large",
		"-#est":    "None",
		"#who>ann": "Small",
		"#who<amy": "",
		"#est=":    "",
	} {
		h.press("/", "ctrl+u", `"`+query+`"`, "enter")
		var got []string
		for _, v := range h.m.vis {
			got = append(got, strings.Fields(h.m.tree.Row(v.id).Text())[0])
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("%s matched %v, want %s", query, got, want)
		}
		h.press("esc")
	}
	// A name is held once: a new value replaces the old where it sits.
	h.press("g", "g", "#", `"est=5"`, "enter")
	h.want("▌ ○ Small #est=5 #who=Ann", "  ○ Large #est=10", "  ○ Rough #est", "  ○ None")
	h.press("A", `" #who=Bo"`, "esc")
	h.want("▌ ○ Small #est=5 #who=Bo", "  ○ Large #est=10", "  ○ Rough #est", "  ○ None")
	// -#name takes the tag off whatever its value; -#name=value only that.
	h.command("all")
	h.press("-", `"#est=10"`, "enter")
	h.want("▌┃○ Small #est=5 #who=Bo", " ┃○ Large", " ┃○ Rough #est", " ┃○ None")
	h.press("-", `"#est"`, "enter", "esc")
	h.want("▌ ○ Small #who=Bo", "  ○ Large", "  ○ Rough", "  ○ None")
	// The line a row opens with spells the value back.
	h.press("A")
	if line, _ := h.typing(); line != "Small #who=Bo" {
		t.Fatalf("line = %q", line)
	}
}

// A flat row says what the header does not: inside a project that is the
// heading it lives under, and nothing folds, so no row offers to.
func TestAFlatRowNamesWhatTheHeaderDoesNot(t *testing.T) {
	h := work(t)
	h.press("G", "o", `"Later:"`, "enter", "tab", `"Ship it"`, "esc")
	h.press("/", `"$open"`, "ctrl+t", "enter")
	h.want("▌ ○ Fix cache #bug · Beta", "  ○ Fix login ! #bug · Alpha", "  ○ Write docs @fri #docs · Alpha", "  ○ Refactor auth #bug · Alpha", "  ○ Ship it · Alpha")
	h.press("esc", "g", "g", "}", "enter", "/", `"$open"`, "ctrl+t", "enter")
	h.want("▌ ○ Fix login ! #bug", "  ○ Write docs @fri #docs", "  ○ Refactor auth #bug", "  ○ Ship it · Later")
	h.press("/", "ctrl+u", `"-$"`, "enter")
	h.want("▌ · Later: ───── 0/1")
}

// What is said after a flat row keeps its dot when the row wraps.
func TestAWrappedFlatRowKeepsItsDots(t *testing.T) {
	h := work(t)
	h.press("g", "g", "j", "$", `"w"`, "enter", "f", `"Waiting"`, "enter")
	for width := 12; width < 40; width++ {
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: 12})
		for _, l := range strings.Split(h.rows(), "\n") {
			if strings.HasSuffix(l, "·") {
				t.Fatalf("at %d columns a dot is left behind:\n%s", width, h.rows())
			}
		}
	}
}

// The filter line counts its matches as a sentence would.
func TestTheFilterLineCountsAsASentence(t *testing.T) {
	h := work(t)
	for query, want := range map[string]string{"cache": "1 match · ", "fix": "2 matches · ", "zebra": "no match · "} {
		h.press("/", `"`+query+`"`)
		if !strings.HasPrefix(h.bottom(), "Filter › "+query+"   "+want) {
			t.Fatalf("prompt = %q", h.bottom())
		}
		h.press("esc")
	}
}

// A filter puts the cursor on what it found: in context the rows above a
// match are only there to place it, and no key was meant for them.
func TestAFilterLandsOnWhatItFound(t *testing.T) {
	h := work(t)
	h.press("g", "g", "/", `"#docs"`)
	h.want("  ▾ Alpha", "▌   ○ Write docs @fri #docs")
	// Keeping it says how much is held and the keys that are new meanwhile.
	h.press("enter")
	h.wantStatus("1 match kept · Esc drops the filter")
	h.press("esc", "/", `"#bug"`, "enter")
	h.wantStatus("3 matches kept · n N step through them · Esc drops the filter")
	h.want(
		"  ▾ Beta",
		"▌   ○ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Refactor auth #bug",
	)
	// A filter that finds nothing leaves the empty pane to say so.
	h.press("esc", "/", `"zzz"`, "enter")
	h.wantStatus("")

	// A saved filter opens on its first match too.
	h.press("esc", "/", `"#docs"`, "enter")
	h.command("save docs")
	h.press("esc", "g", "g", "F", `"/docs"`, "enter")
	h.want("  ▾ Alpha", "▌   ○ Write docs @fri #docs")
}

func TestFilterReadsAnyTagAnyStateAndMixedAlternatives(t *testing.T) {
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Home #home $open\nFlagged ! $doing\nWaiting $waiting\nOverdue @2026-11-14 $open\nMilk $note\nFood #food $note\nDone $done\nCanceled $canceled\nParked $parked\nLiteral $open|@nope $note\nLiteral milk|#123 $note\nLiteral $open|zzz $note\nLiteral #home| $note")
		return h
	}
	t.Run("filter rows", func(t *testing.T) {
		cases := []struct {
			query string
			rows  []string
		}{
			{"#", []string{"▌ ○ Home #home", "  · Food #food"}},
			{"-#", []string{"▌ ● Flagged !", "  ◔ Waiting", "  ○ Overdue @Nov 14", "  · Milk", "  ◌ Parked", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|", "  ✓ Done", "  ✕ Canceled"}},
			{"$", []string{"▌ ○ Home #home", "  ● Flagged !", "  ◔ Waiting", "  ○ Overdue @Nov 14", "  ◌ Parked", "  ✓ Done", "  ✕ Canceled"}},
			{"-$", []string{"▌ · Milk", "  · Food #food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"$note", []string{"▌ · Milk", "  · Food #food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"#home|!", []string{"▌ ○ Home #home", "  ● Flagged !"}},
			{"!|#home", []string{"▌ ○ Home #home", "  ● Flagged !"}},
			{"$open|doing", []string{"▌ ○ Home #home", "  ● Flagged !", "  ○ Overdue @Nov 14"}},
			{"#home|food", []string{"▌ ○ Home #home", "  · Food #food"}},
			{"$waiting|@overdue", []string{"▌ ○ Overdue @Nov 14", "  ◔ Waiting"}},
			{"milk|#food", []string{"▌ · Milk", "  · Food #food", "  · Literal milk|#123"}},
			{"#|$note", []string{"▌ ○ Home #home", "  · Milk", "  · Food #food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"-$|#", []string{"▌ · Milk", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"$open|@nope", []string{"▌ · Literal $open|@nope"}},
			{"milk|#123", []string{"▌ · Literal milk|#123"}},
			{"$open|zzz", []string{"▌ · Literal $open|zzz"}},
			{"#home|", []string{"▌ · Literal #home|"}},
			{"#home|$waiting|food", []string{"▌ ○ Home #home", "  ◔ Waiting", "  · Food #food"}},
		}
		for _, tc := range cases {
			t.Run(tc.query, func(t *testing.T) {
				h := fixture(t)
				h.press("/")
				if !h.m.at.flat {
					h.press("ctrl+t")
				}
				// The trailing space closes completions while the filter stays live.
				h.press(`"` + tc.query + ` "`)
				h.want(tc.rows...)
				h.press("esc")
			})
		}
	})
	t.Run("completion follows the active side", func(t *testing.T) {
		h := fixture(t)
		for _, tc := range []struct{ typed, want string }{
			{"#home|$wa", "#home|$waiting"},
			{"$waiting|@ov", "$waiting|@overdue"},
			{"milk|#fo", "milk|#food"},
			{"#home|fo", "#home|food"},
			{"$open|do", "$open|doing"},
			{"@@later|to", "@@later|today"},
			{"#home|@@la", "#home|@@later"},
			{"@overdue|$ne", "@overdue|$next"},
			{"$open|#food|do", "$open|#food|doing"},
			{"milk|#food|mi", "milk|#food|mi"},
			{"#home|!", "#home|!"},
			{"milk|", "milk|"},
		} {
			h.press("/", `"`+tc.typed+`"`, "right")
			if h.m.at.query != tc.want {
				t.Errorf("completed %q to %q, want %q", tc.typed, h.m.at.query, tc.want)
			}
			h.press("esc")
		}
	})
	t.Run("colour follows each side and unreadable words stay literal", func(t *testing.T) {
		h := fixture(t)
		for _, tc := range []struct{ query, painted string }{
			{"#", darkPalette.accent + "#" + sgrReset},
			{"-$", darkPalette.accent + "-$" + sgrReset},
			{"milk|#food", "milk|" + darkPalette.accent + "#food" + sgrReset},
			{"牛奶|#食品", "牛奶|" + darkPalette.accent + "#食品" + sgrReset},
			{"-#home|!", darkPalette.accent + "-#home" + sgrReset + darkPalette.text + "|" + darkPalette.accent + "!" + sgrReset},
			{"$open|doing", darkPalette.accent + "$open" + sgrReset + darkPalette.text + "|" + darkPalette.accent + "doing" + sgrReset},
			{"#home|@@later", darkPalette.accent + "#home" + sgrReset + darkPalette.text + "|" + darkPalette.accent + "@@later" + sgrReset},
			{"milk|#123", darkPalette.warn + "milk|#123" + sgrReset},
			{"#home|@nope", darkPalette.warn + "#home|@nope" + sgrReset},
		} {
			h.press("/", `"`+tc.query+`"`)
			if raw := h.m.View().Content; !strings.Contains(raw, tc.painted) {
				t.Errorf("%q missing coloured spans %q: %q", tc.query, tc.painted, raw)
			}
			h.press("esc")
		}
	})
}

func TestAFilterTermReachesTheRowsAbove(t *testing.T) {
	fixture := func(t *testing.T) *harness {
		h := start(t).wide()
		h.pasteText("Docket #office\n\tWork: #work\n\t\tFirst $open\n\t\tNested: #work $waiting\n\t\t\tDeep $open\n\tHome: #home\n\t\tSecond $open\n\tPlain $open\nElsewhere\n\tOther $open")
		return h
	}
	t.Run("context keeps dim ancestors and all takes matches only", func(t *testing.T) {
		h := fixture(t)
		h.press("/", `"^#work"`, "enter")
		h.want("  ▾ Docket #office", "    ▾ Work: ───── 0/3 #work", "▌     ○ First", "      ◔ Nested: ───── 0/1 #work", "        ○ Deep")
		if !strings.Contains(h.m.View().Content, darkPalette.dim+"Work:") {
			t.Fatal("context heading is not dimmed")
		}
		h.command("all")
		if got := h.selected(); got != "First, Nested:, Deep" {
			t.Fatalf("selected %q", got)
		}
	})
	t.Run("flat excludes the tagged heading itself and negates ancestry", func(t *testing.T) {
		h := fixture(t)
		h.press("/", `"^#work"`, "ctrl+t")
		h.want("▌ ○ First · Docket", "  ◔ Nested: ───── 0/1 #work +1 · Docket", "  ○ Deep · Docket")
		h.press("esc", "/", `"-^#work"`)
		h.want("▌ · Docket #office +3", "  · Work: ───── 0/3 #work · Docket", "  · Home: ───── 0/1 #home · Docket", "  ○ Second · Docket", "  ○ Plain · Docket", "  · Elsewhere +1", "  ○ Other · Elsewhere")
	})
	t.Run("project name scopes next action from Projects", func(t *testing.T) {
		h := fixture(t)
		h.press("/", `"^docket $next"`, "ctrl+t")
		h.want("▌ ○ First · Docket")
	})
	t.Run("project tag counts above the pane root", func(t *testing.T) {
		h := fixture(t)
		h.press("f", `"nested"`, "enter", "/", `"^#office ^#work"`)
		h.want("▌ ○ Deep")
		h.press("esc", "/", `"-^#office"`)
		h.want("  Nothing matches.")
	})
	t.Run("Today tests parents of held rows", func(t *testing.T) {
		h := fixture(t)
		h.press("/", `"$open"`, "ctrl+t", "enter")
		h.command("all")
		h.press("t", "f", `"today"`, "enter", "/", `"^#work"`)
		h.want("▌ ○ First · Docket", "  ○ Deep · Docket")
		h.press("esc", "/", `"-^#work"`)
		h.want("▌ ○ Second · Docket", "  ○ Plain · Docket", "  ○ Other · Elsewhere")
	})
	t.Run("ancestor grammar and independent terms", func(t *testing.T) {
		for _, tc := range []struct{ query, names string }{
			{"^#work|home", "First, Nested:, Deep, Second"},
			{"-^#work|home", "Docket, Work:, Home:, Plain, Elsewhere, Other"},
			{"^#home|$waiting", "Deep, Second"},
			{"^#work ^$waiting", "Deep"},
			{"^#work -^$waiting", "First, Nested:"},
			{"^$", "Deep"},
			{"^#", "Work:, First, Nested:, Deep, Home:, Second, Plain"},
			{"^$note", "Work:, First, Nested:, Deep, Home:, Second, Plain, Other"},
			{"^ $next", "First, Other"},
			{"-^ $next", "First, Other"},
		} {
			t.Run(tc.query, func(t *testing.T) {
				h := fixture(t)
				h.press("/", "ctrl+t", `"`+tc.query+`"`, "enter")
				h.command("all")
				if got := h.selected(); got != tc.names {
					t.Fatalf("selected %q, want %q", got, tc.names)
				}
			})
		}
	})
	t.Run("doubled prefix and unreadable alternatives are literal", func(t *testing.T) {
		h := start(t).wide()
		h.pasteText("^^marker\nLiteral $open|@nope\n\tChild $open")
		h.press("/", `"^^marker"`, "ctrl+t")
		h.want("▌ · ^^marker")
		h.press("esc", "/", `"^$open|@nope"`)
		h.want("▌ ○ Child · Literal $open|@nope")
	})
	t.Run("completion and colour follow the term after the prefix", func(t *testing.T) {
		h := fixture(t)
		for _, tc := range []struct{ typed, want string }{
			{"^#wo", "^#work"}, {"-^#wo", "-^#work"},
			{"^#work|ho", "^#work|home"}, {"^#work|$wa", "^#work|$waiting"},
			{"^@@la", "^@@later"}, {"^^#wo", "^^#wo"},
		} {
			h.press("/", `"`+tc.typed+`"`, "right")
			if h.m.at.query != tc.want {
				t.Errorf("completed %q to %q, want %q", tc.typed, h.m.at.query, tc.want)
			}
			h.press("esc")
		}
		for _, tc := range []struct{ query, painted string }{
			{"^#wo", darkPalette.accent + "^#wo" + sgrReset},
			{"-^#work|$waiting", darkPalette.accent + "-^#work" + sgrReset + darkPalette.text + "|" + darkPalette.accent + "$waiting" + sgrReset},
			{"^$nope", darkPalette.warn + "^$nope" + sgrReset},
			{"^#work|@nope", darkPalette.warn + "^#work|@nope" + sgrReset},
			{"^^#work", "^^#work"},
		} {
			h.press("/", `"`+tc.query+`"`)
			if raw := h.m.View().Content; !strings.Contains(raw, tc.painted) {
				t.Errorf("%q missing coloured spans %q", tc.query, tc.painted)
			}
			h.press("esc")
		}
	})
}

func TestAFilterFindsTheRowsThatLinkHere(t *testing.T) {
	h := branches(t)
	h.press("j", "L", `"Gamma"`, "enter") // a1 → Gamma
	h.press("3", "j", "L", `"Gamma"`, "enter")
	h.press("2", "j", "L", `"a1"`, "enter") // b1 milk → a1
	for _, step := range []struct{ on, query, want string }{
		{"Gamma", "&.", "a1, a3"},
		{"a1", "&.", "b1 milk"},
		{"Beta:", "&.", ""},
		{"Beta:", "&", "a1, a3, b1 milk"},
		{"Beta:", "&gam", "a1, a3"},
		{"Beta:", "&gam|a1", "a1, a3, b1 milk"},
		{"Beta:", "-& milk", "Delta milk:"},
	} {
		h.press("g", "g")
		for h.on() != step.on {
			h.press("j")
		}
		h.press("/", `"`+step.query+`"`, "ctrl+t")
		if got := h.shown(); got != step.want {
			t.Fatalf("on %s, /%s showed %q, want %q", step.on, step.query, got, step.want)
		}
		h.press("ctrl+t", "esc")
	}
	// n walks the same rows once the filter is dropped.
	h.press("g", "g", "7", "j", "/", `"&."`, "enter", "esc", "g", "g", "n")
	if h.on() != "a1" {
		t.Fatalf("n landed on %q", h.on())
	}
	h.press("n")
	if h.on() != "a3" {
		t.Fatalf("second n landed on %q", h.on())
	}
}

func TestAFilterReadsItselfBack(t *testing.T) {
	today := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	for q, want := range map[string]string{
		"":                      "",
		"$done ~7d":             "done and changed since Nov 8",
		"-_$open|doing":         "no row under it: open or doing",
		"#home $open | #work !": "#home and open, or #work and flagged",
		"fix ( #docs | cache )": `"fix" and (#docs, or "cache")`,
		"#bug -( cache | ! )":   `#bug and not ("cache", or flagged)`,
		"-$":                    "a note or heading",
		"^#work $next":          "a row above it: #work and its project's next action",
		"#est<3 -milk|eggs":     `#est at most 3 and not ("milk" or "eggs")`,
		"@<+30d <$waiting":      "due by Dec 15 and its parent: waiting",
		`"per the spec" &.`:     `"per the spec" and links to this row`,
		"$first ->$ @@later":    "first workable row under its parent and no row directly under it: a task and starts later",
	} {
		if got := readBack(q, today); got != want {
			t.Errorf("%q reads %q, want %q", q, got, want)
		}
	}
	h := work(t)
	h.press("/", `"-_$open|doing"`)
	if got := h.status(); !strings.Contains(got, "in context · no row under it: open or doing") {
		t.Fatalf("status = %q", got)
	}
	// An unfinished tag lists matching names above the prompt.
	h.press("esc", "/", `"#b"`)
	h.wantList([]string{"bug  3"}, "")
}

func TestAChangedFilterSaysWhenAndReadsNewestFirst(t *testing.T) {
	h := work(t)
	h.press("x")
	h.clock = h.clock.Add(3 * 24 * time.Hour)
	h.press("G", "x", "/", `"$done ~1w"`, "ctrl+t")
	// Flat, the list reads in days under a rule naming each, so no row
	// says its day.
	h.want(
		ruleNamed(h, "Today · 1 done"),
		"▌ ✓ Refactor auth #bug · Alpha",
		ruleNamed(h, "Sun Nov 15 · 1 done"),
		"  ✓ Fix cache #bug · Beta",
	)
	// In context the order is the outline's, and each match says when.
	h.press("ctrl+t")
	h.want(
		"  ▾ Beta",
		"▌   ✓ Fix cache #bug ~Nov 15",
		"  ▾ Alpha",
		"    ✓ Refactor auth #bug ~today",
	)
	// A deadline the filter asks about still orders the list.
	h.press("esc", "/", `"@ ~1m"`, "ctrl+t")
	h.want("▌ ○ Write docs @fri #docs ~Nov 15 · Alpha")
}

// A word that starts like a sigil and cannot be read is looked for as text.
// It is drawn in the warning colour while typed; read back, it says so and
// how a word of its kind is written, as the stamp line does.
func TestAFilterSaysWhenASigilIsReadAsText(t *testing.T) {
	today := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	for q, want := range map[string]string{
		"@tomorow":     `"@tomorow" as text: a day reads as @fri, @+3d, @dec4 or @2026-12-04`,
		"$wating #bug": `"$wating" as text: a state is $open, $doing, $waiting, $done, $canceled, $parked or $note and #bug`,
		"-~7x":         `not "~7x" as text: a time reads as ~today, ~7d, ~2w, ~1m or ~1y, and ~~7d for an edit`,
		`"@home"`:      `"@home"`,
		"milk":         `"milk"`,
	} {
		if got := readBack(q, today); got != want {
			t.Errorf("%q reads %q, want %q", q, got, want)
		}
	}
	h := work(t)
	h.press("/", `"@tomorow"`)
	if got := h.status(); !strings.Contains(got, `no match · in context · "@tomorow" as text: a day reads as`) {
		t.Fatalf("status = %q", got)
	}
}

func TestATagValueWithAUnitIsALengthOfTime(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"5m", "15m", -1},
		{"1h", "15m", 1},
		{"90m", "1h", 1},
		{"2h", "3", -1},
		{"10h", "3", 1},
		{"1d", "8h", 0},
		{"3", "10", -1},
		{"m", "n", -1},
		{"bob", "15m", 1},
	} {
		if got := compareValues(tc.a, tc.b); got != tc.want {
			t.Errorf("compareValues(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

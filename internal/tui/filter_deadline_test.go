package tui

import (
	"slices"
	"strings"
	"testing"
)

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
		h.edge("▌ ○ Fix cache", "#bug · Beta"),
		h.edge("  ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	h.press("x")
	h.want(
		h.edge("▌ ✓ Fix cache", "#bug · Beta"),
		h.edge("  ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
	)
	h.press("esc", "/", `"#bug"`, "enter")
	h.want(
		h.edge("▌ ○ Fix login !", "#bug · Alpha"),
		h.edge("  ○ Refactor auth", "#bug · Alpha"),
		h.edge("  ✓ Fix cache", "#bug · Beta"),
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

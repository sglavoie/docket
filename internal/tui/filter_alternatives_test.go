package tui

import (
	"strings"
	"testing"
	"time"
)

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
			{"#", []string{"▌ ○ Home\t#home", "  · Food\t#food"}},
			{"-#", []string{"▌ ● Flagged !", "  ◔ Waiting", "  ○ Overdue\t@Nov 14", "  · Milk", "  ◌ Parked", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|", "  ✓ Done", "  ✕ Canceled"}},
			{"$", []string{"▌ ○ Home\t#home", "  ● Flagged !", "  ◔ Waiting", "  ○ Overdue\t@Nov 14", "  ◌ Parked", "  ✓ Done", "  ✕ Canceled"}},
			{"-$", []string{"▌ · Milk", "  · Food\t#food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"$note", []string{"▌ · Milk", "  · Food\t#food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"#home|!", []string{"▌ ○ Home\t#home", "  ● Flagged !"}},
			{"!|#home", []string{"▌ ○ Home\t#home", "  ● Flagged !"}},
			{"$open|doing", []string{"▌ ○ Home\t#home", "  ● Flagged !", "  ○ Overdue\t@Nov 14"}},
			{"#home|food", []string{"▌ ○ Home\t#home", "  · Food\t#food"}},
			{"$waiting|@overdue", []string{"▌ ○ Overdue\t@Nov 14", "  ◔ Waiting"}},
			{"milk|#food", []string{"▌ · Milk", "  · Food\t#food", "  · Literal milk|#123"}},
			{"#|$note", []string{"▌ ○ Home\t#home", "  · Milk", "  · Food\t#food", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"-$|#", []string{"▌ · Milk", "  · Literal $open|@nope", "  · Literal milk|#123", "  · Literal $open|zzz", "  · Literal #home|"}},
			{"$open|@nope", []string{"▌ · Literal $open|@nope"}},
			{"milk|#123", []string{"▌ · Literal milk|#123"}},
			{"$open|zzz", []string{"▌ · Literal $open|zzz"}},
			{"#home|", []string{"▌ · Literal #home|"}},
			{"#home|$waiting|food", []string{"▌ ○ Home\t#home", "  ◔ Waiting", "  · Food\t#food"}},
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
				for i, row := range tc.rows {
					if text, status, ok := strings.Cut(row, "\t"); ok {
						tc.rows[i] = h.edge(text, status)
					}
				}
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
		h.want(h.edge("  ▾ Docket", "#office"), h.edge("    ▾ Work: ───── 0/3", "#work"), "▌     ○ First", h.edge("      ◔ Nested: ───── 0/1", "#work"), "        ○ Deep")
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
		h.want(h.edge("▌ ○ First", "Docket"), h.edge("  ◔ Nested: ───── 0/1", "#work +1 · Docket"), h.edge("  ○ Deep", "Docket"))
		h.press("esc", "/", `"-^#work"`)
		h.want(h.edge("▌ · Docket", "#office +3"), h.edge("  · Work: ───── 0/3", "#work · Docket"), h.edge("  · Home: ───── 0/1", "#home · Docket"), h.edge("  ○ Second", "Docket"), h.edge("  ○ Plain", "Docket"), h.edge("  · Elsewhere", "+1"), h.edge("  ○ Other", "Elsewhere"))
	})
	t.Run("project name scopes next action from Projects", func(t *testing.T) {
		h := fixture(t)
		h.press("/", `"^docket $next"`, "ctrl+t")
		h.want(h.edge("▌ ○ First", "Docket"))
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
		h.want(h.edge("▌ ○ First", "Docket"), h.edge("  ○ Deep", "Docket"))
		h.press("esc", "/", `"-^#work"`)
		h.want(h.edge("▌ ○ Second", "Docket"), h.edge("  ○ Plain", "Docket"), h.edge("  ○ Other", "Elsewhere"))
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
		h.want(h.edge("▌ ○ Child", "Literal $open|@nope"))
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
		h.edge("▌ ✓ Refactor auth", "#bug · Alpha"),
		ruleNamed(h, "Sun Nov 15 · 1 done"),
		h.edge("  ✓ Fix cache", "#bug · Beta"),
	)
	// In context the order is the outline's, and each match says when.
	h.press("ctrl+t")
	h.want(
		"  ▾ Beta",
		h.edge("▌   ✓ Fix cache", "#bug ~Nov 15"),
		"  ▾ Alpha",
		h.edge("    ✓ Refactor auth", "#bug ~today"),
	)
	// A deadline the filter asks about still orders the list.
	h.press("esc", "/", `"@ ~1m"`, "ctrl+t")
	h.want(h.edge("▌ ○ Write docs", "@fri #docs ~Nov 15 · Alpha"))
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

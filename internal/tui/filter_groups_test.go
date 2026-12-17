package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
	"time"
)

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
	h.want("  ▾ Alpha", h.edge("▌   ○ Write docs", "@fri #docs"))
	// The outline's fold never hides a match: h on a row with nothing
	// under it steps to its parent.
	h.press("h")
	h.want("▌ ▾ Alpha", h.edge("    ○ Write docs", "@fri #docs"))
	h.press("l")
	h.want("  ▾ Alpha", h.edge("▌   ○ Write docs", "@fri #docs"))
	h.press("h", "h")
	// The filter folds on its own, counting the rows it found under the fold.
	h.want(h.edge("▌ ▸ Alpha", "+1"))
	h.press("l")
	h.want("▌ ▾ Alpha", h.edge("    ○ Write docs", "@fri #docs"))
	h.press("h")
	h.want(h.edge("▌ ▸ Alpha", "+1"))
	// Its folds are never saved, and the outline's are kept for afterwards.
	if folds, _ := h.st.Folds(); len(folds) != 1 {
		t.Fatalf("stored folds = %v", folds)
	}
	h.press("esc")
	h.want("  ▾ Beta", "    ○ Fix cache #bug", "▌ ▸ Alpha +3")
	// A changed query starts with no folds of its own.
	h.press("/", `"#docs"`, "enter")
	h.want("  ▾ Alpha", h.edge("▌   ○ Write docs", "@fri #docs"))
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
	filter("#docs|nothere", h.edge("▌ ○ Write docs", "@fri #docs · Alpha"))
	filter("$done|doing", h.edge("▌ ✓ Fix cache", "#bug · Beta"))
	filter("login|cache", h.edge("▌ ○ Fix login !", "#bug · Alpha"), h.edge("  ✓ Fix cache", "#bug · Beta"))
	filter("-login|cache #bug", h.edge("▌ ○ Refactor auth", "#bug · Alpha"))
	// An alternative the sigil cannot read leaves the word as text.
	filter("$done|zzz", "  Nothing matches.")

	// Ten days on, another row is closed: ~ reads when the state changed.
	h.clock = h.clock.Add(10 * 24 * time.Hour)
	h.press("G", "x")
	// A flat list ordered by change reads in days, under a rule naming each.
	today, nov15 := ruleNamed(h, "Today · 1 done"), ruleNamed(h, "Sun Nov 15 · 1 done")
	filter("$done ~7d", today, h.edge("▌ ✓ Refactor auth", "#bug · Alpha"))
	filter("$done ~today", today, h.edge("▌ ✓ Refactor auth", "#bug · Alpha"))
	filter("$done -~1w", h.edge("▌ ✓ Fix cache", "#bug · Beta"))
	filter("$done ~2w", today, h.edge("▌ ✓ Refactor auth", "#bug · Alpha"), nov15, h.edge("  ✓ Fix cache", "#bug · Beta"))
	filter("$done ~1m", today, h.edge("▌ ✓ Refactor auth", "#bug · Alpha"), nov15, h.edge("  ✓ Fix cache", "#bug · Beta"))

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
	h.want(h.edge("▌ · Beta", "+1"), h.edge("  · Alpha", "+3"))
	h.press("/", "ctrl+u", `"_@"`, "enter")
	h.want(h.edge("▌ · Alpha", "+3"))
	h.press("/", "ctrl+u", `"-_#docs"`, "enter")
	h.want(h.edge("▌ · Beta", "+1"), h.edge("  ○ Fix cache", "#bug · Beta"), h.edge("  ○ Fix login !", "#bug · Alpha"), h.edge("  ○ Write docs", "@fri #docs · Alpha"), h.edge("  ○ Refactor auth", "#bug · Alpha"))
	// Rows below at any depth count, and every term must hold.
	h.press("esc", "G", "o", `"Deep #docs"`, "tab", "esc")
	h.press("/", `"_#docs|bug -_!"`, "enter")
	h.want(h.edge("▌ · Beta", "+1"), h.edge("  ○ Refactor auth", "#bug +1 · Alpha"))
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
	h.want(h.edge("▌ ○ Fix cache", "#bug · Beta"), h.edge("  ○ Fix login !", "#bug · Alpha"), h.edge("  ○ Write docs", "@fri #docs · Alpha"), h.edge("  ○ Refactor auth", "#bug · Alpha"), h.edge("  ○ Ship it", "Alpha"))
	h.press("esc", "g", "g", "}", "enter", "/", `"$open"`, "ctrl+t", "enter")
	h.want(h.edge("▌ ○ Fix login !", "#bug"), h.edge("  ○ Write docs", "@fri #docs"), h.edge("  ○ Refactor auth", "#bug"), h.edge("  ○ Ship it", "Later"))
	h.press("/", "ctrl+u", `"-$"`, "enter")
	h.want("▌ · Later: ───── 0/1")
}

func TestStatusSeparatorsStayBetweenFields(t *testing.T) {
	h := work(t)
	h.press("g", "g", "j", "$", `"w"`, "enter", "f", `"Waiting"`, "enter")
	for width := 12; width < 40; width++ {
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: 12})
		for _, l := range strings.Split(h.rows(), "\n") {
			if strings.HasPrefix(strings.TrimLeft(l, "▌ "), "·") || strings.HasSuffix(l, "·") {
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
	h.want("  ▾ Alpha", h.edge("▌   ○ Write docs", "@fri #docs"))
	// Keeping it says how much is held and the keys that are new meanwhile.
	h.press("enter")
	h.wantStatus("1 match kept · Esc drops the filter")
	h.press("esc", "/", `"#bug"`, "enter")
	h.wantStatus("3 matches kept · n N step through them · Esc drops the filter")
	h.want(
		"  ▾ Beta",
		h.edge("▌   ○ Fix cache", "#bug"),
		"  ▾ Alpha",
		h.edge("    ○ Fix login !", "#bug"),
		h.edge("    ○ Refactor auth", "#bug"),
	)
	// A filter that finds nothing leaves the empty pane to say so.
	h.press("esc", "/", `"zzz"`, "enter")
	h.wantStatus("")

	// A saved filter opens on its first match too.
	h.press("esc", "/", `"#docs"`, "enter")
	h.command("save docs")
	h.press("esc", "g", "g", "F", `"/docs"`, "enter")
	h.want("  ▾ Alpha", h.edge("▌   ○ Write docs", "@fri #docs"))
}

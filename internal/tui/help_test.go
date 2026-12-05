package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpSections(t *testing.T) {
	want := []string{"Essentials", "Add and type", "States and sigils", "Counts and operators", "Selection", "Filter", "Capture and travel", "Undo and commands"}
	for _, size := range [][2]int{{100, 12}, {100, 24}, {100, 60}, {60, 24}, {30, 12}} {
		width, height := size[0], size[1]
		h := start(t)
		h.m.Update(tea.WindowSizeMsg{Width: width, Height: height})
		h.press(":", `"help"`, "enter")
		first := ansi.Strip(h.m.View().Content)
		for _, key := range []string{"j k", "o O", "x  !  t", "/", "u  Ctrl+R", "Ctrl+C", ":tutor"} {
			if width >= 60 && !strings.Contains(first, key) {
				t.Errorf("%dx%d: first help screen omits %q", width, height, key)
			}
		}
		check := func(heading string) {
			t.Helper()
			lines := strings.Split(ansi.Strip(h.m.View().Content), "\n")
			// The header names the section, its title is the first line
			// under it, and the rail marks it when there is one.
			ok := h.m.help && len(lines) == height &&
				strings.Contains(lines[0], "Help › "+heading) &&
				strings.Contains(lines[1], heading) &&
				strings.Contains(lines[len(lines)-1], "] [ section")
			if width >= sidebarFrom {
				ok = ok && strings.Contains(strings.Join(lines, "\n"), "▌ "+heading)
			}
			if !ok {
				t.Fatalf("%dx%d: expected %q and navigation footer:\n%s", width, height, heading, strings.Join(lines, "\n"))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > width {
					t.Fatalf("%dx%d: line wider than the screen: %q", width, height, line)
				}
			}
		}
		h.press("[")
		check(want[0])
		for _, heading := range want[1:] {
			h.press("]")
			check(heading)
		}
		h.press("]")
		check(want[len(want)-1])
		for i := len(want) - 2; i >= 0; i-- {
			h.press("[")
			check(want[i])
		}
		h.press("j", "[")
		check(want[0])
		h.press("esc")
		if h.m.help {
			t.Fatal("Esc did not close help")
		}
	}
}

// Every line of the reference is keys and what they do, a note, or a
// heading, and no key is left wider than its column without a reason.
func TestHelpSource(t *testing.T) {
	sections := 0
	for _, e := range helpDoc {
		switch {
		case e.kind == helpSection:
			sections++
		case e.kind == helpItem && e.text == "":
			t.Errorf("%q says nothing", e.keys)
		case e.kind == helpItem && strings.Count(e.text, "`")%2 != 0:
			t.Errorf("%q leaves a key open: %s", e.keys, e.text)
		case e.kind == helpItem && ansi.StringWidth(e.keys) > helpKeyCols:
			t.Errorf("%q is wider than the key column", e.keys)
		}
	}
	if sections != 8 {
		t.Fatalf("%d sections", sections)
	}
	for _, line := range strings.Split(helpSource, "\n") {
		if line != "" && !strings.Contains(line, "\t") && !strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, ":: ") && !strings.HasPrefix(line, "== ") {
			t.Errorf("line is neither keys nor a heading: %q", line)
		}
	}
}

// / in help searches the reference as it is typed, and n and N walk what it
// found.
func TestHelpSearch(t *testing.T) {
	h := start(t).wide()
	h.press(":", `"help"`, "enter", "/", `"filter"`)
	if h.m.helpFind == nil {
		t.Fatal("/ did not open the search line")
	}
	p := h.m.helpLayout()
	at := helpMatches(p, "filter")
	if len(at) < 2 {
		t.Fatalf("filter found on %d lines", len(at))
	}
	lines := strings.Split(ansi.Strip(h.m.View().Content), "\n")
	if h.m.helpHit != at[0] || !strings.HasPrefix(lines[len(lines)-1], "Search › filter") ||
		!strings.Contains(lines[len(lines)-1], "matches") {
		t.Fatalf("hit %d, want %d; status %q", h.m.helpHit, at[0], lines[len(lines)-1])
	}
	if !strings.Contains(h.m.View().Content, sgrReverse) {
		t.Fatal("the match is not drawn")
	}
	h.press("enter", "n")
	if !h.m.help || h.m.helpHit != at[1] {
		t.Fatalf("n: hit %d, want %d", h.m.helpHit, at[1])
	}
	h.press("N", "N")
	if h.m.helpHit != at[len(at)-1] {
		t.Fatalf("N past the first: hit %d, want %d", h.m.helpHit, at[len(at)-1])
	}
	h.press("esc")
	if !h.m.help || h.m.helpQuery != "" {
		t.Fatal("Esc should drop the search before closing help")
	}
	h.press("n")
	if h.m.help {
		t.Fatal("n without a search should close help as any other key")
	}

	// Esc while typing goes back to where the page stood.
	h.press(":", `"help"`, "enter", "]", "]")
	top := h.m.helpTop
	h.press("/", `"undo"`)
	if h.m.helpTop == top {
		t.Fatal("the page did not follow the search")
	}
	h.press("esc")
	if h.m.helpTop != top || h.m.helpFind != nil || !h.m.help {
		t.Fatalf("Esc: top %d, want %d", h.m.helpTop, top)
	}
	h.press("/", `"zzzqqq"`)
	if last := strings.Split(ansi.Strip(h.m.View().Content), "\n"); !strings.Contains(last[len(last)-1], "nothing matches") {
		t.Fatalf("no match status: %q", last[len(last)-1])
	}
}

func TestHelpMarkKeepsStyles(t *testing.T) {
	line := "  \x1b[1mfoo\x1b[0m bar foo"
	got := helpMark(line, "FOO")
	if ansi.Strip(got) != ansi.Strip(line) || strings.Count(got, sgrReverse) != 2 {
		t.Fatalf("%q", got)
	}
}

func TestHelpScrolls(t *testing.T) {
	m := &Model{width: 80, height: 10}
	m.openHelp()
	m.helpKey("j")
	if m.helpTop != 1 {
		t.Fatalf("j: top=%d", m.helpTop)
	}
	m.helpKey("ctrl+d")
	if m.helpTop != 1+m.helpRows()/2 {
		t.Fatalf("ctrl+d: top=%d", m.helpTop)
	}
	m.helpKey("G")
	if bottom := m.helpTop; bottom == 0 || !m.help {
		t.Fatalf("G: top=%d help=%v", bottom, m.help)
	}
	m.helpKey("g")
	m.helpKey("g")
	if m.helpTop != 0 {
		t.Fatalf("gg: top=%d", m.helpTop)
	}
	m.helpKey("ctrl+u")
	if m.helpTop != 0 {
		t.Fatalf("ctrl+u clamp: top=%d", m.helpTop)
	}
	m.helpKey("esc")
	if m.help {
		t.Fatal("esc should close help")
	}
}

// Help takes a count, scrolls a line with Ctrl+E and Ctrl+Y, and places the
// match stood on with zt zz zb. A count or a waiting z never closes it.
func TestHelpCountsScrollsAndPlaces(t *testing.T) {
	m := &Model{width: 80, height: 10}
	m.openHelp()
	m.helpKey("3")
	m.helpKey("j")
	if m.helpTop != 3 {
		t.Fatalf("3j: top=%d", m.helpTop)
	}
	m.helpKey("ctrl+e")
	m.helpKey("2")
	m.helpKey("ctrl+e")
	if m.helpTop != 6 {
		t.Fatalf("Ctrl+E: top=%d", m.helpTop)
	}
	m.helpKey("ctrl+y")
	if m.helpTop != 5 {
		t.Fatalf("Ctrl+Y: top=%d", m.helpTop)
	}
	m.helpKey("2")
	if got := m.pending(); got != "2" {
		t.Fatalf("pending %q", got)
	}
	m.helpKey("esc")
	if !m.help || m.helpTop != 5 {
		t.Fatalf("Esc after a count: help=%v top=%d", m.help, m.helpTop)
	}
	m.helpKey("2")
	m.helpKey("ctrl+d")
	if m.helpTop != 5+2*(m.helpRows()/2) {
		t.Fatalf("2 Ctrl+D: top=%d", m.helpTop)
	}
	m.helpKey("z")
	m.helpKey("t")
	if !m.help {
		t.Fatal("zt with no search closed help")
	}
	m.helpKey("g")
	m.helpKey("g")
	m.helpKey("2")
	m.helpKey("]")
	if p := m.helpLayout(); m.helpTop != p.heads[2] {
		t.Fatalf("2]: top=%d, want %d", m.helpTop, p.heads[2])
	}
	m.helpKey("g")
	m.helpKey("g")
	m.helpKey("/")
	for _, r := range "Ctrl+O" {
		m.helpFindKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.helpFindKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	hit := m.helpHit
	if m.helpQuery == "" || hit < 0 {
		t.Fatal("the search found nothing")
	}
	m.helpKey("z")
	m.helpKey("b")
	if m.helpTop != max(hit-m.helpRows()+1, 0) {
		t.Fatalf("zb: top=%d, hit %d", m.helpTop, hit)
	}
	m.helpKey("z")
	m.helpKey("z")
	if m.helpTop != max(hit-m.helpRows()/2, 0) {
		t.Fatalf("zz: top=%d, hit %d", m.helpTop, hit)
	}
	m.helpKey("z")
	m.helpKey("t")
	if p := m.helpLayout(); m.helpTop != min(hit, max(p.heads[len(p.heads)-1], len(p.lines)-m.helpRows())) {
		t.Fatalf("zt: top=%d, hit %d", m.helpTop, hit)
	}
}

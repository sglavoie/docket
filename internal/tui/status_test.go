package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWaitingKeysSayWhatMayFollow(t *testing.T) {
	h := project(t).wide()
	h.m.Update(tea.WindowSizeMsg{Width: 200, Height: 16})
	for _, c := range []struct{ keys, want string }{
		{"g", "gg top · gf project · gl gx gL follow link, open address, go back · gs gS start here, next · gn gN into the match · gp gP put the copy"},
		{"z", "zc zo shut, open the branch · zm zr shut, open a level · zM zR shut, open all · zj zk next, previous parent · zt zz zb draw at top, middle, bottom"},
		{"dz", "dzj dzk take through the next, previous row with rows under it"},
		{"d", "dd the row · dj } ) H ] n G… through a motion · dic dis objects"},
		{"2y", "yy the row · yj } ) H ] n G… through a motion · yic yis objects"},
		{"di", "dic the rows under it · dis the row and its siblings"},
		{">g", ">gg takes through the first row"},
		{"c", "cc retypes the text, keeping its fields"},
	} {
		h.press(strings.Split(c.keys, "")...)
		if got := h.status(); !strings.HasPrefix(got, c.want) {
			t.Fatalf("after %s: %q, want %q", c.keys, got, c.want)
		}
		h.press("esc")
		if strings.Contains(h.status(), c.want) {
			t.Fatalf("after %s esc: %q", c.keys, h.status())
		}
	}
}

func TestAVimKeyTheOutlineDoesNotBindSaysWhatDoes(t *testing.T) {
	h := project(t).wide()
	before := h.rows()
	for k, want := range strayKeys {
		h.press(k)
		if h.status() != plainKeys(want) || h.rows() != before {
			t.Fatalf("%s: %q, rows\n%s", k, h.status(), h.rows())
		}
	}
	h.press("M")
	if h.status() != "" {
		t.Fatalf("M: %q", h.status())
	}
}

func TestARefusalNamesTheWayThatWorks(t *testing.T) {
	h := project(t).wide()
	h.press("J")
	h.wantStatus("already the last of its siblings: >> or m moves it elsewhere")
	h.press("k", "K")
	h.wantStatus("already the first of its siblings: << or m moves it elsewhere")
	h.press(":", `"sort ?"`, "enter")
	h.wantStatus("unknown sort key: ?: the keys are @ ! $ ~ ~~ #tag, or none for text")
	h.press("y", "y")
	h.wantStatus("copied 1 row")
}

func TestTheStatusLineShowsWhatIsPending(t *testing.T) {
	last := func(h *harness) string {
		lines := h.lines()
		return lines[len(lines)-1]
	}
	t.Run("keys show as typed until they complete", func(t *testing.T) {
		h := countOutline(t, 6)
		for _, c := range []struct {
			keys []string
			want string
		}{
			{[]string{"g"}, "g"},
			{[]string{"z"}, "z"},
			{[]string{"1", "2"}, "12"},
			{[]string{"3", "g"}, "3g"},
			{[]string{"d"}, "d"},
			{[]string{"2", "d", "3"}, "2d3"},
			{[]string{"y", "g"}, "yg"},
			{[]string{"d", "i"}, "di"},
			{[]string{"c"}, "c"},
		} {
			h.press(c.keys...)
			if got := h.m.pending(); got != c.want {
				t.Fatalf("%v: status = %q, want %q", c.keys, got, c.want)
			}
			if l := strings.TrimSuffix(last(h), "  :help"); !strings.HasSuffix(l, " "+c.want) {
				t.Fatalf("%v: not at the right: %q", c.keys, last(h))
			}
			h.press("esc")
			// What stays is the standing hint about a body, not the keys.
			if got := h.status(); got != "" && got != "k edits its body" {
				t.Fatalf("%v: Esc left %q", c.keys, got)
			}
		}
		h.press("g", "g")
		if h.m.pending() != "" || h.m.cursor != 0 {
			t.Fatalf("a completed gg left %q", h.status())
		}
	})
	t.Run("beside the selection and what the line already says", func(t *testing.T) {
		h := countOutline(t, 4)
		h.press("v", "2")
		if !strings.HasSuffix(last(h), "2  1 selected · Esc clears") {
			t.Fatal(last(h))
		}
		h.press("esc", "esc", "tab", "g")
		if got := strings.TrimSpace(last(h)); !strings.HasPrefix(got, "j k choose") || !strings.HasSuffix(got, "g  :help") {
			t.Fatalf("sidebar: %q", got)
		}
		h.press("g")
		if strings.Contains(last(h), "g  :help") {
			t.Fatalf("a completed gg stayed: %q", last(h))
		}
	})
	t.Run("inside a row", func(t *testing.T) {
		h := textRow(t, "Buy oat milk today")
		h.press("w", "2", "d", "3")
		if got := last(h); !strings.HasPrefix(got, "dw de d$") || !strings.HasSuffix(got, "2d3") {
			t.Fatalf("status = %q", got)
		}
		h.press("esc", "d", "f")
		if !strings.HasSuffix(last(h), "df") {
			t.Fatal(last(h))
		}
		h.press("esc", "i", "3")
		if strings.HasSuffix(last(h), "3") {
			t.Fatalf("typed text shown as pending: %q", last(h))
		}
	})
	t.Run("a narrow line gives up everything else first", func(t *testing.T) {
		h := countOutline(t, 3)
		h.press("tab")
		h.m.Update(tea.WindowSizeMsg{Width: 14, Height: 12})
		h.press("g")
		if got := last(h); ansi.StringWidth(got) != 14 || !strings.HasSuffix(got, "… g") {
			t.Fatalf("status = %q", got)
		}
	})
	t.Run("in help", func(t *testing.T) {
		h := countOutline(t, 1)
		h.press(":", `"help"`, "enter", "j", "g")
		// The waiting g sits before the ruler at the right.
		waits := func() bool {
			f := strings.Fields(last(h))
			return len(f) > 1 && f[len(f)-2] == "g"
		}
		if !waits() {
			t.Fatal(last(h))
		}
		h.press("g")
		if waits() || h.m.helpTop != 0 {
			t.Fatal(last(h))
		}
	})
}

// A sweep is a mode, so the status line says it is on and which key ends it.
func TestASweepIsSaidWhileItLasts(t *testing.T) {
	h := work(t).wide()
	last := func() string { l := h.lines(); return strings.TrimSpace(l[len(l)-1]) }
	h.press("j", "V", "j")
	if got := last(); got != "2 selected · V keeps · Esc clears" {
		t.Fatalf("sweeping = %q", got)
	}
	h.press("V")
	if got := last(); got != "2 selected · Esc clears" {
		t.Fatalf("kept = %q", got)
	}
}

// Delete asks nothing, so it says how many rows went, those inside a fold
// included, and undo says they are back.
func TestDeleteSaysHowManyRowsWent(t *testing.T) {
	h := work(t)
	h.press("g", "g", "h", "d", "d")
	h.want(
		"▌ ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	if h.msg() != "deleted 2 rows" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("u")
	if h.msg() != "undo: 2 rows back" {
		t.Fatalf("msg = %q", h.msg())
	}
	h.press("j", "j", "d", "d")
	if h.msg() != "deleted 1 row" {
		t.Fatalf("msg = %q", h.msg())
	}
}

// What was not written is drawn in the alert colour, so it does not pass
// for a confirmation; an ordinary message stays in the text colour.
func TestAFailedSaveIsDrawnAsAnAlarm(t *testing.T) {
	h := work(t)
	disk := &flaky{Backend: h.m.backend, fail: true}
	h.m.backend = disk
	h.press("x")
	c := h.m.colors()
	if raw := h.m.View().Content; !strings.Contains(raw, c.alert+"not saved, nothing changed: disk full") {
		t.Fatalf("a failed save is not in the alert colour:\n%q", raw)
	}
	disk.fail = false
	h.press("y", "y")
	if raw := h.m.View().Content; strings.Contains(raw, c.alert+"copied") || !strings.Contains(raw, "copied 1 row") {
		t.Fatalf("a confirmation is drawn as an alarm:\n%q", raw)
	}
}

// A selection redirects the keys, so its count is drawn in the colour of
// its marks and only the hint beside it is dim.
func TestTheSelectionCountIsSeen(t *testing.T) {
	h := work(t)
	c := h.m.colors()
	h.press("v", "v")
	lines := strings.Split(h.m.View().Content, "\n")
	if got := lines[len(lines)-1]; !strings.Contains(got, c.accent+"2 selected"+sgrReset) || !strings.Contains(got, c.dim+" · Esc clears") {
		t.Fatalf("status = %q", got)
	}
}

// An operator waiting inside a row says what may follow it, as one on the
// outline does.
func TestAnOperatorInTheRowSaysWhatFollows(t *testing.T) {
	h := textRow(t, "Buy oat milk today")
	h.press("w", "d")
	if !strings.HasPrefix(h.bottom(), "dw de d$ dt, dn through a motion · diw di\" di( di@ objects") {
		t.Fatalf("d = %q", h.bottom())
	}
	h.press("i")
	if !strings.HasPrefix(h.bottom(), "diw a word · di\" quotes · di( [ { < brackets") {
		t.Fatalf("di = %q", h.bottom())
	}
	h.press("w")
	if !strings.HasPrefix(h.bottom(), "in the row") {
		t.Fatalf("after diw = %q", h.bottom())
	}
	h.press("y", "f")
	if !strings.HasPrefix(h.bottom(), "in the row") {
		t.Fatalf("yf = %q", h.bottom())
	}
}

// The keys and commands other programs taught name the outline's way, and
// change nothing.
func TestHabitsFromElsewhereAreAnswered(t *testing.T) {
	h := project(t).wide()
	before := h.rows()
	for _, name := range []string{"w", "wq", "x", "write"} {
		h.press(":", `"`+name+`"`)
		if got := h.bottom(); !strings.HasSuffix(got, plainKeys(saved)) {
			t.Fatalf("typing :%s = %q", name, got)
		}
		h.press("enter")
		if h.status() != plainKeys(saved) || h.rows() != before {
			t.Fatalf(":%s = %q, rows\n%s", name, h.status(), h.rows())
		}
	}
	h.command("w now")
	if !strings.HasPrefix(h.status(), "no command w: ") {
		t.Fatalf(":w now = %q", h.status())
	}
	h.m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if h.status() != plainKeys(strayKeys["space"]) || h.rows() != before {
		t.Fatalf("space = %q", h.status())
	}
}

// A waiting operator offers only what a selection lets it take.
func TestAnOperatorOverASelectionOffersNoMotion(t *testing.T) {
	h := work(t)
	h.press("v", "v", "d")
	if got := h.bottom(); !strings.HasPrefix(got, "dd the 2 selected rows · no motion or object while rows are selected") {
		t.Fatalf("d = %q", got)
	}
	h.press("esc", "c")
	if got := h.bottom(); !strings.HasPrefix(got, "cc retypes one row, not a selection") {
		t.Fatalf("c = %q", got)
	}
	h.press("esc", "esc", "v", "k", "y")
	if got := h.bottom(); !strings.HasPrefix(got, "yy the selected row · ") {
		t.Fatalf("y = %q", got)
	}
}

// A message is drawn in the text colour when it is new and rests in dim
// once it has been read; an alarm never rests.
func TestAMessageRestsOnceRead(t *testing.T) {
	msgRest = time.Second
	t.Cleanup(func() { msgRest = 0 })
	h := project(t)
	h.press("d", "d")
	msg := h.status()
	if msg == "" {
		t.Fatal("deleting said nothing")
	}
	c := darkPalette
	if raw := h.m.View().Content; strings.Contains(raw, c.dim+msg) {
		t.Fatalf("a new message is dim:\n%q", raw)
	}
	h.clock = h.clock.Add(time.Second)
	h.m.Update(restMsg{})
	if raw := h.m.View().Content; !strings.Contains(raw, c.dim+msg) {
		t.Fatalf("a read message does not rest in dim:\n%q", raw)
	}
	h.m.msg = "not saved: disk full"
	h.m.Update(restMsg{})
	h.clock = h.clock.Add(time.Minute)
	if raw := h.m.View().Content; !strings.Contains(raw, c.alert+"not saved") {
		t.Fatalf("an alarm rests:\n%q", raw)
	}
}

// A key a message names is drawn as :help draws keys, in a new message and
// in one beside a prompt. One that rests is all dim.
func TestAMessageDrawsItsKeys(t *testing.T) {
	msgRest = time.Second
	t.Cleanup(func() { msgRest = 0 })
	h := project(t).wide()
	key := h.m.colors().accent + sgrBold
	h.press("Y")
	if raw := h.m.View().Content; !strings.Contains(raw, key+"yy"+sgrReset) || strings.Contains(raw, key+"copies") {
		t.Fatalf("yy is not drawn as a key:\n%q", raw)
	}
	h.clock = h.clock.Add(time.Second)
	h.m.Update(restMsg{})
	if raw := h.m.View().Content; !strings.Contains(raw, h.m.colors().dim+"yy copies") {
		t.Fatalf("a resting message still draws its key:\n%q", raw)
	}
	h.press(":", `"import"`, "enter")
	if raw := h.m.View().Content; !strings.Contains(raw, key+"import ~/docket.txt"+sgrReset) {
		t.Fatalf("a message naming a typed word does not draw it:\n%q", raw)
	}
}

// What someone typed is never read as marking a key: a title's backticks
// are drawn as they are.
func TestAMessageKeepsATitlesBackticks(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Fix `foo`")
	h.press("f", `"Projects"`, "enter", "g", "f")
	if want := "Fix `foo` is a project: gf goes from a row inside one"; h.status() != want {
		t.Fatalf("status = %q, want %q", h.status(), want)
	}
	raw, key := h.m.View().Content, h.m.colors().accent+sgrBold
	if strings.Contains(raw, key+"foo") || !strings.Contains(raw, key+"gf"+sgrReset) {
		t.Fatalf("the title is drawn as a key, or gf is not:\n%q", raw)
	}
}

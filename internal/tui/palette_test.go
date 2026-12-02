package tui

import (
	"image/color"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestPaletteFollowsBackground(t *testing.T) {
	h := start(t)
	h.pasteText("Work ! @today $doing")
	if h.m.colors() != darkPalette {
		t.Fatal("no terminal answer must use dark")
	}
	requested, reports := false, false
	for _, cmd := range h.m.Init()().(tea.BatchMsg) {
		if raw, ok := cmd().(tea.RawMsg); ok && raw.Msg == ansi.SetModeLightDark {
			reports = true
		}
		if reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.RequestBackgroundColor).Pointer() {
			requested = true
		}
	}
	if !requested {
		t.Fatal("launch did not request the terminal background")
	}
	if !reports {
		t.Fatal("launch did not turn on light and dark reports")
	}
	// Focus coming back asks again, since the terminal may have changed its
	// colours meanwhile, and the view asks the terminal to report it.
	if _, cmd := h.m.Update(tea.FocusMsg{}); cmd == nil || reflect.ValueOf(cmd).Pointer() != reflect.ValueOf(tea.RequestBackgroundColor).Pointer() {
		t.Fatal("regained focus did not request the terminal background")
	}
	if !h.m.View().ReportFocus {
		t.Fatal("the view does not ask for focus reports")
	}
	// macOS turning light or dark is reported with or without focus; the
	// background is asked for at once and again once the terminal has had a
	// moment to apply its new colours.
	isRequest := func(cmd tea.Cmd) bool {
		return reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.RequestBackgroundColor).Pointer()
	}
	for _, report := range []tea.Msg{uv.DarkColorSchemeEvent{}, uv.LightColorSchemeEvent{}} {
		_, cmd := h.m.Update(report)
		batch, _ := cmd().(tea.BatchMsg)
		if len(batch) != 2 || !isRequest(batch[0]) {
			t.Fatalf("%T did not request the terminal background", report)
		}
		if _, again := h.m.Update(batch[1]()); !isRequest(again) {
			t.Fatalf("%T did not request the background again", report)
		}
	}
	for _, tc := range []struct {
		background color.Color
		want       palette
	}{{color.White, lightPalette.on([3]float64{255, 255, 255})}, {color.Black, darkPalette.on([3]float64{0, 0, 0})}, {color.RGBA{245, 240, 230, 255}, lightPalette.on([3]float64{245, 240, 230})}} {
		before := ansi.Strip(h.m.View().Content)
		h.m.Update(tea.BackgroundColorMsg{Color: tc.background})
		view := h.m.View().Content
		if h.m.colors() != tc.want || !strings.Contains(view, tc.want.accent+"●") || !strings.Contains(view, tc.want.warn+sgrBold+"!") {
			t.Fatalf("background %v did not paint its palette", tc.background)
		}
		if ansi.Strip(view) != before {
			t.Fatal("palette changed layout")
		}
	}
}

var sgrRGB = regexp.MustCompile(`\x1b\[[34]8;2;(\d+);(\d+);(\d+)m`)

// rgbOf reads the colour of a true-colour SGR sequence.
func rgbOf(t *testing.T, sgr string) [3]float64 {
	t.Helper()
	m := sgrRGB.FindStringSubmatch(sgr)
	if m == nil {
		t.Fatalf("not a true-colour sequence: %q", sgr)
	}
	var c [3]float64
	for i := range c {
		n, _ := strconv.Atoi(m[i+1])
		c[i] = float64(n)
	}
	return c
}

func luminance(c [3]float64) float64 {
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}

// contrast is the WCAG contrast ratio of two colours.
func contrast(a, b [3]float64) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// A selected row is not taken for the cursor, nor a copy's flash for a
// selection, and what is written on each stays readable.
func TestTheSelectionIsToldFromTheCursor(t *testing.T) {
	for name, p := range map[string]palette{"dark": darkPalette, "light": lightPalette} {
		cursor, selection, flash := rgbOf(t, p.cursor), rgbOf(t, p.selection), rgbOf(t, p.flash)
		if d := apart(cursor, selection); d < 10 {
			t.Errorf("%s: the selection is %.1f from the cursor, want at least 10", name, d)
		}
		if d := apart(selection, flash); d < 10 {
			t.Errorf("%s: a copy's flash is %.1f from the selection, want at least 10", name, d)
		}
		for what, bg := range map[string][3]float64{"cursor": cursor, "selection": selection} {
			if c := contrast(rgbOf(t, p.text), bg); c < 7 {
				t.Errorf("%s: text on the %s is %.2f to 1, want 7", name, what, c)
			}
		}
		if c := contrast(rgbOf(t, p.dimSelected), selection); c < 4.5 {
			t.Errorf("%s: dim on the selection is %.2f to 1, want 4.5", name, c)
		}
		if c := contrast(rgbOf(t, p.text), flash); c < 4.5 {
			t.Errorf("%s: text on a copy's flash is %.2f to 1, want 4.5", name, c)
		}
	}
}

// A project's colour never reads as a signal: no colour name stands near
// the alert, the warning or a step of the age gradient, so a project named
// in red is not taken for one overdue.
func TestNoColourNameReadsAsASignal(t *testing.T) {
	for i, p := range []palette{darkPalette, lightPalette} {
		signals := map[string][3]float64{"alert": rgbOf(t, p.alert), "warning": rgbOf(t, p.warn)}
		for step, age := range p.ages {
			signals["age "+strconv.Itoa(step)] = age
		}
		for name, shades := range namedColors {
			c := rgbOf(t, shades[i])
			for what, s := range signals {
				if d := apart(c, s); d < 14 {
					t.Errorf("palette %d: %s is %.1f from the %s, want at least 14", i, name, d, what)
				}
			}
		}
	}
}

// The cursor, selection, flash and header backgrounds are mixed from the
// terminal's own, so on a theme's background each still stands apart from
// the pane and from the others, and the text on it stays readable.
func TestTheBackgroundsSitOnAnyTheme(t *testing.T) {
	themes := map[string]struct {
		ground [3]float64
		base   palette
	}{
		"warm light":      {[3]float64{232, 228, 224}, lightPalette},
		"solarized light": {[3]float64{253, 246, 227}, lightPalette},
		"gruvbox light":   {[3]float64{251, 241, 199}, lightPalette},
		"solarized dark":  {[3]float64{0, 43, 54}, darkPalette},
		"dracula":         {[3]float64{40, 42, 54}, darkPalette},
		"black":           {[3]float64{0, 0, 0}, darkPalette},
		"white":           {[3]float64{255, 255, 255}, lightPalette},
	}
	for name, th := range themes {
		p := th.base.on(th.ground)
		cursor, selection, flash, header := rgbOf(t, p.cursor), rgbOf(t, p.selection), rgbOf(t, p.flash), rgbOf(t, p.header)
		for what, bg := range map[string][3]float64{"cursor": cursor, "header": header} {
			if d := apart(bg, th.ground); d < 4 {
				t.Errorf("%s: the %s is %.1f from the pane, want at least 4", name, what, d)
			}
		}
		if d, step := apart(cursor, selection), apart(cursor, th.ground); d <= step {
			t.Errorf("%s: the selection is %.1f from the cursor, no further than the cursor is from the pane", name, d)
		}
		if d, step := apart(selection, flash), apart(cursor, th.ground); d <= step {
			t.Errorf("%s: a copy's flash is %.1f from the selection, no further than the cursor is from the pane", name, d)
		}
		// Each ratio holds as far as the pane itself allows it.
		want := func(c [3]float64, ratio float64) float64 {
			return min(ratio, 0.95*contrast(c, th.ground))
		}
		text, dim, dimSelected := rgbOf(t, p.text), rgbOf(t, p.dim), rgbOf(t, p.dimSelected)
		for what, bg := range map[string][3]float64{"cursor": cursor, "selection": selection, "header": header} {
			if c, w := contrast(text, bg), want(text, 7); c < w-0.01 {
				t.Errorf("%s: text on the %s is %.2f to 1, want %.2f", name, what, c, w)
			}
		}
		if c, w := contrast(dimSelected, selection), want(dimSelected, 4.5); c < w-0.01 {
			t.Errorf("%s: dim on the selection is %.2f to 1, want %.2f", name, c, w)
		}
		if c, w := contrast(dim, header), want(dim, 4.5); c < w-0.01 {
			t.Errorf("%s: dim on the header is %.2f to 1, want %.2f", name, c, w)
		}
	}
}

// Dim text on a selected row is drawn in the dim that can be read there,
// and nowhere else.
func TestDimTextStaysReadableOnASelection(t *testing.T) {
	h := work(t)
	c := h.m.colors()
	h.press("x")
	if got := h.m.View().Content; strings.Contains(got, c.dimSelected) {
		t.Fatal("the selection's dim is drawn with nothing selected")
	}
	h.press("v")
	for _, l := range strings.Split(h.m.View().Content, "\n") {
		if !strings.Contains(l, "cache") {
			continue
		}
		// The sidebar's rule, left of the selection, is still the ordinary dim.
		_, row, selected := strings.Cut(l, c.selection)
		if !selected || !strings.Contains(row, c.dimSelected) || strings.Contains(row, c.dim) {
			t.Fatalf("selected done row = %q", l)
		}
		return
	}
	t.Fatal("the row is not drawn")
}

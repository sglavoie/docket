package tui

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/store"
)

// rowLine is the drawn line holding text.
func (h *harness) rowLine(text string) string {
	h.t.Helper()
	for _, l := range strings.Split(h.rows(), "\n") {
		if strings.Contains(l, text) {
			return l
		}
	}
	h.t.Fatalf("no row %q in:\n%s", text, h.rows())
	return ""
}

// doneOn pastes n rows already done, as rows closed daysAgo days before
// the harness's day: a pasted row's changed is when it was made.
func (h *harness) doneOn(daysAgo, n int) {
	h.t.Helper()
	now := h.clock
	h.clock = now.AddDate(0, 0, -daysAgo)
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf("Done %d-%d $done", daysAgo, i))
	}
	h.pasteText(strings.Join(rows, "\n"))
	h.clock = now
	h.tick()
}

func (h *harness) wantStatus(want string) {
	h.t.Helper()
	if got := h.status(); got != want {
		h.t.Fatalf("status: %q, want %q", got, want)
	}
}

// marked lists the words of the pane drawn as a filter's find.
func (h *harness) marked() []string {
	h.t.Helper()
	var out []string
	for _, part := range strings.Split(h.m.View().Content, sgrUnderline)[1:] {
		end := strings.Index(part, sgrReset)
		out = append(out, ansi.Strip(part[:end]))
	}
	return out
}

// filters reads each query flat against the pane and compares the rows.
func (h *harness) filters(cases map[string]string) {
	h.t.Helper()
	h.press("/", "ctrl+t", "esc") // flat from here
	for query, want := range cases {
		h.press("/", `"`+query+`"`)
		if got := h.shown(); got != want {
			h.t.Errorf("filter %q = %q, want %q", query, got, want)
		}
		h.press("esc")
	}
}

func (h *harness) command(text string) { h.press(":", `"`+text+`"`, "enter") }

// lit turns the light on finished rows on for one test.
func lit(t *testing.T) {
	closeFlashFor = time.Millisecond
	t.Cleanup(func() { closeFlashFor = 0 })
}

func linear(v float64) float64 {
	v /= 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// apart is the CIE76 distance between two colours in Lab: about 2 is the
// least an eye tells apart, and above 10 two colours are not taken for one.
func apart(a, b [3]float64) float64 {
	lab := func(c [3]float64) [3]float64 {
		r, g, bl := linear(c[0]), linear(c[1]), linear(c[2])
		x := (0.4124*r + 0.3576*g + 0.1805*bl) / 0.95047
		y := 0.2126*r + 0.7152*g + 0.0722*bl
		z := (0.0193*r + 0.1192*g + 0.9505*bl) / 1.08883
		f := func(t float64) float64 {
			if t > 0.008856 {
				return math.Cbrt(t)
			}
			return 7.787*t + 16.0/116
		}
		return [3]float64{116*f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))}
	}
	p, q := lab(a), lab(b)
	return math.Sqrt((p[0]-q[0])*(p[0]-q[0]) + (p[1]-q[1])*(p[1]-q[1]) + (p[2]-q[2])*(p[2]-q[2]))
}

// textRow is a project open on one task holding line, the cursor on it.
func textRow(t *testing.T, line string) *harness {
	t.Helper()
	h := start(t).wide()
	h.press("o", `"Project"`, "esc", "enter", "o", `"`+line+`"`, "esc")
	return h
}

// typing is the line being edited and where its caret is.
func (h *harness) typing() (string, int) {
	h.t.Helper()
	if h.m.edit == nil {
		h.t.Fatal("no row is open")
	}
	return string(h.m.edit.buf), h.m.edit.caret
}

func (h *harness) wantTyping(line string, caret int) {
	h.t.Helper()
	if got, at := h.typing(); got != line || at != caret || !h.m.edit.normal {
		h.t.Fatalf("in the row: %q caret %d (inside %v), want %q caret %d", got, at, h.m.edit.normal, line, caret)
	}
}

func places(t *testing.T) *harness {
	t.Helper()
	h := start(t).wide()
	h.pasteText("Alpha\n\tHeading:\n\t\tBuy milk\n\t\tSell milk\n\tCall Ann\nBeta\n\tBuy bread\n")
	return h
}

// flaky is a backend whose writes can be made to fail.
type flaky struct {
	Backend
	fail bool
}

func (f *flaky) Commit(ops []outline.Op, now int64) error {
	if f.fail {
		return errors.New("disk full")
	}
	return f.Backend.Commit(ops, now)
}

func reopen(t *testing.T, h *harness) *harness {
	t.Helper()
	h.st.Close()
	st, err := store.Open(h.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return resume(t, h.path, st, h.clock).wide()
}

func (f *flaky) SetFolds(changes map[string]bool) error {
	if f.fail {
		return errors.New("disk full")
	}
	return f.Backend.SetFolds(changes)
}

func init() {
	flashFor, recolorAfter, closeFlashFor, fadeFor, pulseEvery, riseEvery, glideEvery, msgRest, motionEvery = 0, 0, 0, 0, 0, 0, 0, 0, 0
}

func (h *harness) field(text, name string) string {
	h.t.Helper()
	for _, e := range h.m.rowNames {
		if e.label == text {
			return h.m.tree.Row(e.id).Fields[name]
		}
	}
	h.t.Fatalf("no row reads %q", text)
	return ""
}

func moving(t *testing.T) {
	motionEvery = time.Millisecond
	t.Cleanup(func() { motionEvery = 0 })
}

// frame draws frame of the motion running.
func (h *harness) frame(n int) {
	h.m.Update(motionMsg{h.m.motion.gen, n})
}

// frame is one key and the drawing that follows it.
func frame(m *Model, k string) {
	m.Update(key(k))
	m.View()
}

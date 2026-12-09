package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/store"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type harness struct {
	t     *testing.T
	path  string
	st    *store.Store
	m     *Model
	clock time.Time
}

func open(t *testing.T, path string) *harness {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return resume(t, path, st, time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC))
}

// resume starts the client at a given moment. The default is noon UTC on a
// Sunday, so the local day is the same in every zone.
func resume(t *testing.T, path string, st *store.Store, at time.Time) *harness {
	t.Helper()
	tree, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	folds, err := st.Folds()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, path: path, st: st, clock: at}
	m := newModel(tree, st, folds, h.now)
	n := 0
	m.newID = func() string { n++; return fmt.Sprintf("%s-row%03d", filepath.Base(path), n) }
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	h.m = m
	h.settle()
	return h
}

// now is the harness clock, for every model a test builds: the window's,
// and those Launch, Capture and List make.
func (h *harness) now() int64 { return h.clock.UnixMilli() }

// settle does a sync pass's work in the folder, which the program does away
// from the keys, and hands back what it found.
func (h *harness) settle() {
	for h.m.syncIO != nil && h.m.syncHeld == nil {
		h.m.Update(h.m.syncIO())
	}
	// A copy off this machine is worked on away from the keys too.
	for h.m.copyIO != nil {
		h.m.Update(h.m.copyIO())
	}
	// So is a read of a row's history from the log.
	for h.m.historyIO != nil {
		h.m.Update(h.m.historyIO())
	}
	// And a read of every pick and start.
	for h.m.picksIO != nil {
		h.m.Update(h.m.picksIO())
	}
}

// tick is the minute passing.
func (h *harness) tick() {
	h.m.Update(tickMsg{})
	h.settle()
}

func start(t *testing.T) *harness {
	return open(t, filepath.Join(t.TempDir(), "docket.db"))
}

func key(tok string) tea.KeyPressMsg {
	switch tok {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	}
	if rest, ok := strings.CutPrefix(tok, "alt+"); ok {
		k := key(rest)
		k.Mod |= tea.ModAlt
		k.Text = ""
		return k
	}
	switch tok {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	}
	if c, ok := strings.CutPrefix(tok, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: []rune(c)[0], Mod: tea.ModCtrl}
	}
	r := []rune(tok)
	return tea.KeyPressMsg{Code: r[0], Text: tok}
}

// press sends named keys; a token in quotes is typed character by character.
func (h *harness) press(toks ...string) *harness {
	h.t.Helper()
	// The program draws after every message, and drawing settles the
	// scroll position, so the harness draws too.
	send := func(k tea.KeyPressMsg) {
		h.m.Update(k)
		h.settle()
		h.m.View()
	}
	for _, tok := range toks {
		if len(tok) > 1 && strings.HasPrefix(tok, `"`) {
			for _, r := range strings.Trim(tok, `"`) {
				send(key(string(r)))
			}
			continue
		}
		send(key(tok))
	}
	return h
}

const sideCols = sidebarCols + 3

func (h *harness) lines() []string {
	return strings.Split(ansi.Strip(h.m.View().Content), "\n")
}

// rows is the outline pane as drawn: no sidebar, no header, no status line,
// no styling, and no indent guides, which are styling drawn in characters;
// guideRows keeps them.
func (h *harness) rows() string {
	h.t.Helper()
	return strings.ReplaceAll(h.guideRows(), guideMark, " ")
}

// guideRows is the outline pane as rows draws it, indent guides kept.
func (h *harness) guideRows() string {
	h.t.Helper()
	lines := h.lines()
	var out []string
	for _, l := range lines[1 : len(lines)-1] {
		if r := []rune(l); h.m.width >= sidebarFrom {
			l = string(r[min(h.m.sideWidth()+3, len(r)):])
		}
		if l = strings.TrimRight(l, " "); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// side is the sidebar, one entry per line with its spacing collapsed.
func (h *harness) side() string {
	h.t.Helper()
	lines := h.lines()
	var out []string
	for _, l := range lines[:len(lines)-1] {
		if r := []rune(l); h.m.width >= sidebarFrom {
			if len(r) < h.m.sideWidth()+3 {
				h.t.Fatalf("line narrower than the sidebar: %q", l)
			}
			l = string(r[:h.m.sideWidth()])
		}
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func (h *harness) wantSide(lines ...string) {
	h.t.Helper()
	if got, want := h.side(), strings.Join(lines, "\n"); got != want {
		h.t.Fatalf("sidebar:\n%s\n\nwant:\n%s", got, want)
	}
}

func (h *harness) header() string {
	l := h.lines()[0]
	if r := []rune(l); h.m.width >= sidebarFrom {
		l = string(r[min(h.m.sideWidth()+3, len(r)):])
	}
	return strings.TrimSpace(l)
}

func (h *harness) status() string {
	lines := h.lines()
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(lines[len(lines)-1]), ":help"))
}

// msg is the message as it reads, without the marks on its keys.
func (h *harness) msg() string { return plainKeys(h.m.msg) }

func (h *harness) wide() *harness {
	h.m.Update(tea.WindowSizeMsg{Width: 100, Height: 16})
	return h
}

// act presses a key that acts on rows, doubling the operators > and <.
func (h *harness) act(k string) {
	h.t.Helper()
	if k == ">" || k == "<" {
		h.press(k)
	}
	h.press(k)
}

// edge is a listed row as drawn: its text, and what its columns say
// ending at the pane's right edge.
func (h *harness) edge(text, columns string) string {
	w := h.m.width
	if w >= sidebarFrom {
		w -= h.m.sideWidth() + 3
	}
	return text + strings.Repeat(" ", max(w-ansi.StringWidth(text)-ansi.StringWidth(columns), 0)) + columns
}

func (h *harness) want(rows ...string) {
	h.t.Helper()
	if got, want := h.rows(), strings.Join(rows, "\n"); got != want {
		h.t.Fatalf("screen:\n%s\n\nwant:\n%s", got, want)
	}
}

func outlineOfThree(t *testing.T) *harness {
	h := start(t)
	h.press("o", `"Alpha"`, "enter", `"Beta"`, "enter", `"Gamma"`, "esc")
	h.want(
		"  · Alpha",
		"  · Beta",
		"▌ · Gamma",
	)
	return h
}

// project is one top-level row holding two tasks, the cursor on the second.
func project(t *testing.T) *harness {
	h := start(t)
	h.press("o", `"Project"`, "enter", "tab", `"First"`, "enter", `"Second"`, "esc")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"▌   ○ Second",
	)
	return h
}

func TestTypingAListChainsRows(t *testing.T) {
	h := outlineOfThree(t)
	// A fresh row left blank disappears and the cursor returns.
	h.press("o", "esc")
	h.want(
		"  · Alpha",
		"  · Beta",
		"▌ · Gamma",
	)
}

func TestIndentWhileTypingAndStructureKeys(t *testing.T) {
	h := project(t)
	h.press("K")
	h.want(
		"  ▾ Project",
		"▌   ○ Second",
		"    ○ First",
	)
	h.press("<", "<")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"▌ ○ Second",
	)
	h.press(">", ">")
	h.want(
		"  ▾ Project",
		"    ○ First",
		"▌   ○ Second",
	)
	h.press("<", "<", "<", "<")
	if h.msg() != "already at the top level" {
		t.Fatalf("msg = %q", h.msg())
	}
}

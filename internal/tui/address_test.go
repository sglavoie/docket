package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
)

// gl opens what quick capture puts in a row: a Mail message, a file by its
// URL, or a file by its path, as well as a web address.
func TestGxOpensMailAndFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, "plan.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, text, opened, status string }{
		{"mail", "Answer Ann message://%3Cabc@example.com%3E", "message://%3Cabc@example.com%3E", ""},
		{"file url", "Read file:///tmp/a%20b.pdf.", "file:///tmp/a%20b.pdf", ""},
		{"path", "Read " + file + ".", file, ""},
		{"path and line", "Fix " + file + ":12:3", file, ""},
		{"home", "Read ~/plan.md", filepath.Join(home, "plan.md"), ""},
		{"missing path passed over", "See /no/such/file then https://example.com", "https://example.com", ""},
		{"missing path said", "See /no/gone.txt", "", "no file at /no/gone.txt"},
		{"slash in a word is prose", "and/or 3/4", "", "no web address, Mail link or file in this row"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := start(t).wide()
			h.pasteText("Project\n\t" + c.text + " $open")
			h.press("g", "g", "j")
			opened := []string{}
			h.m.openURL = func(url string) error {
				opened = append(opened, url)
				return nil
			}
			steps := len(h.m.undo)
			h.press("g", "x")
			if c.opened == "" {
				if len(opened) != 0 || h.status() != c.status {
					t.Fatalf("opened %v, status %q", opened, h.status())
				}
				return
			}
			if !slices.Equal(opened, []string{c.opened}) || !strings.HasPrefix(h.status(), "opened ") {
				t.Fatalf("opened %v, status %q", opened, h.status())
			}
			if len(h.m.undo) != steps {
				t.Fatal("opening made an undo step")
			}
		})
	}
}

// A Mail link and a file URL are drawn as links, as a web address is; a path
// is not, since knowing it names a file would read the disk while drawing.
func TestMailAndFileLinksDrawn(t *testing.T) {
	for _, w := range []string{"message://%3Cx%3E", "file:///tmp/x", "https://a.b"} {
		if linkOf(w+".") != w {
			t.Fatalf("linkOf(%q) = %q", w+".", linkOf(w+"."))
		}
	}
	if linkOf("/tmp/x") != "" || pathOf("/tmp/x:12.") != "/tmp/x:12" || pathOf("and/or") != "" || pathOf("/") != "" {
		t.Fatal("paths are read as links, or not as paths")
	}
	if !strings.HasPrefix(pathOf("~/a"), "~/") {
		t.Fatal("a home path is not a path")
	}
}

// observeCommits makes the absence of a log write observable without
// reaching into SQLite; every stored operation passes through Commit.
type observeCommits struct {
	Backend
	calls int
}

func (b *observeCommits) Commit(ops []outline.Op, now int64) error {
	b.calls++
	return b.Backend.Commit(ops, now)
}

func TestGxOpensAddress(t *testing.T) {
	const address = "https://example.com/first"
	fixture := func(t *testing.T) (*harness, *[]string) {
		t.Helper()
		h := start(t).wide()
		h.pasteText("Project\n\tRead " + address + ".,;:!?) http://example.org/second $open\n\tDestination $open")
		h.press("g", "g", "j")
		opened := []string{}
		h.m.openURL = func(url string) error {
			opened = append(opened, url)
			return nil
		}
		return h, &opened
	}
	for _, place := range []string{"outline", "list", "filter"} {
		t.Run(place, func(t *testing.T) {
			h, opened := fixture(t)
			switch place {
			case "list":
				h.press("t", "f", `"Today"`, "enter")
			case "filter":
				h.press("/", `"Read"`, "ctrl+t", "enter")
			}
			// Leave both a remembered change and redo history to preserve.
			h.press("!", "u")
			rows, header := h.rows(), h.header()
			gen, undo, redo := h.m.tree.Gen(), len(h.m.undo), len(h.m.redo)
			older, newer, repeat := slices.Clone(h.m.older), slices.Clone(h.m.newer), h.m.repeat
			backend := &observeCommits{Backend: h.m.backend}
			h.m.backend = backend
			h.press("g", "x")
			if !slices.Equal(*opened, []string{address}) || h.status() != "opened "+address {
				t.Fatalf("opened = %v, status = %q", *opened, h.status())
			}
			if h.rows() != rows || h.header() != header || h.m.tree.Gen() != gen ||
				len(h.m.undo) != undo || len(h.m.redo) != redo || backend.calls != 0 ||
				!slices.Equal(h.m.older, older) || !slices.Equal(h.m.newer, newer) || h.m.repeat != repeat {
				t.Fatal("opening an address changed rows, history, the log, the place or dot repeat")
			}
			h.press(".")
			if len(*opened) != 1 || h.m.tree.Row(h.m.current()).Fields["flag"] != "1" {
				t.Fatal("dot did not retain the earlier flag change")
			}
		})
	}
	t.Run("opener error", func(t *testing.T) {
		h, opened := fixture(t)
		h.m.openURL = func(url string) error {
			*opened = append(*opened, url)
			return errors.New("opener unavailable")
		}
		rows, steps, gen := h.rows(), len(h.m.undo), h.m.tree.Gen()
		h.press("g", "x")
		if !slices.Equal(*opened, []string{address}) || h.status() != "opener unavailable" ||
			h.rows() != rows || len(h.m.undo) != steps || h.m.tree.Gen() != gen {
			t.Fatalf("failed opener changed rows or lost its error: %q", h.status())
		}
	})
	t.Run("a row with a link and an address reaches both", func(t *testing.T) {
		h, opened := fixture(t)
		h.press("L", `"Destination"`, "enter")
		rows, steps := h.rows(), len(h.m.undo)
		h.press("g", "l")
		h.want("  ○ Read "+address+".,;:!?) http://example.org/second", "    → Destination", "▌ ○ Destination ← Read https://example.com/fi…")
		if len(*opened) != 0 || len(h.m.undo) != steps {
			t.Fatal("following a row link opened an address or made an undo step")
		}
		h.press("ctrl+o")
		if h.rows() != rows {
			t.Fatal("the row link did not leave a jump back")
		}
		h.press("g", "x")
		if !slices.Equal(*opened, []string{address}) || h.rows() != rows {
			t.Fatalf("gx on a linked row = %v, %q", *opened, h.status())
		}
		h.press("g", "l", "d", "d", "ctrl+o", "g", "l")
		if len(*opened) != 1 || h.status() != "the linked row is gone" {
			t.Fatalf("gone link fell through to the address: %q", h.status())
		}
	})
	t.Run("selection and no address", func(t *testing.T) {
		h, opened := fixture(t)
		h.press("v")
		rows, steps := h.rows(), len(h.m.undo)
		h.press("g", "x")
		if !strings.HasPrefix(h.status(), "that works on one row: press Esc to clear the selection") ||
			h.rows() != rows || len(h.m.undo) != steps || len(*opened) != 0 {
			t.Fatalf("selection was not refused: %q", h.status())
		}
		h.press("esc", "j", "g", "x")
		if h.status() != "no web address, Mail link or file in this row" || len(*opened) != 0 {
			t.Fatalf("row without a link or address = %q", h.status())
		}
	})
}

func TestAWebAddressIsALink(t *testing.T) {
	lines := wrap([]word{{"", "see"}, {darkPalette.dim, "https://example.com/abcdef."}, {"", "http"}}, 12)
	if len(lines) != 3 {
		t.Fatalf("lines = %q", lines)
	}
	open := ansi.SetHyperlink("https://example.com/abcdef")
	for i, l := range lines {
		if strings.Count(l, open) != 1 || strings.Count(l, ansi.ResetHyperlink()) != 1 {
			t.Fatalf("line %d does not carry the whole address: %q", i, l)
		}
	}
	if !strings.HasPrefix(lines[0], "see "+open) || !strings.HasSuffix(lines[2], ansi.ResetHyperlink()+" http") {
		t.Fatalf("a plain word was linked: %q", lines)
	}
	if got := ansi.Strip(strings.Join(lines, "|")); got != "see https://|example.com/|abcdef. http" {
		t.Fatalf("text = %q", got)
	}
	for i, l := range lines {
		if ansi.StringWidth(l) > 12 {
			t.Fatalf("line %d is %d wide", i, ansi.StringWidth(l))
		}
	}
}

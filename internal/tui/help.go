package tui

import (
	_ "embed"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// help.txt is the reference as it is written: "## " opens a section and
// ":: " gives it a subtitle, "== " opens a group, and a line holding a tab is
// keys, then what they do. A line starting with the tab is a note on the line
// above. Backticks set off the keys named inside a description.
//
//go:embed help.txt
var helpSource string

type helpKind int

const (
	helpSection helpKind = iota
	helpGroup
	helpItem
)

// helpEntry is one line of the reference. A section keeps its title in keys
// and its subtitle in text; a note is an item without keys.
type helpEntry struct {
	kind       helpKind
	keys, text string
}

var helpDoc = readHelp(helpSource)

func readHelp(src string) []helpEntry {
	var doc []helpEntry
	for _, line := range strings.Split(src, "\n") {
		keys, text, item := strings.Cut(line, "\t")
		switch {
		case item:
			doc = append(doc, helpEntry{helpItem, keys, text})
		case strings.HasPrefix(line, "## "):
			doc = append(doc, helpEntry{kind: helpSection, keys: line[3:]})
		case strings.HasPrefix(line, ":: ") && len(doc) > 0:
			doc[len(doc)-1].text = line[3:]
		case strings.HasPrefix(line, "== "):
			doc = append(doc, helpEntry{kind: helpGroup, keys: line[3:]})
		}
	}
	return doc
}

const (
	helpKeyCols = 15 // the column the keys are read down
	helpMaxCols = 88 // a line longer than this is hard to read back
	helpStacked = 48 // narrower than this, keys sit above what they do
)

// helpPage is the reference laid out for one width: its lines, and for each
// section its title and the line it starts on.
type helpPage struct {
	lines  []string
	heads  []int
	titles []string
}

// helpWidth is the width the reference is drawn in: the pane's, beside the
// rail of sections when there is room for one.
func (m *Model) helpWidth() (pane int, rail bool) {
	w, _ := m.size()
	if w >= sidebarFrom {
		return w - sidebarCols - 3, true
	}
	return w, false
}

func (m *Model) helpLayout() helpPage {
	paneW, _ := m.helpWidth()
	w := min(paneW, helpMaxCols)
	c := m.colors()
	indent := 2 + helpKeyCols + 2
	stacked := w < helpStacked
	if stacked {
		indent = 4
	}
	margin := strings.Repeat(" ", indent)

	var p helpPage
	for _, e := range helpDoc {
		switch e.kind {
		case helpSection:
			if len(p.lines) > 0 {
				p.lines = append(p.lines, "")
			}
			p.heads = append(p.heads, len(p.lines))
			p.titles = append(p.titles, e.keys)
			title := c.accent + sgrBold + e.keys + sgrReset
			if e.text != "" {
				title += "  " + c.dim + e.text + sgrReset
			}
			p.lines = append(p.lines, title, "")
		case helpGroup:
			p.lines = append(p.lines, "", "  "+sgrBold+e.keys+sgrReset)
		case helpItem:
			plain, strong := "", sgrBold
			if e.keys == "" {
				plain, strong = c.dim, c.dim+sgrBold
			}
			body := helpWrap(e.text, max(w-indent, 8), plain, strong)
			used := ansi.StringWidth(e.keys)
			switch {
			case e.keys == "":
			case stacked || used > helpKeyCols:
				p.lines = append(p.lines, "  "+c.accent+e.keys+sgrReset)
			default:
				body[0] = "  " + c.accent + e.keys + sgrReset + strings.Repeat(" ", helpKeyCols-used+2) + body[0]
				p.lines = append(p.lines, body[0])
				body = body[1:]
			}
			for _, line := range body {
				p.lines = append(p.lines, margin+line)
			}
		}
	}
	for i, line := range p.lines {
		p.lines[i] = ansi.Truncate(line, paneW, "…")
	}
	return p
}

// helpWrap lays a description out in lines of at most width columns. What
// stands between backticks is a key and is drawn strong, the rest plain.
func helpWrap(text string, width int, plain, strong string) []string {
	lines := []string{""}
	used := 0
	key := false
	for _, raw := range strings.Fields(text) {
		var styled strings.Builder
		cols := 0
		for i, part := range strings.Split(raw, "`") {
			if i > 0 {
				key = !key
			}
			if part == "" {
				continue
			}
			style := plain
			if key {
				style = strong
			}
			if style != "" {
				part = style + part + sgrReset
			}
			styled.WriteString(part)
			cols += ansi.StringWidth(part)
		}
		if used > 0 && used+1+cols > width {
			lines, used = append(lines, ""), 0
		}
		if used > 0 {
			lines[len(lines)-1] += " "
			used++
		}
		lines[len(lines)-1] += styled.String()
		used += cols
	}
	return lines
}

func (m *Model) openHelp() {
	m.help, m.helpTop, m.helpPend, m.helpCount = true, 0, "", 0
	m.helpFind, m.helpQuery = nil, ""
}

// helpFolded is a line of the reference as it is searched: its text without
// styling, one lower-case rune for each rune it shows.
func helpFolded(line string) []rune {
	r := []rune(ansi.Strip(line))
	for i := range r {
		r[i] = unicode.ToLower(r[i])
	}
	return r
}

// helpSpans are where q stands in a line, as rune offsets of its text.
func helpSpans(line []rune, q []rune) [][2]int {
	var out [][2]int
	if len(q) == 0 {
		return nil
	}
	for i := 0; i+len(q) <= len(line); i++ {
		if string(line[i:i+len(q)]) == string(q) {
			out = append(out, [2]int{i, i + len(q)})
			i += len(q) - 1
		}
	}
	return out
}

// helpMatches are the lines of a page that hold the search, in order.
func helpMatches(p helpPage, q string) []int {
	folded := []rune(strings.ToLower(q))
	var at []int
	for i, line := range p.lines {
		if len(helpSpans(helpFolded(line), folded)) > 0 {
			at = append(at, i)
		}
	}
	return at
}

// helpMark draws a line with the search reversed wherever it stands, keeping
// the styles around it.
func helpMark(line string, q string) string {
	spans := helpSpans(helpFolded(line), []rune(strings.ToLower(q)))
	if len(spans) == 0 {
		return line
	}
	var b strings.Builder
	pos, span, in := 0, 0, false
	for i := 0; i < len(line); {
		if line[i] == '\x1b' {
			end := i + 1
			for end < len(line) && !(line[end] >= 0x40 && line[end] <= 0x7e && end > i+1) {
				end++
			}
			end = min(end+1, len(line))
			b.WriteString(line[i:end])
			if in {
				b.WriteString(sgrReverse) // a reset inside the match ends it too early
			}
			i = end
			continue
		}
		if span < len(spans) && pos == spans[span][0] {
			b.WriteString(sgrReverse)
			in = true
		}
		_, size := utf8.DecodeRuneInString(line[i:])
		b.WriteString(line[i : i+size])
		i += size
		pos++
		if in && pos == spans[span][1] {
			b.WriteString("\x1b[27m")
			in = false
			span++
		}
	}
	return b.String()
}

// helpGo puts the page on a line of the search.
func (m *Model) helpGo(line int) {
	m.helpHit, m.helpTop = line, line
}

// helpFindKey reads the search line. The page follows what is typed from
// where it stood; Enter keeps the search for n and N, Esc drops it and goes
// back.
func (m *Model) helpFindKey(msg tea.KeyPressMsg) {
	p := m.helpLayout()
	switch msg.String() {
	case "enter":
		m.helpQuery = strings.TrimSpace(string(m.helpFind.buf))
		m.helpFind = nil
		if len(helpMatches(p, m.helpQuery)) == 0 {
			m.helpQuery = ""
		}
	case "esc":
		m.helpFind, m.helpQuery = nil, ""
		m.helpTop = m.helpFrom
	default:
		m.helpFind.key(msg)
		m.helpQuery = strings.TrimSpace(string(m.helpFind.buf))
		m.helpTop, m.helpHit = m.helpFrom, -1
		at := helpMatches(p, m.helpQuery)
		if m.helpQuery == "" || len(at) == 0 {
			break
		}
		m.helpGo(at[0])
		for _, line := range at {
			if line >= m.helpFrom {
				m.helpGo(line)
				break
			}
		}
	}
	m.clampHelp(p)
}

// helpStep goes to the next match of the kept search after the one stood
// on, or the one before it, round past either end.
func (m *Model) helpStep(p helpPage, back bool) {
	at := helpMatches(p, m.helpQuery)
	if len(at) == 0 {
		return
	}
	next := at[0]
	if back {
		next = at[len(at)-1]
	}
	for i := range at {
		j := i
		if back {
			j = len(at) - 1 - i
		}
		if !back && at[j] > m.helpHit || back && at[j] < m.helpHit {
			next = at[j]
			break
		}
	}
	m.helpGo(next)
}

// helpRows is the number of help lines visible at once, under the header.
func (m *Model) helpRows() int {
	_, h := m.size()
	return max(h-2, 1)
}

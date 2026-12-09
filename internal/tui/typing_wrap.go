package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/sigil"
)

// window returns the part of the buffer that fits in avail columns with the
// caret inside it, coloured word by word, and the caret's column within it.
func (e *editor) window(avail int, style func(string) []word) (string, int) {
	if e.caret < e.off {
		e.off = e.caret
	}
	for e.off < e.caret && ansi.StringWidth(string(e.buf[e.off:e.caret])) > avail-1 {
		e.off++
	}

	styles := make([]string, len(e.buf))
	if style != nil {
		k := 0
		for _, span := range style(string(e.buf)) {
			for range []rune(span.text) {
				styles[k] = span.style
				k++
			}
		}
	}

	var b strings.Builder
	used, cur := 0, ""
	for i := e.off; i < len(e.buf); i++ {
		w := ansi.StringWidth(string(e.buf[i]))
		if used+w > avail {
			break
		}
		if styles[i] != cur {
			if cur != "" {
				b.WriteString(sgrReset)
			}
			b.WriteString(styles[i])
			cur = styles[i]
		}
		b.WriteRune(e.buf[i])
		used += w
	}
	if cur != "" {
		b.WriteString(sgrReset)
	}
	return b.String(), ansi.StringWidth(string(e.buf[e.off:e.caret]))
}

type textPoint struct{ x, y int }

// A position for every rune boundary keeps wrapping, arrows and the terminal
// caret in agreement. Spaces are cells too, including at the end of a line.
type editLayout struct {
	lines []string
	pos   []textPoint
}

func (e *editor) wrapped(width int, style func(string) []word) editLayout {
	width = max(width, 1)
	l := editLayout{pos: make([]textPoint, len(e.buf)+1)}
	widths := make([]int, len(e.buf))
	for i, r := range e.buf {
		if r >= ' ' && r < 0x7f {
			widths[i] = 1
		} else {
			widths[i] = ansi.StringWidth(string(r))
		}
	}
	var line strings.Builder
	currentStyle := ""
	setStyle := func(style string) {
		if style == currentStyle {
			return
		}
		if currentStyle != "" {
			line.WriteString(sgrReset)
		}
		line.WriteString(style)
		currentStyle = style
	}
	selFrom, selTo := e.selSpan()
	x, y := 0, 0
	next := func() {
		setStyle("")
		l.lines = append(l.lines, line.String())
		line = strings.Builder{}
		x, y = 0, y+1
	}
	for i := 0; i < len(e.buf); {
		// A body breaks its lines where they were broken, and draws a tab to
		// the next stop of four.
		switch e.buf[i] {
		case '\n':
			l.pos[i] = textPoint{x, y}
			next()
			i++
			continue
		case '\t':
			tab := 4 - x%4
			if x > 0 && x+tab > width {
				next()
				tab = 4
			}
			l.pos[i] = textPoint{x, y}
			if e.sel && i >= selFrom && i < selTo {
				setStyle(sgrReverse)
			} else {
				setStyle("")
			}
			line.WriteString(strings.Repeat(" ", min(tab, width)))
			x += min(tab, width)
			i++
			continue
		}
		end, wordWidth := i+1, widths[i]
		if e.buf[i] != ' ' {
			for end < len(e.buf) && !isBlank(e.buf[end]) {
				wordWidth += widths[end]
				end++
			}
			if wordWidth <= width && x > 0 && x+wordWidth > width {
				next()
			}
		}
		spans := []word{{text: string(e.buf[i:end])}}
		if style != nil && e.buf[i] != ' ' {
			spans = style(spans[0].text)
		}
		for _, span := range spans {
			for _, r := range span.text {
				if x > 0 && x+widths[i] > width {
					next()
				}
				l.pos[i] = textPoint{x, y}
				if e.sel && i >= selFrom && i < selTo || i >= e.flash[0] && i < e.flash[1] {
					setStyle(span.style + sgrReverse)
				} else {
					setStyle(span.style)
				}
				line.WriteRune(r)
				x += widths[i]
				i++
			}
		}
	}
	// A terminal caret needs a cell even after an exactly full final line.
	if x >= width {
		next()
	}
	l.pos[len(e.buf)] = textPoint{x, y}
	setStyle("")
	l.lines = append(l.lines, line.String())
	return l
}

func (l editLayout) at(line, column int) int {
	best := 0
	for i, p := range l.pos {
		if p.y == line {
			if p.x > column {
				return best
			}
			best = i
		} else if p.y > line {
			break
		}
	}
	return best
}

func (m *Model) editWidth() int {
	if m.edit != nil && m.edit.body {
		w, _ := m.size()
		if w >= sidebarFrom {
			w -= m.sideWidth() + 3
		}
		return m.bodyWidth(w)
	}
	if m.edit != nil && m.edit.side {
		return max(m.sideWidth()-2, 1) // after the gutter and its space
	}
	w, _ := m.size()
	if w >= sidebarFrom {
		w -= m.sideWidth() + 3
	}
	return max(w-m.numberCols()-4-2*m.vis[m.cursor].depth, 1)
}

func (m *Model) editVertical(by int) {
	e := m.edit
	l := e.wrapped(m.editWidth(), nil)
	p := l.pos[e.caret]
	if !e.vertical {
		e.column = p.x
	}
	e.vertical = true
	line := p.y + by
	if line >= 0 && line < len(l.lines) {
		e.caret = l.at(line, e.column)
		return
	}
	m.editNext(by)
	if m.edit != e && m.edit != nil {
		l = m.edit.wrapped(m.editWidth(), nil)
		line = 0
		if by < 0 {
			line = len(l.lines) - 1
		}
		m.edit.caret = l.at(line, e.column)
		m.edit.column, m.edit.vertical = e.column, true
	}
}

// valueList uses the draft while cycling, so every candidate stays visible.
func (m *Model) valueList(e *editor, surface string) (names []string, from int, mark string) {
	if e.walkDraft != "" {
		draft := []rune(e.walkDraft)
		mark, from, names = m.sigilValues(&editor{buf: draft, caret: len(draft)}, surface)
		return names, from, mark
	}
	mark, from, names = m.sigilValues(e, surface)
	if len(names) == 1 && names[0] == strings.ToLower(string(e.buf[from:])) {
		names = nil // a single finished value has nothing left to complete
	}
	return names, from, mark
}

// completionSuffix is the first extension the right arrow can write.
func (m *Model) completionSuffix(e *editor, surface string) string {
	_, from, names := m.sigilValues(e, surface)
	stem := len(e.buf) - from
	for _, name := range names {
		runes := []rune(name)
		if len(runes) > stem {
			return string(runes[stem:])
		}
	}
	return ""
}

// walkValues walks the popup: Tab, Down and Ctrl+N write the next
// name, Shift+Tab, Up and Ctrl+P the one before, and past either end the
// word is as it was typed. On a filter the arrows recall until a walk is
// begun. Any other key ends the walk where it stands. It reports whether
// the key was the walk's.
func (m *Model) walkValues(e *editor, surface, k string) bool {
	by := 0
	switch k {
	case "tab":
		by = 1
	case "shift+tab":
		by = -1
	case "ctrl+n":
		by = 1
	case "ctrl+p":
		by = -1
	case "down", "up":
		// A filter's arrows recall prior lines until a walk is begun.
		if surface != askFilter || e.walkDraft != "" {
			by = 1
			if k == "up" {
				by = -1
			}
		}
	}
	if by == 0 {
		e.walk, e.walkDraft = 0, ""
		return false
	}
	names, from, _ := m.valueList(e, surface)
	if len(names) == 0 {
		e.walk, e.walkDraft = 0, ""
		return false
	}
	if surface == askFilter && len(names) == 1 {
		e.buf = []rune(string(e.buf[:from]) + names[0])
		e.caret = len(e.buf)
		return true
	}
	if e.walkDraft == "" {
		e.walkDraft = string(e.buf)
	}
	n := len(names)
	e.walk = (e.walk + by + n + 1) % (n + 1)
	line := e.walkDraft
	if e.walk > 0 {
		line = string([]rune(e.walkDraft)[:from]) + names[e.walk-1]
	}
	e.buf, e.caret = []rune(line), len([]rune(line))
	return true
}

// valueItems are the values as the popup draws them: a colour in itself, a
// tag in its own colour, anything else plain.
func (m *Model) valueItems(names []string, mark string) []string {
	items := make([]string, len(names))
	for i, name := range names {
		switch mark {
		case "~":
			items[i] = m.colorOf(name) + name
		case "#":
			items[i] = m.tagColor(name) + name
		default:
			items[i] = name
		}
	}
	// A tag or a context says how many rows carry it, dim and right-aligned
	// beside its name, so the one list reads both and the line need not.
	var counts []string
	switch mark {
	case "##":
		for _, name := range names {
			counts = append(counts, strconv.Itoa(m.contextUse[name]))
		}
	case "#":
		for _, name := range names {
			counts = append(counts, strconv.Itoa(m.tagCount(name)))
		}
	default:
		return items
	}
	nameW, countW := 0, 0
	for i, name := range names {
		nameW, countW = max(nameW, ansi.StringWidth(name)), max(countW, len(counts[i]))
	}
	for i, name := range names {
		items[i] += strings.Repeat(" ", nameW-ansi.StringWidth(name)+2+countW-len(counts[i])) + m.colors().dim + counts[i]
	}
	return items
}

// tagCount is how many live rows carry a tag: a bare name counts every
// value it carries, as #est counts each #est=…, and a name=value that one.
func (m *Model) tagCount(name string) int {
	if strings.Contains(name, "=") {
		return m.tagUse[name]
	}
	n := 0
	for tag, use := range m.tagUse {
		if sigil.TagName(tag) == name {
			n += use
		}
	}
	return n
}

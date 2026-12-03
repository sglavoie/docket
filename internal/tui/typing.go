package tui

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/sigil"
)

// The surfaces a line is typed on. Each reads its own grammar, so each has
// its own answer to what a word means.
const surfaceRow = "row"

var dateWords = []string{"today", "tomorrow", "mon", "tue", "wed", "thu", "fri", "sat", "sun", "eow", "eom"}

// looksLikeSigil reports a word that starts like a sigil. When the grammar
// cannot read such a word it stays plain text, and the line says so in colour
// while it is typed.
func looksLikeSigil(w string) bool {
	return len(w) > 1 && w != "##" && strings.ContainsRune("#@$~", rune(w[0]))
}

// styler returns styled spans for a line. Filter phrases stay whole and
// alternatives can carry different styles; other surfaces read each word.
func (m *Model) styler(surface string) func(string) []word {
	today := m.today()
	row := func(w string) string {
		switch {
		case w[0] == '~' && sigil.IsSigil(w, today):
			// A colour is drawn in itself, so it is seen before it is kept.
			c, _ := sigil.ParseColor(w[1:])
			return m.colorOf(c)
		case sigil.IsSigil(w, today):
			return m.colors().accent
		case looksLikeSigil(w):
			return m.colors().warn
		}
		return ""
	}
	styleWord := func(w string) []word {
		style := ""
		switch surface {
		case surfaceRow:
			style = row(w)
		case askCapture:
			style = row(w)
			if name, ok := strings.CutPrefix(w, "%"); ok && name != "" {
				style = m.colors().warn
				if len(match(name, 2, m.targets(askMove))) > 0 {
					style = m.colors().accent
				}
			}
		case askStamp:
			if w != "-" {
				style = m.colors().accent
				if _, bad := parseStamp(w, today); bad != "" {
					style = m.colors().warn
				}
			}
		case askFilter:
			// A bar or a bracket standing alone joins or groups terms.
			if w == "|" || w == "(" || w == ")" || w == "-(" {
				style = m.colors().accent
				break
			}
			terms := parseQuery(w, today)
			if len(terms) == 0 {
				break
			}
			parts := filterParts(w, true)
			if len(parts) == len(terms[0].any) {
				var spans []word
				for i, c := range terms[0].any {
					if i > 0 {
						spans = append(spans, word{"", "|"})
					}
					style = ""
					if c.kind != 't' {
						style = m.colors().accent
					}
					spans = append(spans, word{style, parts[i]})
				}
				if len(parts) > 1 || terms[0].any[0].kind != 't' {
					return spans
				}
			}
			// An unreadable sigil side makes the whole word literal text.
			quoted := make([]bool, len(parts))
			for i, part := range parts {
				part = strings.TrimPrefix(part, "-")
				if terms[0].above {
					part = strings.TrimPrefix(part, "^")
				}
				if terms[0].below {
					part = strings.TrimPrefix(part, "_")
				}
				if terms[0].parent {
					part = strings.TrimPrefix(part, "<")
				}
				if terms[0].child {
					part = strings.TrimPrefix(part, ">")
				}
				quoted[i] = strings.HasPrefix(part, `"`)
				if part != "" && strings.ContainsRune(sigilStarts, rune(part[0])) {
					style = m.colors().warn
				}
			}
			// Even when another side is unreadable, phrases stay plain.
			if style != "" && slices.Contains(quoted, true) {
				var spans []word
				for i, part := range parts {
					if i > 0 {
						spans = append(spans, word{"", "|"})
					}
					partStyle := style
					if quoted[i] {
						partStyle = ""
					}
					spans = append(spans, word{partStyle, part})
				}
				return spans
			}
		}
		return []word{{style, w}}
	}
	return func(line string) []word {
		parts := strings.Split(line, " ")
		if surface == askFilter {
			parts = filterParts(line, false)
		}
		var spans []word
		first := true
		for _, part := range parts {
			if part == "" {
				continue
			}
			i := strings.Index(line, part)
			if i > 0 {
				spans = append(spans, word{"", line[:i]})
			}
			if first && part == sigil.NoteMark && (surface == surfaceRow || surface == askCapture) {
				// Only leading the line does the mark make a note, so only
				// there is it drawn as a sigil.
				spans = append(spans, word{m.colors().accent, part})
			} else {
				spans = append(spans, styleWord(part)...)
			}
			first = false
			line = line[i+len(part):]
		}
		if line != "" {
			spans = append(spans, word{"", line})
		}
		return spans
	}
}

// sigilValues returns the mark, where its value starts in runes, and the
// values matching the tail of the line.
func (m *Model) sigilValues(e *editor, surface string) (mark string, from int, values []string) {
	if surface != surfaceRow && surface != askCapture && surface != askStamp && surface != askFilter {
		return "", 0, nil
	}
	if e.normal || e.body || e.caret != len(e.buf) || len(e.buf) == 0 || isBlank(e.buf[len(e.buf)-1]) {
		return "", 0, nil
	}
	line := string(e.buf)
	word := line[strings.LastIndexAny(line, " \t")+1:]
	if surface == askFilter {
		parts := filterParts(line, false)
		if len(parts) == 0 || !strings.HasSuffix(line, parts[len(parts)-1]) {
			return "", 0, nil
		}
		word = parts[len(parts)-1]
	}
	if surface == askStamp && strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "-#") {
		return "", 0, nil // only a tag or context removal takes a value
	}
	if surface == askStamp || surface == askFilter {
		word = strings.TrimPrefix(word, "-")
	}
	if surface == askFilter {
		for _, twice := range []string{"^^", "__", "<<", ">>"} {
			if strings.HasPrefix(word, twice) {
				return "", 0, nil
			}
		}
		// One mark of where the term is read: above, below, parent or child.
		if word != "" && strings.ContainsRune("^_<>", rune(word[0])) {
			word = word[1:]
		}
	}
	if word == "" {
		return "", 0, nil
	}
	if parts := filterParts(word, true); surface == askFilter && len(parts) > 1 {
		sig := word[:len(word)-len(strings.TrimLeft(word, sigilStarts))]
		word = parts[len(parts)-1]
		if word == "" || !strings.ContainsRune(sigilStarts, rune(word[0])) {
			word = sig + word
		}
		if word == "" {
			return "", 0, nil
		}
	}
	mark = word[:1]
	if strings.HasPrefix(word, "@@") || strings.HasPrefix(word, "##") {
		mark = word[:2]
	}
	from = len(e.buf) - len([]rune(word[len(mark):]))
	typed := strings.ToLower(word[len(mark):])
	var offers []string
	switch mark {
	case "@@":
		offers = dateWords
		if surface == askFilter {
			offers = append([]string{"later"}, dateWords...)
		}
	case "##":
		offers = m.contexts
	case "#":
		offers = m.tags
	case "$":
		offers = sigil.StateNames
		if surface == askFilter {
			offers = append(slices.Clone(offers), "next", "today", "first", "ready", "project", "missed", "pinned", "blocked", "keystone", "borrowed", "near", "unlocked", "unchecked", "dodged")
		}
	case "@":
		offers = dateWords
		if surface == askFilter {
			offers = append([]string{"overdue", "week"}, dateWords...)
		}
	case "~":
		// On the filter, ~ asks when a row changed, which is no colour.
		if surface != askFilter {
			offers = sigil.ColorNames
		}
	}
	for _, o := range offers {
		if strings.HasPrefix(o, typed) {
			values = append(values, o)
		}
	}
	return mark, from, values
}

// tagsByUse orders the tags in use, most used first.
func tagsByUse(count map[string]int) []string {
	tags := make([]string, 0, len(count))
	for tag := range count {
		tags = append(tags, tag)
	}
	sort.Slice(tags, func(i, j int) bool {
		if count[tags[i]] != count[tags[j]] {
			return count[tags[i]] > count[tags[j]]
		}
		return tags[i] < tags[j]
	})
	return tags
}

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

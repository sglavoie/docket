package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// isBlank is a character the word motions pass over.
func isBlank(r rune) bool { return r == ' ' || r == '\n' || r == '\t' }

// lineStart is where the line holding at begins.
func lineStart(buf []rune, at int) int {
	at = min(at, len(buf))
	for at > 0 && buf[at-1] != '\n' {
		at--
	}
	return at
}

// lineEnd is the newline that ends the line holding at, or the end.
func lineEnd(buf []rune, at int) int {
	for at < len(buf) && buf[at] != '\n' {
		at++
	}
	return at
}

// firstChar is the first character of the line holding at that is not blank.
func firstChar(buf []rune, at int) int {
	i, end := lineStart(buf, at), lineEnd(buf, at)
	for i < end && (buf[i] == ' ' || buf[i] == '\t') {
		i++
	}
	return i
}

// emptyLine reports whether the line starting at holds nothing.
func emptyLine(buf []rune, start int) bool {
	return start >= len(buf) || buf[start] == '\n'
}

// lineStarts are where each line of a body begins.
func lineStarts(buf []rune) []int {
	starts := []int{0}
	for i, r := range buf {
		if r == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// lineOf is the index of the line holding at.
func lineOf(starts []int, at int) int {
	n := 0
	for n+1 < len(starts) && starts[n+1] <= at {
		n++
	}
	return n
}

// paragraphMove is the next or previous empty line past the paragraph the
// caret is in, else the end or the start.
func paragraphMove(buf []rune, at int, forward bool, n int) int {
	starts := lineStarts(buf)
	empty := func(l int) bool { return emptyLine(buf, starts[l]) }
	l := lineOf(starts, at)
	for range n {
		if forward {
			for l+1 < len(starts) && empty(l+1) {
				l++
			}
			for l+1 < len(starts) && !empty(l+1) {
				l++
			}
			if l+1 >= len(starts) {
				return max(len(buf)-1, 0)
			}
			l++
			continue
		}
		for l > 0 && empty(l-1) {
			l--
		}
		for l > 0 && !empty(l-1) {
			l--
		}
		if l == 0 {
			return 0
		}
		l--
	}
	return starts[l]
}

// sentenceStarts are where the sentences of a body begin: its start, the
// first character after a full stop, question or exclamation mark and the
// blanks after it, and the first character of a paragraph.
func sentenceStarts(buf []rune) []int {
	starts := []int{0}
	for i := 1; i < len(buf); i++ {
		if isBlank(buf[i]) {
			continue
		}
		j := i - 1
		for j >= 0 && isBlank(buf[j]) {
			j--
		}
		if j == i-1 {
			continue // inside a word
		}
		gap := buf[j+1 : i]
		blankLine := strings.Count(string(gap), "\n") > 1
		if j < 0 || blankLine || strings.ContainsRune(".!?", buf[j]) {
			starts = append(starts, i)
		}
	}
	return starts
}

// sentenceMove is the start of the next or previous sentence.
func sentenceMove(buf []rune, at int, forward bool, n int) int {
	starts := sentenceStarts(buf)
	for range n {
		if forward {
			next := max(len(buf)-1, 0)
			for _, s := range starts {
				if s > at {
					next = s
					break
				}
			}
			at = next
			continue
		}
		prev := 0
		for _, s := range starts {
			if s >= at {
				break
			}
			prev = s
		}
		at = prev
	}
	return at
}

// lineSpan is the whole lines from the one holding a to the one holding b,
// with the newline that ends them, or the one before the last line.
func lineSpan(buf []rune, a, b int) (from, to int) {
	from, to = lineStart(buf, min(a, b)), lineEnd(buf, max(a, b))
	if to < len(buf) {
		return from, to + 1
	}
	if from > 0 {
		return from - 1, to
	}
	return from, to
}

// linesDown is a place on the line n-1 lines below the one holding at.
func linesDown(buf []rune, at, n int) int {
	for range n - 1 {
		end := lineEnd(buf, at)
		if end >= len(buf) {
			break
		}
		at = end + 1
	}
	return at
}

// bodyLines acts on whole lines: d deletes them, c empties them and types
// there, and y copies them, newline and all, so p puts them as lines.
func (m *Model) bodyLines(e *editor, op string, a, b int) int {
	from, to := lineSpan(e.buf, a, b)
	if isCaseOp(op) {
		e.keep()
		e.recase(op, from, to)
		e.caret = firstChar(e.buf, lineStart(e.buf, min(a, b)))
		return textChanged
	}
	if op == "y" {
		text := string(e.buf[lineStart(e.buf, min(a, b)):lineEnd(e.buf, max(a, b))]) + "\n"
		m.textRegister = text
		e.flash = [2]int{from, to}
		m.pendingCmd = tea.Batch(tea.SetClipboard(text), m.startFlash())
		e.caret = lineStart(e.buf, min(a, b))
		return textMoved
	}
	e.keep()
	m.textRegister = string(e.buf[lineStart(e.buf, min(a, b)):lineEnd(e.buf, max(a, b))]) + "\n"
	if op == "c" {
		start := lineStart(e.buf, min(a, b))
		e.cut(start, lineEnd(e.buf, max(a, b)))
		return e.typeAt(start)
	}
	e.cut(from, to)
	e.caret = firstChar(e.buf, min(from, len(e.buf)))
	return textChanged
}

// shiftLines shifts the lines a selection stands on by n tabs, as > and < do
// on a Vim selection: > puts a tab before each line with text, and < takes
// one away, else up to four spaces. The selection stays, so
// each press shifts again, and the anchor and caret keep their characters.
func (m *Model) shiftLines(e *editor, n int, right bool) {
	starts := lineStarts(e.buf)
	first, last := lineOf(starts, min(e.anchor, e.caret)), lineOf(starts, max(e.anchor, e.caret))
	type mark struct{ line, col int }
	at := func(p int) mark { l := lineOf(starts, p); return mark{l, p - starts[l]} }
	anchor, caret := at(e.anchor), at(e.caret)
	lines := strings.Split(string(e.buf), "\n")
	shifted := make([]int, len(lines)) // characters added to each line, or taken
	for i := first; i <= last; i++ {
		line := lines[i]
		if right {
			if strings.TrimSpace(line) != "" {
				lines[i] = strings.Repeat("\t", n) + line
				shifted[i] = n
			}
			continue
		}
		for range n {
			switch {
			case strings.HasPrefix(line, "\t"):
				line = line[1:]
			case strings.HasPrefix(line, " "):
				line = line[min(4, len(line)-len(strings.TrimLeft(line, " "))):]
			}
		}
		shifted[i] = len([]rune(line)) - len([]rune(lines[i]))
		lines[i] = line
	}
	if !slices.ContainsFunc(shifted, func(d int) bool { return d != 0 }) {
		m.msg = "nothing to shift: no line there is indented"
		if right {
			m.msg = "nothing to shift: the lines are empty"
		}
		return
	}
	e.keep()
	e.buf = []rune(strings.Join(lines, "\n"))
	starts = lineStarts(e.buf)
	place := func(p mark) int {
		return starts[p.line] + max(p.col+shifted[p.line], 0)
	}
	e.anchor, e.caret = place(anchor), place(caret)
	e.rest()
}

// bodyPut puts lines the register holds below or above the caret's line.
func (e *editor) bodyPut(text string, below bool) {
	text = strings.TrimSuffix(text, "\n")
	at := lineStart(e.buf, e.caret)
	if below {
		end := lineEnd(e.buf, e.caret)
		if end >= len(e.buf) {
			e.caret = end
			e.insert([]rune("\n" + text))
			e.caret = end + 1
			return
		}
		at = end + 1
	}
	e.caret = at
	e.insert([]rune(text + "\n"))
	e.caret = at
}

// bodyJoin joins the next line onto the caret's with one blank.
func (e *editor) bodyJoin() bool {
	end := lineEnd(e.buf, e.caret)
	if end >= len(e.buf) {
		return false
	}
	next := end + 1
	for next < len(e.buf) && (e.buf[next] == ' ' || e.buf[next] == '\t') {
		next++
	}
	glue := " "
	if end == lineStart(e.buf, end) || next >= len(e.buf) || e.buf[next] == '\n' {
		glue = ""
	}
	e.keep()
	e.cut(end, next)
	e.caret = end
	e.insert([]rune(glue))
	e.caret = end
	return true
}

// paragraph is the span a paragraph object names: the run of lines holding
// text around the caret, or of empty lines, whole, with the empty lines
// after it for ap.
func paragraph(buf []rune, at int, inner bool) (from, to int) {
	starts := lineStarts(buf)
	empty := func(l int) bool { return emptyLine(buf, starts[l]) }
	l := lineOf(starts, at)
	first, last := l, l
	for first > 0 && empty(first-1) == empty(l) {
		first--
	}
	for last+1 < len(starts) && empty(last+1) == empty(l) {
		last++
	}
	if !inner && !empty(l) {
		for last+1 < len(starts) && empty(last+1) {
			last++
		}
	}
	return lineSpan(buf, starts[first], starts[last])
}

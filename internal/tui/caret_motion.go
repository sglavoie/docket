package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strings"
)

// textMotion reads a motion key from the caret: where it goes, and whether
// an operator takes the character it lands on. arg is the character an f, F,
// t or T looks for.
func (m *Model) textMotion(e *editor, k string, arg rune, count int) (target int, inclusive, ok bool) {
	n, at := max(count, 1), e.caret
	if e.body {
		if target, inclusive, done := bodyMotion(e, k, n); done {
			return target, inclusive, true
		}
	}
	big := k == "W" || k == "B" || k == "E" || k == "gE"
	switch k {
	case "h", "left", "backspace":
		return max(at-n, 0), false, true
	case "ge", "gE":
		for range n {
			at = wordEndBack(e.buf, at, big)
		}
		return at, true, true
	case "%":
		end := len(e.buf)
		if e.body {
			end = lineEnd(e.buf, at)
		}
		target, ok := bracketMatch(e.buf, at, end)
		return target, true, ok
	case "l", "right", "space":
		return min(at+n, len(e.buf)), false, true
	case "0", "home", "^":
		return 0, false, true
	case "$", "end":
		return max(len(e.buf)-1, 0), true, true
	case "w", "W":
		for range n {
			at = wordNext(e.buf, at, big)
		}
		return at, false, true
	case "b", "B":
		for range n {
			at = wordPrev(e.buf, at, big)
		}
		return at, false, true
	case "e", "E":
		for range n {
			at = wordEnd(e.buf, at, big)
		}
		return at, true, true
	case ";", ",":
		// The last find again, or turned around.
		f := m.charFind
		if f.key == "" {
			return at, false, false
		}
		if k == "," {
			f.key = map[string]string{"f": "F", "F": "f", "t": "T", "T": "t"}[f.key]
		}
		return m.textFind(e, f, n)
	case "f", "F", "t", "T":
		m.charFind = charFind{k, arg}
		return m.textFind(e, m.charFind, n)
	case "n", "N":
		// For an operator: the nth match in this row, and no further.
		for range n {
			next, ok := hitFrom(textHits(e.buf, m.findMarks()), at, k == "n")
			if !ok {
				return e.caret, false, false
			}
			at = next
		}
		return at, false, true
	}
	return at, false, false
}

// textFind is the nth character f.ch from the caret in f.key's direction; t
// and T stop one short of it.
func (m *Model) textFind(e *editor, f charFind, n int) (int, bool, bool) {
	step := 1
	if f.key == "F" || f.key == "T" {
		step = -1
	}
	for i := e.caret + step; i >= 0 && i < len(e.buf); i += step {
		if e.buf[i] != f.ch {
			continue
		}
		if n--; n == 0 {
			if f.key == "t" || f.key == "T" {
				i -= step
			}
			return i, step > 0, true
		}
	}
	return e.caret, false, false
}

var textPairs = map[string][2]rune{
	"(": {'(', ')'}, ")": {'(', ')'}, "b": {'(', ')'},
	"[": {'[', ']'}, "]": {'[', ']'},
	"{": {'{', '}'}, "}": {'{', '}'}, "B": {'{', '}'},
	"<": {'<', '>'}, ">": {'<', '>'},
}

// textObject is the span a text object names around the caret: a word, what
// is between quotes, or what is between brackets. inner leaves out the
// blanks after a word and the marks themselves.
func textObject(e *editor, k string, inner bool) (from, to int, ok bool) {
	if len(e.buf) == 0 {
		return 0, 0, false
	}
	at := min(e.caret, len(e.buf)-1)
	if k == "p" && e.body {
		from, to = paragraph(e.buf, at, inner)
		return from, to, true
	}
	switch k {
	case "w", "W":
		big := k == "W"
		c := wordClass(e.buf[at], big)
		from, to = at, at+1
		for from > 0 && wordClass(e.buf[from-1], big) == c {
			from--
		}
		for to < len(e.buf) && wordClass(e.buf[to], big) == c {
			to++
		}
		if inner || c == 0 {
			return from, to, true
		}
		// The blanks after the word go with it, else the ones before.
		if to < len(e.buf) && isBlank(e.buf[to]) {
			for to < len(e.buf) && isBlank(e.buf[to]) {
				to++
			}
		} else {
			for from > 0 && isBlank(e.buf[from-1]) {
				from--
			}
		}
		return from, to, true
	case `"`, "'", "`":
		// The pair the caret is in, else the first one after it.
		q := []rune(k)[0]
		var marks []int
		for i, r := range e.buf {
			if r == q {
				marks = append(marks, i)
			}
		}
		for i := 0; i+1 < len(marks); i += 2 {
			if marks[i+1] >= at {
				if inner {
					return marks[i] + 1, marks[i+1], true
				}
				return marks[i], marks[i+1] + 1, true
			}
		}
	default:
		pair, known := textPairs[k]
		if !known {
			return 0, 0, false
		}
		from, depth := at, 0
		for ; from >= 0; from-- {
			if e.buf[from] == pair[1] && from != at {
				depth++
			} else if e.buf[from] == pair[0] {
				if depth == 0 {
					break
				}
				depth--
			}
		}
		if from < 0 {
			return 0, 0, false
		}
		for to, depth = from+1, 0; to < len(e.buf); to++ {
			if e.buf[to] == pair[0] {
				depth++
			} else if e.buf[to] == pair[1] {
				if depth == 0 {
					if inner {
						return from + 1, to, true
					}
					return from, to + 1, true
				}
				depth--
			}
		}
	}
	return 0, 0, false
}

// fieldSigils names the fields a field object reads, by the character that
// starts them.
var fieldSigils = map[string]string{
	"@": "deadline or start",
	"#": "tag or context",
	"$": "state",
	"~": "colour",
	"*": "repeat",
}

// fieldObject is the span of a field in the row's line: the one the caret
// is on, else the first after it, else the last before it. inner is its
// value without the characters that start it (@ @@ # ## $ ~ *); the whole
// field takes the blanks after it, else the ones before, as aw does. A word
// the row grammar does not read as that field is text, and passed over.
func (m *Model) fieldObject(e *editor, k string, inner bool) (from, to int, ok bool) {
	today := m.today()
	type span struct{ from, to int }
	var fields []span
	for i := 0; i < len(e.buf); {
		if isBlank(e.buf[i]) {
			i++
			continue
		}
		j := i
		for j < len(e.buf) && !isBlank(e.buf[j]) {
			j++
		}
		if w := string(e.buf[i:j]); strings.HasPrefix(w, k) && sigil.IsSigil(w, today) {
			fields = append(fields, span{i, j})
		}
		i = j
	}
	if len(fields) == 0 {
		return 0, 0, false
	}
	at := min(e.caret, max(len(e.buf)-1, 0))
	f := fields[len(fields)-1]
	for _, s := range fields {
		if s.to > at {
			f = s
			break
		}
	}
	from, to = f.from, f.to
	if inner {
		from++
		if (k == "@" || k == "#") && from < to && string(e.buf[from]) == k {
			from++ // @@ a start, ## a context
		}
		return from, to, true
	}
	if to < len(e.buf) && isBlank(e.buf[to]) {
		for to < len(e.buf) && isBlank(e.buf[to]) {
			to++
		}
	} else {
		for from > 0 && isBlank(e.buf[from-1]) {
			from--
		}
	}
	return from, to, true
}

// keep remembers the line before a change, for u inside the row.
func (e *editor) keep() {
	e.past = append(e.past, snapshot{slices.Clone(e.buf), e.caret})
	e.ahead = nil
}

// cut removes a span of the line and returns it.
func (e *editor) cut(from, to int) string {
	text := string(e.buf[from:to])
	e.buf = append(e.buf[:from:from], e.buf[to:]...)
	e.caret = from
	return text
}

// rest puts the caret back on a character once a change is done.
func (e *editor) rest() {
	e.caret = max(0, min(e.caret, len(e.buf)-1))
	// In a body the caret stays off the newline that ends a line with text.
	if e.body && e.caret < len(e.buf) && e.buf[e.caret] == '\n' && e.caret > lineStart(e.buf, e.caret) {
		e.caret--
	}
}

// typeAt opens typing at a place in the line. What is typed joins the change
// that opened it, and Esc puts the caret back on a character: typing opened
// inside a row ends inside it.
func (e *editor) typeAt(at int) int {
	e.caret = max(0, min(at, len(e.buf)))
	e.normal, e.inside = false, true
	e.mark("text")
	return textTyping
}

// textBack ends typing opened inside the row and puts the caret back on a
// character, where the grammar goes on.
func (m *Model) textBack(e *editor) {
	if !e.body && !e.side {
		m.typedAt = typedSpot{e.row, e.caret}
	}
	if typed, only := e.inserted(); only && !m.replaying {
		m.textRepeat = textAct{keys: e.cmd, typed: typed}
	}
	// Typing that changed nothing leaves nothing for u to take back.
	if n := len(e.past); n > 0 && slices.Equal(e.past[n-1].buf, e.buf) {
		e.past = e.past[:n-1]
	}
	e.normal, e.inside, e.how, e.cmd, e.vertical = true, false, "", nil, false
	if !e.body || e.caret > lineStart(e.buf, e.caret) {
		e.caret--
	}
	e.rest()
}

// textKeys spells keys as if they had been pressed, for the dot key.
func textKeys(s string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, r := range s {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return keys
}

// textFilter leaves the row and narrows the pane to the word under the
// caret, as if it had been typed after /: a sigil whole, else the word.
func (m *Model) textFilter(e *editor) int {
	if e.side {
		m.msg = keysIn("a project's name filters nothing here: `Enter`, then `/` filters its rows")
		return textMoved
	}
	from, to, ok := textObject(e, "W", true)
	if !ok || isBlank(e.buf[min(e.caret, len(e.buf)-1)]) {
		m.msg = "no word under the caret to filter by"
		return textMoved
	}
	word := string(e.buf[from:to])
	if parseCond(word, m.today()).kind == 't' {
		from, to, _ = textObject(e, "w", true)
		word = string(e.buf[from:to])
	}
	row := e.row
	if !m.finishEdit() {
		return textLeft
	}
	if m.at.query == "" {
		m.at.here = row
	}
	m.at.query = word
	m.find, m.findHere = word, m.at.here
	m.remember(askFilter, word)
	m.refilter()
	m.cursor, m.top = 0, 0
	m.clearSelection()
	m.rebuild()
	m.seek(row)
	m.land()
	return textLeft
}

// textKey handles a key while the caret is inside a row.
func (m *Model) textKey(msg tea.KeyPressMsg) {
	e := m.edit
	e.cmd = append(e.cmd, msg)
	switch m.textStep(e, msg) {
	case textPending:
		return
	case textChanged:
		e.rest()
		m.textRepeat = textAct{keys: e.cmd}
	case textTyping, textLeft:
		// Typing keeps the keys: what is typed completes the change.
		e.pend, e.count, e.opCount = "", 0, 0
		return
	}
	e.cmd, e.pend, e.count, e.opCount = nil, "", 0, 0
}

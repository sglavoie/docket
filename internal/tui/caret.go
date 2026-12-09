package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Inside a row the caret sits on a character and the keys are a grammar over
// its text: motions, the operators d c y that take a motion or a text object,
// and a few acts on characters. It is the same open edit as typing, so
// whatever is done there, and typed after it, is one undo step.

// snapshot is a line as it stood before a change, for u inside the row.
type snapshot struct {
	buf   []rune
	caret int
}

// textAct is the last change made inside a row, for the dot key there: the
// keys that made it and, when they opened typing, what was typed.
type textAct struct {
	keys  []tea.KeyPressMsg
	typed string
}

// charFind is the last f, F, t or T, for ; and ,.
type charFind struct {
	key string
	ch  rune
}

// What a key did to the command being built.
const (
	textPending = iota // more keys are needed
	textMoved          // finished, and the line is as it was
	textChanged        // finished, and the line changed
	textTyping         // finished by opening typing at the caret
	textLeft           // the row was left
)

// wordClass sorts a character for the word motions: blank, word or other.
// A big word, as W B E read it, is anything not blank.
func wordClass(r rune, big bool) int {
	switch {
	case isBlank(r):
		return 0
	case big || unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return 1
	}
	return 2
}

// wordNext is where the next word starts after pos, or the end of the line.
func wordNext(buf []rune, pos int, big bool) int {
	i := max(pos, 0)
	if pos >= 0 && i < len(buf) {
		for c := wordClass(buf[i], big); c != 0 && i < len(buf) && wordClass(buf[i], big) == c; {
			i++
		}
	}
	for i < len(buf) && isBlank(buf[i]) {
		i++
	}
	return i
}

// wordPrev is where the word before pos starts.
func wordPrev(buf []rune, pos int, big bool) int {
	i := min(pos, len(buf)) - 1
	for i >= 0 && isBlank(buf[i]) {
		i--
	}
	if i < 0 {
		return 0
	}
	for c := wordClass(buf[i], big); i > 0 && wordClass(buf[i-1], big) == c; {
		i--
	}
	return i
}

// wordEnd is the last character of the first word ending after pos.
func wordEnd(buf []rune, pos int, big bool) int {
	i := pos + 1
	for i < len(buf) && isBlank(buf[i]) {
		i++
	}
	if i >= len(buf) {
		return max(len(buf)-1, 0)
	}
	for c := wordClass(buf[i], big); i+1 < len(buf) && wordClass(buf[i+1], big) == c; {
		i++
	}
	return i
}

// wordEndBack is the last character of the word before the one at pos, as
// Vim's ge reads it.
func wordEndBack(buf []rune, pos int, big bool) int {
	i := min(pos, len(buf)-1)
	if i < 0 {
		return 0
	}
	if c := wordClass(buf[i], big); c != 0 {
		for i >= 0 && wordClass(buf[i], big) == c {
			i--
		}
	}
	for i >= 0 && isBlank(buf[i]) {
		i--
	}
	return max(i, 0)
}

// bracketMatch is the bracket that pairs with the first one at or after at,
// before end, as Vim's % finds it; ok is false when there is none.
func bracketMatch(buf []rune, at, end int) (int, bool) {
	pairs := map[rune]rune{'(': ')', '[': ']', '{': '}', ')': '(', ']': '[', '}': '{'}
	i := at
	for i < end && pairs[buf[i]] == 0 {
		i++
	}
	if i >= end {
		return at, false
	}
	open, shut := buf[i], pairs[buf[i]]
	step := 1
	if strings.ContainsRune(")]}", open) {
		step = -1
	}
	for j, depth := i+step, 0; j >= 0 && j < len(buf); j += step {
		switch buf[j] {
		case open:
			depth++
		case shut:
			if depth == 0 {
				return j, true
			}
			depth--
		}
	}
	return at, false
}

// isCaseOp names the operators that change case inside a row: gu, gU and
// g~, held pending by their second key.
func isCaseOp(op string) bool { return op == "u" || op == "U" || op == "~" }

// recase changes the case of a span: u lowers it, U raises it, ~ switches it.
func (e *editor) recase(op string, from, to int) {
	for i := from; i < to && i < len(e.buf); i++ {
		r := e.buf[i]
		switch {
		case op == "u" || (op == "~" && unicode.IsUpper(r)):
			e.buf[i] = unicode.ToLower(r)
		default:
			e.buf[i] = unicode.ToUpper(r)
		}
	}
}

// bump adds by to the number at or after the caret, as Vim's Ctrl+A and
// Ctrl+X. A minus is its sign only where it starts a word, so the parts of
// 2026-11-09 count as three numbers; leading zeros keep their width.
func (e *editor) bump(by int) bool {
	buf, end := e.buf, len(e.buf)
	if e.body {
		end = lineEnd(buf, e.caret)
	}
	digit := func(i int) bool { return i >= 0 && i < len(buf) && buf[i] >= '0' && buf[i] <= '9' }
	i := e.caret
	if digit(i) {
		for digit(i - 1) {
			i--
		}
	} else {
		for i < end && !digit(i) {
			i++
		}
		if i >= end {
			return false
		}
	}
	j := i
	for digit(j) {
		j++
	}
	digits := string(buf[i:j])
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return false
	}
	start := i
	if i > 0 && buf[i-1] == '-' && (i == 1 || wordClass(buf[i-2], false) != 1) {
		start, n = i-1, -n
	}
	n += int64(by)
	text := strconv.FormatInt(max(n, -n), 10)
	if len(digits) > 1 && digits[0] == '0' && len(text) < len(digits) {
		text = strings.Repeat("0", len(digits)-len(text)) + text
	}
	if n < 0 {
		text = "-" + text
	}
	e.keep()
	e.buf = append(append(slices.Clone(buf[:start]), []rune(text)...), buf[j:]...)
	e.caret = start + len([]rune(text)) - 1
	return true
}

// enterText steps into the cursor row's text with a word motion, as if the
// caret had been waiting before the text, or after it for b.
func (m *Model) enterText(id, k string, count int) {
	m.editRow(id)
	e := m.edit
	e.normal = true
	big := k == "W" || k == "B" || k == "E"
	pos := -1
	if k == "b" || k == "B" {
		pos = len(e.buf)
	}
	for range max(count, 1) {
		switch k {
		case "w", "W":
			pos = wordNext(e.buf, pos, big)
		case "b", "B":
			pos = wordPrev(e.buf, pos, big)
		default:
			pos = wordEnd(e.buf, pos, big)
		}
	}
	e.caret = max(0, min(pos, len(e.buf)-1))
}

// findMarks are the words, phrases and tags n looks for: those of the filter
// on screen, else of the one last kept or dropped.
func (m *Model) findMarks() []cond {
	q, here := m.at.query, m.at.here
	if q == "" {
		q, here = m.find, m.findHere
	}
	return m.query(q, here, m.today()).marks()
}

// rowLine is a row's line as stepping into it shows it.
func (m *Model) rowLine(id string) []rune {
	row := m.tree.Row(id)
	return []rune(sigil.Format(sigil.FromFields(row.Fields), m.defaultsToNotes(row.Parent), m.today()))
}

// textHits is where in a line the marks are found, in order: the start of
// each place a looked-for word or phrase stands, ignoring case, and of each
// tag the filter names.
func textHits(buf []rune, marks []cond) []int {
	lower := make([]rune, len(buf))
	for i, r := range buf {
		lower[i] = unicode.ToLower(r)
	}
	var hits []int
	for _, c := range marks {
		want := []rune(c.value)
		if c.kind == '#' {
			want = []rune("#" + c.value)
		}
		if c.kind == 'c' {
			want = []rune("##" + c.value)
		}
		for i := 0; len(want) > 0 && i+len(want) <= len(lower); i++ {
			if !slices.Equal(lower[i:i+len(want)], want) {
				continue
			}
			if c.kind == '#' || c.kind == 'c' {
				// A tag is a whole word, with or without a value.
				end := i + len(want)
				if (i > 0 && lower[i-1] != ' ') || (end < len(lower) && lower[end] != ' ' && lower[end] != '=') {
					continue
				}
			}
			hits = append(hits, i)
		}
	}
	slices.Sort(hits)
	return slices.Compact(hits)
}

// hitFrom is the first hit after the caret, or the last one before it.
func hitFrom(hits []int, caret int, forward bool) (int, bool) {
	if forward {
		for _, h := range hits {
			if h > caret {
				return h, true
			}
		}
		return 0, false
	}
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i] < caret {
			return hits[i], true
		}
	}
	return 0, false
}

// textMove keeps the row the caret is in and puts the caret inside another
// shown row. Each row is its own undo step.
func (m *Model) textMove(target string) bool {
	if !m.finishEdit() {
		return false
	}
	m.seek(target)
	if m.current() != target {
		return false
	}
	m.editRow(target)
	m.edit.normal = true
	m.edit.caret = 0
	return true
}

// matchRow is the nearest shown row from the cursor's, in a direction, that
// the filter matches and that holds what it looks for in its line.
func (m *Model) matchRow(marks []cond, forward, self bool) (string, []int) {
	hit := m.finder()
	if hit == nil {
		return "", nil
	}
	step, i := 1, m.cursor
	if !forward {
		step = -1
	}
	if !self {
		i += step
	}
	for ; i >= 0 && i < len(m.vis); i += step {
		if id := m.vis[i].id; hit(id) {
			if hits := textHits(m.rowLine(id), marks); len(hits) > 0 {
				return id, hits
			}
		}
	}
	return "", nil
}

// noMarks says why n has no text to land on.
func (m *Model) noMarks() string {
	if m.at.query == "" && m.find == "" {
		return keysIn("nothing to find: keep a filter with `/` and `Enter` first")
	}
	return keysIn("the filter names no word or tag to land on: `w` steps into the text")
}

// enterMatch steps into a row's text with the caret on what the filter
// found: in the cursor's row, else in the next shown row that holds it.
func (m *Model) enterMatch(forward bool) {
	marks := m.findMarks()
	if len(marks) == 0 {
		m.msg = m.noMarks()
		return
	}
	id, hits := m.matchRow(marks, forward, true)
	if id == "" {
		m.msg = "no match further on"
		return
	}
	if id != m.current() {
		m.seek(id)
		m.land()
	}
	m.editRow(id)
	m.edit.normal = true
	m.edit.caret = hits[0]
	if !forward {
		m.edit.caret = hits[len(hits)-1]
	}
}

// textSeek moves the caret to the next or previous place the filter's words
// stand, going on into the next shown row that holds one.
func (m *Model) textSeek(e *editor, forward bool, n int) int {
	marks := m.findMarks()
	if len(marks) == 0 {
		m.msg = m.noMarks()
		return textMoved
	}
	for range n {
		cur := m.edit
		if at, ok := hitFrom(textHits(cur.buf, marks), cur.caret, forward); ok {
			cur.caret = at
			continue
		}
		id, hits := "", []int(nil)
		if !cur.sel && !cur.side && !cur.body {
			id, hits = m.matchRow(marks, forward, false)
		}
		if id == "" {
			m.msg = "no match further on"
			break
		}
		if !m.textMove(id) {
			return textLeft
		}
		m.land()
		m.edit.caret = hits[0]
		if !forward {
			m.edit.caret = hits[len(hits)-1]
		}
	}
	if m.edit != e {
		return textLeft
	}
	return textMoved
}

// textCount is the pending count inside the row: the one before an operator
// times the one before its motion.
func (e *editor) textCount() int {
	if e.opCount == 0 && e.count == 0 {
		return 0
	}
	a, b := max(e.opCount, 1), max(e.count, 1)
	if a > 1<<20/b {
		return 1 << 20
	}
	return a * b
}

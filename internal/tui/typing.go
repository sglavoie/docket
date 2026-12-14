package tui

import (
	"slices"
	"sort"
	"strings"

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
			offers = append(slices.Clone(offers), "next", "today", "first", "ready", "project", "missed", "pinned", "blocked", "keystone", "loop", "borrowed", "near", "unlocked", "unchecked", "dodged")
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

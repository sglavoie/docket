// Package sigil is the typed form of a row: the line a person edits, and the
// fields it stands for. Fields are the truth; a line is parsed into them when
// an edit ends and rendered from them when one begins.
package sigil

import (
	"strings"
	"time"
	"unicode"
)

// Field names a Line maps to.
const (
	FieldText    = "text"
	FieldState   = "state"
	FieldFlag    = "flag"
	FieldPin     = "pin" // drawn before its unpinned siblings
	FieldDue     = "due"
	FieldTags    = "tags"
	FieldChanged = "changed" // when the state last changed, unix milliseconds
	FieldToday   = "today"   // the day the row was picked for Today
	FieldStart   = "start"   // not before this day
	FieldRepeat  = "repeat"  // the interval a closed row comes back after
	FieldColor   = "color"   // a project's colour: a name or #rrggbb
	FieldContext = "context" // where the work is done, one name: home, office
)

// States. The empty state is a note or a heading.
const (
	Open     = "open"
	Doing    = "doing"
	Waiting  = "waiting"
	Done     = "done"
	Canceled = "canceled"
	Parked   = "parked" // not now: kept, and out of every list
)

// Line is a row's typed content.
type Line struct {
	Text    string
	State   string
	Flag    bool
	Pin     bool
	Due     string // YYYY-MM-DD, a hard deadline
	Start   string // YYYY-MM-DD, not before this day
	Every   string // a count and a unit, as in 2w: the row repeats
	Color   string // a colour name, or #rrggbb in small letters
	Context string // one name, in small letters, as a tag without a value
	Tags    []string
}

// Later reports work that is not to be started yet.
func (l Line) Later(today time.Time) bool {
	return l.Start > civil(today).Format(isoDay) && !l.Closed()
}

// FollowsUp reports a follow-up: a waiting row that repeats, with a start
// day and no deadline. Its start day steps on by the interval while it
// waits, bringing it back to mind until what it waits for comes, and closing
// it closes it for good.
func (l Line) FollowsUp() bool {
	return l.State == Waiting && l.Every != "" && l.Start != "" && l.Due == ""
}

// StartOn is the start day as it stands today. A follow-up's start, once
// reached, steps on by its interval, so it is the first such day not before
// today; every other row's start is the day it names. Nothing is written as
// the days pass: the stored start stays the first.
func (l Line) StartOn(today time.Time) string {
	day := civil(today).Format(isoDay)
	if !l.FollowsUp() || l.Start >= day {
		return l.Start
	}
	return NextDate(l.Start, l.Every, civil(today).AddDate(0, 0, -1))
}

// Closed reports a state that needs nothing further.
func (l Line) Closed() bool { return l.State == Done || l.State == Canceled }

// DefaultState is the state a row has when its line names none. A place that
// defaults to notes (top-level), or text ending in a colon, makes a note;
// every other row is an open task.
func DefaultState(notes bool, text string) string {
	if notes || strings.HasSuffix(text, ":") {
		return ""
	}
	return Open
}

// StateNames are the words a $ sigil accepts, in the order they are offered.
var StateNames = []string{Open, Doing, Waiting, Done, Canceled, Parked, "note"}

var stateAliases = map[string]string{"todo": Open, "wait": Waiting, "cancelled": Canceled}

// ParseState accepts a state name, an alias, or an unambiguous prefix.
func ParseState(s string) (string, bool) {
	s = strings.ToLower(s)
	if s == "" {
		return "", false
	}
	found, n := "", 0
	if a, ok := stateAliases[s]; ok {
		found, n = a, 1
	} else {
		for _, name := range StateNames {
			if strings.HasPrefix(name, s) {
				found, n = name, n+1
			}
		}
	}
	if n != 1 {
		return "", false
	}
	if found == "note" {
		found = ""
	}
	return found, true
}

// ParseTag accepts a word starting with a letter, so #123 stays prose. A tag
// may carry a value after an equals sign, as in est=2h: the name is stored
// lowercase and the value as typed.
func ParseTag(s string) (string, bool) {
	name, value, valued := strings.Cut(s, "=")
	for i, r := range name {
		switch {
		case unicode.IsLetter(r):
		case i > 0 && (unicode.IsDigit(r) || r == '-' || r == '_'):
		default:
			return "", false
		}
	}
	if name == "" || (valued && value == "") {
		return "", false
	}
	if valued {
		return strings.ToLower(name) + "=" + value, true
	}
	return strings.ToLower(name), true
}

// ParseContext accepts a context: a tag's name, with no value.
func ParseContext(s string) (string, bool) {
	name, ok := ParseTag(s)
	if !ok || strings.Contains(name, "=") {
		return "", false
	}
	return name, true
}

// TagName is a tag without its value.
func TagName(tag string) string {
	name, _, _ := strings.Cut(tag, "=")
	return name
}

// TagValue is the value a tag carries, or nothing.
func TagValue(tag string) string {
	_, value, _ := strings.Cut(tag, "=")
	return value
}

// PutTag adds a tag to a list. A name is held once: a tag already there
// under the same name is replaced where it sits, so its value changes.
func PutTag(tags []string, tag string) []string {
	for i, have := range tags {
		if TagName(have) == TagName(tag) {
			tags[i] = tag
			return tags
		}
	}
	return append(tags, tag)
}

// IsSigil reports a word the row grammar reads as a sigil.
func IsSigil(w string, today time.Time) bool {
	if w == "!" || w == "^" {
		return true
	}
	if len(w) < 2 {
		return false
	}
	ok := false
	switch w[0] {
	case '#':
		if rest, ctx := strings.CutPrefix(w, "##"); ctx {
			_, ok = ParseContext(rest)
			break
		}
		_, ok = ParseTag(w[1:])
	case '*':
		_, ok = ParseRepeat(w[1:])
	case '@':
		if rest, start := strings.CutPrefix(w, "@@"); start {
			_, ok = ParseDate(rest, today)
			break
		}
		_, ok = ParseDate(w[1:], today)
	case '$':
		_, ok = ParseState(w[1:])
	case '~':
		_, ok = ParseColor(w[1:])
	}
	return ok
}

// NoteMark is the word that, leading a line, makes the row a note.
const NoteMark = "//"

// Parse reads a typed line. A sigil is a whole word; one the grammar cannot
// read stays in the text. A line led by NoteMark is a note. Before a
// recognized sigil, or a leading NoteMark, a run of backslashes keeps the
// token literal and loses exactly one backslash.
func Parse(s string, notes bool, today time.Time) Line {
	var l Line
	var words []string
	state, named := "", false
	for i, w := range strings.Fields(s) {
		if i == 0 && w == NoteMark {
			state, named = "", true
			continue
		}
		if len(words) == 0 && strings.HasPrefix(w, `\`) && strings.TrimLeft(w, `\`) == NoteMark {
			words = append(words, w[1:])
			continue
		}
		if strings.HasPrefix(w, `\`) && IsSigil(strings.TrimLeft(w, `\`), today) {
			words = append(words, w[1:])
			continue
		}
		if !IsSigil(w, today) {
			words = append(words, w)
			continue
		}
		switch w[0] {
		case '!':
			l.Flag = true
		case '^':
			l.Pin = true
		case '#':
			if rest, ctx := strings.CutPrefix(w, "##"); ctx {
				l.Context, _ = ParseContext(rest)
				break
			}
			tag, _ := ParseTag(w[1:])
			l.Tags = PutTag(l.Tags, tag)
		case '*':
			l.Every, _ = ParseRepeat(w[1:])
		case '@':
			if rest, start := strings.CutPrefix(w, "@@"); start {
				l.Start, _ = ParseDate(rest, today)
			} else {
				l.Due, _ = ParseDate(w[1:], today)
			}
		case '$':
			state, _ = ParseState(w[1:])
			named = true
		case '~':
			l.Color, _ = ParseColor(w[1:])
		}
	}
	l.Text = strings.Join(words, " ")
	l.State = DefaultState(notes, l.Text)
	if named {
		l.State = state
	}
	return l
}

// Format renders the line Parse reads back to the same value. The state is
// spelled only where it differs from the row's default, a note by leading
// the line with NoteMark.
func Format(l Line, notes bool, today time.Time) string {
	var words []string
	for i, w := range strings.Fields(l.Text) {
		if IsSigil(strings.TrimLeft(w, `\`), today) || i == 0 && strings.TrimLeft(w, `\`) == NoteMark {
			w = `\` + w
		}
		words = append(words, w)
	}
	if l.Flag {
		words = append(words, "!")
	}
	if l.Pin {
		words = append(words, "^")
	}
	if l.Due != "" {
		words = append(words, "@"+l.Due)
	}
	if l.Start != "" {
		words = append(words, "@@"+l.Start)
	}
	if l.Every != "" {
		words = append(words, "*"+l.Every)
	}
	for _, tag := range l.Tags {
		words = append(words, "#"+tag)
	}
	if l.Context != "" {
		words = append(words, "##"+l.Context)
	}
	if l.Color != "" {
		words = append(words, "~"+l.Color)
	}
	if l.State != DefaultState(notes, l.Text) {
		if l.State == "" {
			words = append([]string{NoteMark}, words...)
		} else {
			words = append(words, "$"+l.State)
		}
	}
	return strings.Join(words, " ")
}

// FromFields reads a row's stored fields.
func FromFields(f map[string]string) Line {
	return Line{
		Text:    f[FieldText],
		State:   f[FieldState],
		Flag:    f[FieldFlag] != "",
		Pin:     f[FieldPin] != "",
		Due:     f[FieldDue],
		Start:   f[FieldStart],
		Every:   f[FieldRepeat],
		Color:   f[FieldColor],
		Context: f[FieldContext],
		Tags:    strings.Fields(f[FieldTags]),
	}
}

// Fields is the stored form, with the empty string for every unset field.
func (l Line) Fields() map[string]string {
	flag, pin := "", ""
	if l.Flag {
		flag = "1"
	}
	if l.Pin {
		pin = "1"
	}
	return map[string]string{
		FieldText:    l.Text,
		FieldState:   l.State,
		FieldFlag:    flag,
		FieldPin:     pin,
		FieldDue:     l.Due,
		FieldStart:   l.Start,
		FieldRepeat:  l.Every,
		FieldColor:   l.Color,
		FieldContext: l.Context,
		FieldTags:    strings.Join(l.Tags, " "),
	}
}

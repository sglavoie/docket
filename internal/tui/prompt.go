package tui

import (
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
)

// recalls reports a prompt whose Up and Down bring back lines kept on it
// before. The pickers walk their matches with those keys instead.
func recalls(kind string) bool {
	return kind == askFilter || kind == askStamp || kind == askCommand
}

// remember keeps a line a prompt was given, newest last and once only. It is
// this machine's, like the folds, and outlasts the session.
func (m *Model) remember(kind, line string) {
	line = strings.TrimSpace(line)
	if line == "" || m.replaying {
		return
	}
	lines := slices.DeleteFunc(m.past[kind], func(l string) bool { return l == line })
	lines = append(lines, line)
	if n := len(lines); n > promptDepth {
		lines = lines[n-promptDepth:]
	}
	m.past[kind] = lines
	if b, err := json.Marshal(m.past); err == nil {
		_ = m.backend.SetMeta(metaPrompts, string(b))
	}
}

// recall steps a prompt through the lines kept on it that begin with what
// was typed: older with Up, newer with Down, and back to the typed line.
func (m *Model) recall(a *prompt, older bool) {
	if a.recalled == 0 {
		a.draft = string(a.ed.buf)
	}
	var lines []string // newest first
	for _, l := range slices.Backward(m.past[a.kind]) {
		if strings.HasPrefix(l, a.draft) && l != a.draft {
			lines = append(lines, l)
		}
	}
	at := a.recalled - 1
	if older {
		at = a.recalled + 1
	}
	if at < 0 || at > len(lines) {
		return
	}
	a.recalled = at
	line := a.draft
	if at > 0 {
		line = lines[at-1]
	}
	a.ed = editor{buf: []rune(line), caret: len([]rune(line))}
}

// walkCommands completes the name on the command line: Tab and its aliases
// write the next command the typed letters could become, the others the one
// before, and past either end the line as it was typed. A name only one
// command answers is finished at once. It reports false once the name is
// done, where the same keys recall and edit as on any line.
func (m *Model) walkCommands(a *prompt, k string) bool {
	by := 0
	switch k {
	case "tab", "down", "ctrl+n":
		by = 1
	case "shift+tab", "up", "ctrl+p":
		by = -1
	default:
		a.menu, a.menuArg = nil, false
		return false
	}
	typed := string(a.ed.buf)
	if a.choice > 0 {
		typed = a.draft
	}
	t := strings.TrimLeft(typed, " ")
	if len(t) > len(commandName(t)) {
		if m.walkArgument(a, typed, by, k != "up" && k != "down") {
			return true
		}
		a.menu, a.menuArg = nil, false
		return false
	}
	uses, _ := commandMatches(typed)
	n := len(uses)
	if n == 0 {
		return true
	}
	line := commandFill(uses[0])
	if n > 1 {
		if a.choice == 0 {
			a.draft = typed
		}
		a.menu, a.menuAt, a.menuArg = uses, len(typed)-len(t), false
		a.choice = (a.choice + by + n + 1) % (n + 1)
		line = a.draft
		if a.choice > 0 {
			line = commandFill(uses[a.choice-1])
		}
	}
	a.ed = editor{buf: []rune(line), caret: len([]rune(line))}
	return true
}

// walkArgument completes what a command takes, as walkCommands completes
// its name: after `context `, the contexts in use, most used first, that
// begin with what is typed. Tab and its Ctrl aliases start a walk; Up and
// Down only carry on one already begun, so on a line not being completed
// they recall as on any line.
func (m *Model) walkArgument(a *prompt, typed string, by int, starts bool) bool {
	from, names, ok := m.argumentOffers(typed)
	if !ok || !starts && !a.menuArg {
		return false
	}
	n := len(names)
	if n == 0 {
		return true
	}
	head := typed[:from]
	line := head + names[0]
	if n > 1 {
		if a.choice == 0 {
			a.draft = typed
		}
		a.menu, a.menuAt, a.menuArg = names, len([]rune(head)), true
		a.choice = (a.choice + by + n + 1) % (n + 1)
		line = a.draft
		if a.choice > 0 {
			line = head + names[a.choice-1]
		}
	}
	a.ed = editor{buf: []rune(line), caret: len([]rune(line))}
	return true
}

// argumentOffers is where the word a command takes begins on line, and
// the names it could become: for `context`, the contexts in use, most
// used first, that begin with the typed word, read with or without its
// `##` and in any case. It reports false for a line whose command takes
// no name that can be offered, or that has gone past the word.
func (m *Model) argumentOffers(line string) (from int, names []string, ok bool) {
	t := strings.TrimLeft(line, " ")
	name := commandName(t)
	rest, spaced := strings.CutPrefix(t[len(name):], " ")
	if name != "context" || !spaced || strings.Contains(rest, " ") {
		return 0, nil, false
	}
	word := strings.ToLower(strings.TrimPrefix(rest, "##"))
	for _, c := range m.contexts {
		if strings.HasPrefix(c, word) {
			names = append(names, c)
		}
	}
	return len(line) - len(rest), names, true
}

// commandFill is what completing a command writes: its name, and the space
// or slash that what it takes is typed after.
func commandFill(use string) string {
	name := commandName(use)
	if len(use) > len(name) {
		if use[len(name)] == '/' {
			return name + "/"
		}
		return name + " "
	}
	return name
}

// prompt is the bottom line while it is asking for something. Its label
// names which of its acts it is doing.
type prompt struct {
	kind   string
	ed     editor
	rows   []string // the rows a move or a stamp lands on
	choice int      // which match a picker takes
	// A recalling prompt: how far back among its kept lines it stands, zero
	// being the line as typed, which draft holds meanwhile.
	recalled int
	draft    string
	// The command completions being walked and where their names begin.
	menu    []string
	menuAt  int
	menuArg bool // the menu holds what a command takes, not command names
}

const (
	askCapture = "capture" // a line for the Inbox
	askJump    = "jump"    // a project or list to go to
	askFilters = "filters" // a saved or built-in filter to open
	askMove    = "move"    // a project, Inbox or heading to move rows into
	askLink    = "link"    // a row for rows to point at
	askFilter  = "filter"  // a query narrowing the pane, live
	askStamp   = "stamp"   // sigils to set on rows
	askResume  = "resume"  // the note of where a row's work was left off
	askCheck   = "check"   // the note of what to verify before a row is delivered
	askCommand = "command"
)

var askLabels = map[string]string{
	askCapture: "Inbox › ",
	askJump:    "Go to › ",
	askFilters: "Filters › ",
	askMove:    "Move to › ",
	askLink:    "Link to › ",
	askFilter:  "Filter › ",
	askStamp:   "Stamp › ",
	askResume:  "Left off › ",
	askCheck:   "Check › ",
	askCommand: ": ",
}

func (m *Model) askKey(msg tea.KeyPressMsg) {
	a := m.ask
	k := msg.String()
	if m.walkValues(&a.ed, a.kind, k) {
		a.recalled = 0
		if a.kind != askFilter {
			return
		}
		k = "" // the filter reads the completed line below
	} else if m.complete(&a.ed, a.kind, k) {
		k = "" // the line changed; a filter reads it again below
	}
	if a.kind == askCommand && m.walkCommands(a, k) {
		return
	}
	text := strings.TrimSpace(string(a.ed.buf))

	if a.kind == askFilter {
		// The pane follows the query as it is typed. Enter keeps it and
		// returns to the rows; Esc drops it.
		switch k {
		case "enter":
			m.ask = nil
			if text != "" {
				m.find, m.findHere = text, m.at.here
				m.remember(askFilter, text)
			}
		case "esc":
			m.ask = nil
			m.at.query = ""
		case "tab", "shift+tab":
			// Tab only completes; with nothing to complete it does nothing.
		case "ctrl+t":
			m.at.flat = !m.at.flat
		case "":
			m.at.query = text
		case "up", "ctrl+p", "down", "ctrl+n":
			m.recall(a, k == "up" || k == "ctrl+p")
			m.at.query = strings.TrimSpace(string(a.ed.buf))
		default:
			a.ed.key(msg)
			a.recalled = 0
			m.at.query = strings.TrimSpace(string(a.ed.buf))
		}
		m.refilter()
		// The cursor goes to what was found, not to a row kept above it.
		m.cursor, m.top = m.firstMatch(), 0
		// A selection made before the rows changed could act on rows no
		// longer on screen.
		m.clearSelection()
		if k == "enter" && len(m.at.matched) > 0 {
			// The count leaves with the line, so keeping it says what is
			// held and the two keys that are new while it is.
			m.msg = matchCount(len(m.at.matched)) + keysIn(" kept · `Esc` drops the filter")
			if len(m.at.matched) > 1 {
				m.msg = matchCount(len(m.at.matched)) + keysIn(" kept · `n` `N` step through them · `Esc` drops the filter")
			}
		}
		return
	}

	switch k {
	case "":
	case "esc":
		m.ask = nil
		if a.kind == askCapture {
			m.capture(text)
		}
	case "enter":
		switch a.kind {
		case askCapture:
			// The line stays open for the next thought; a blank one closes it.
			m.capture(text)
			a.ed = editor{}
			if text == "" {
				m.ask = nil
			}
		case askStamp:
			if m.applyStamp(a.rows, string(a.ed.buf)) {
				m.ask = nil
			}
		case askResume:
			m.ask = nil
			m.writeResume(a.rows[0], text)
		case askCheck:
			m.ask = nil
			m.writeCheck(a.rows[0], text)
		case askCommand:
			m.ask = nil
			m.remember(askCommand, text)
			m.command(text)
		default:
			hits := m.offers(a, text)
			if len(hits) == 0 {
				m.msg = "nothing matches " + text
				if _, why := m.rowLink(text); why != "" && a.kind == askJump {
					m.msg = why
				}
				return
			}
			hit := hits[min(a.choice, len(hits)-1)]
			m.ask = nil
			if a.kind == askJump || a.kind == askFilters {
				m.jump(hit)
				return
			}
			switch {
			case a.kind == askLink:
				m.linkTo(a.rows, hit)
			case hit.kind == kindHere:
				m.moveHere(a.rows)
			default:
				m.moveTo(a.rows, hit)
			}
		}
	case "tab", "shift+tab":
		// A picker's Tab walks its matches, as its arrows do.
		if picker(a.kind) {
			n := len(m.offers(a, text))
			if k == "tab" {
				a.choice++
			} else {
				a.choice--
			}
			a.choice = max(0, min(a.choice, n-1))
		} else {
			a.ed.key(msg)
			a.choice, a.recalled = 0, 0
		}
	case "down", "ctrl+n", "up", "ctrl+p":
		// A picker's arrows walk its matches.
		if picker(a.kind) {
			n := len(m.offers(a, text))
			if k == "down" || k == "ctrl+n" {
				a.choice++
			} else {
				a.choice--
			}
			a.choice = max(0, min(a.choice, n-1))
		} else if recalls(a.kind) {
			m.recall(a, k == "up" || k == "ctrl+p")
		}
	default:
		a.ed.key(msg)
		a.choice, a.recalled = 0, 0
	}
}

// applyStamp reports whether the line was readable, so an unreadable prompt
// stays open. Only a successfully applied change replaces the remembered act.
func (m *Model) applyStamp(rows []string, line string) bool {
	c, bad := parseStamp(line, m.today())
	if bad != "" {
		m.msg = unreadStamp(bad)
		return false
	}
	var ops []outline.Op
	for _, id := range rows {
		if m.live(id) {
			ops = append(ops, m.stampOps(id, c)...)
		}
	}
	cur := m.current()
	if len(ops) > 0 && m.do(ops...) {
		// A pin moves the row, and the cursor goes with it.
		m.rebuild()
		m.seek(cur)
		m.repeat = repeatAct{line: line}
		m.remember(askStamp, line)
	} else if len(ops) == 0 && len(c.shift) > 0 && len(c.set)+len(c.add)+len(c.strip) == 0 {
		m.msg = keysIn("no day to move: `++` and `--` count from the day a row already has")
	}
	return true
}

func (m *Model) moveTo(rows []string, to entry) {
	dest := to.rowID()
	if !m.live(dest) {
		m.msg = "destination is no longer live: " + to.label
		return
	}
	var live []string
	for _, id := range rows {
		if m.live(id) {
			live = append(live, id)
		}
	}
	// Each row is placed after the one before it.
	ops := m.appendOps(live, dest)
	if len(ops) > 0 && m.do(ops...) {
		m.msg = "moved to " + to.label
		m.repeat = repeatAct{to: to}
	}
}

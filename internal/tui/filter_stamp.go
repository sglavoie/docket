package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// parseStamp reads a line of sigils. It returns the first word it cannot
// read, in which case nothing is applied.
func parseStamp(line string, today time.Time) (change, string) {
	c := change{set: map[string]string{}, shift: map[string]shift{}}
	for _, w := range strings.Fields(line) {
		neg := len(w) > 1 && w[0] == '-'
		body := strings.TrimPrefix(w, "-")
		ok := false
		// @++1w and @--3d move the day the row has, not one counted from today.
		field, rest := sigil.FieldDue, strings.TrimPrefix(body, "@")
		if strings.HasPrefix(body, "@@") {
			field, rest = sigil.FieldStart, body[2:]
		}
		if n, unit, moves := sigil.ParseShift(rest); moves && !neg && rest != body {
			c.shift[field] = shift{n, unit}
			delete(c.set, field)
			continue
		}
		switch {
		case body == "!":
			c.set[sigil.FieldFlag], ok = "1", true
			if neg {
				c.set[sigil.FieldFlag] = ""
			}
		case body == "^":
			c.set[sigil.FieldPin], ok = "1", true
			if neg {
				c.set[sigil.FieldPin] = ""
			}
		case body == "@" && neg:
			c.set[sigil.FieldDue], ok = "", true
		case body == "@@" && neg:
			c.set[sigil.FieldStart], ok = "", true
		case body == "*" && neg:
			c.set[sigil.FieldRepeat], ok = "", true
		case body == "~" && neg:
			c.set[sigil.FieldColor], ok = "", true
		case body == "##" && neg:
			c.set[sigil.FieldContext], ok = "", true
		case len(body) < 2:
		case strings.HasPrefix(body, "##"):
			var name string
			if name, ok = sigil.ParseContext(body[2:]); ok && neg {
				c.unctx = append(c.unctx, name)
			} else if ok {
				c.set[sigil.FieldContext] = name
			}
		case body[0] == '#':
			var tag string
			if tag, ok = sigil.ParseTag(body[1:]); ok && neg {
				c.strip = append(c.strip, tag)
			} else if ok {
				c.add = append(c.add, tag)
			}
		case strings.HasPrefix(body, "@@") && !neg:
			c.set[sigil.FieldStart], ok = sigil.ParseDate(body[2:], today)
		case body[0] == '@' && !neg:
			c.set[sigil.FieldDue], ok = sigil.ParseDate(body[1:], today)
		case body[0] == '*' && !neg:
			c.set[sigil.FieldRepeat], ok = sigil.ParseRepeat(body[1:])
		case body[0] == '~' && !neg:
			c.set[sigil.FieldColor], ok = sigil.ParseColor(body[1:])
		case body[0] == '$' && !neg:
			c.set[sigil.FieldState], ok = sigil.ParseState(body[1:])
		}
		if !ok {
			return change{}, w
		}
	}
	return c, ""
}

// stampOps is the change applied to one row.
func (m *Model) stampOps(id string, c change) []outline.Op {
	want := map[string]string{}
	for k, v := range c.set {
		want[k] = v
	}
	// A row with no such day has nothing to move and is left as it is.
	for field, by := range c.shift {
		if day := m.tree.Row(id).Fields[field]; day != "" {
			want[field] = sigil.ShiftDate(day, by.n, by.unit)
		}
	}
	// -##name takes the context off only the rows that have that one.
	if ctx := m.tree.Row(id).Fields[sigil.FieldContext]; slices.Contains(c.unctx, ctx) {
		if _, set := want[sigil.FieldContext]; !set {
			want[sigil.FieldContext] = ""
		}
	}
	if len(c.add)+len(c.strip) > 0 {
		var tags []string
		// -#name takes the tag off whatever its value; -#name=value only
		// that one.
		for _, tag := range strings.Fields(m.tree.Row(id).Fields[sigil.FieldTags]) {
			if !slices.Contains(c.strip, tag) && !slices.Contains(c.strip, sigil.TagName(tag)) {
				tags = append(tags, tag)
			}
		}
		for _, tag := range c.add {
			tags = sigil.PutTag(tags, tag)
		}
		want[sigil.FieldTags] = strings.Join(tags, " ")
	}
	return m.setFields(id, want)
}

// shownRange returns the inclusive visible range, in screen order, leaving
// out the dimmed ancestors of contextual filter matches. It never walks the tree.
func (m *Model) shownRange(first, last int) []string {
	if first > last {
		first, last = last, first
	}
	var ids []string
	for i := max(first, 0); i <= last && i < len(m.vis); i++ {
		id := m.vis[i].id
		if m.at.query == "" || m.at.matched[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// A sweep owns only the span it adds; earlier picks survive shrinking it.
func (m *Model) startSweep() {
	if m.current() == "" {
		return
	}
	m.sweep = m.current()
	m.sweepBase = maps.Clone(m.picked)
	m.updateSweep()
}

func (m *Model) endSweep() {
	m.sweep, m.sweepBase = "", nil
}

func (m *Model) clearSelection() {
	if len(m.picked) > 0 {
		m.lastPicked = m.picked
	}
	m.endSweep()
	m.picked = map[string]bool{}
}

func (m *Model) updateSweep() {
	if m.sweep == "" {
		return
	}
	for i, row := range m.vis {
		if row.id == m.sweep {
			m.picked = maps.Clone(m.sweepBase)
			for _, id := range m.shownRange(i, m.cursor) {
				m.picked[id] = true
			}
			return
		}
	}
	// A refresh can remove the anchor while the sweep is live.
	m.endSweep()
}

// countedRows takes matches from the cursor down without changing selection.
// A zero count preserves the ordinary cursor/selection targeting rules.
func (m *Model) countedRows(count int) []string {
	if count == 0 {
		return m.acting()
	}
	last, taken := m.cursor-1, 0
	for last+1 < len(m.vis) && taken < count {
		last++
		if m.at.query == "" || m.at.matched[m.vis[last].id] {
			taken++
		}
	}
	if taken == 0 {
		return nil
	}
	return m.shownRange(m.cursor, last)
}

// acting is the rows an act lands on: the selection, else the cursor's row.
func (m *Model) acting() []string {
	if len(m.picked) == 0 {
		if cur := m.current(); cur != "" {
			return []string{cur}
		}
		return nil
	}
	var out []string
	for _, v := range m.vis {
		if m.picked[v.id] {
			out = append(out, v.id)
		}
	}
	// Selected rows a fold now hides still count.
	var hidden []string
	for id := range m.picked {
		if !slices.Contains(out, id) {
			hidden = append(hidden, id)
		}
	}
	slices.Sort(hidden)
	return append(out, hidden...)
}

// pick puts every acting row in Today or a focus list, or takes them all
// out when all are picked. A pick carried from an earlier span is a pick: it
// is kept as it is when others join it, and the same key takes it out.
func (m *Model) pick(ids []string, list string) {
	field, day := pickField(list), m.pickDay(list)
	all := true
	for _, id := range ids {
		all = all && m.pickedIn(list, m.tree.Row(id))
	}
	if all {
		m.toggle(ids, field, "")
		return
	}
	var fresh []string
	for _, id := range ids {
		if !m.pickedIn(list, m.tree.Row(id)) {
			fresh = append(fresh, id)
			if m.at.list == list {
				// Picked again in its list, a row joins the span's own rows.
				delete(m.at.carried, id)
			}
		}
	}
	if list != kindToday {
		m.toggle(fresh, field, day)
		return
	}
	before, picks := m.todayMinutes(), m.picksLeft()
	m.toggle(fresh, field, day)
	m.sayDodged(fresh)
	if !m.sayFullDay(before) {
		m.sayManyPicks(picks)
	}
}

// toggle sets a field on every acting row, or clears it when all hold it.
func (m *Model) toggle(ids []string, field, value string) {
	all := true
	for _, id := range ids {
		all = all && m.tree.Row(id).Fields[field] == value
	}
	if all {
		value = ""
	}
	var last string
	if field == sigil.FieldToday && value != "" {
		m.scan()
		for _, id := range m.lists[kindToday] {
			last = max(last, m.tree.Row(id).Fields[fieldTodayPos])
		}
	}
	var ops []outline.Op
	for _, id := range ids {
		if m.tree.Row(id).Fields[field] != value {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: field, Value: value})
			if field == sigil.FieldToday && value != "" {
				last = outline.Between(last, "")
				ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldTodayPos, Value: last})
			}
		}
	}
	if len(ops) > 0 {
		m.do(ops...)
	}
}

// export writes the whole outline as indented lines in the row grammar, so
// the data is never only inside the database.
func (m *Model) export(path string) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			m.msg = err.Error()
			return
		}
		path = filepath.Join(home, "docket-"+m.today().Format("2006-01-02")+".txt")
	} else if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, rest)
		}
	}
	text, n := m.writeRows(m.tree.Children(""))
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		m.msg = err.Error()
		return
	}
	m.msg = "exported " + rowCount(n) + " to " + path
}

// writeRows is the shared copy/export writer. Each root starts at depth zero;
// folds and closed-row visibility do not affect the live subtree.
func (m *Model) writeRows(roots []string) (string, int) {
	var b strings.Builder
	n, today := 0, m.today()
	var walk func(string, int)
	walk = func(id string, depth int) {
		if id == filtersID || !m.live(id) {
			return
		}
		row := m.tree.Row(id)
		text := sigil.Format(sigil.FromFields(row.Fields), m.defaultsToNotes(row.Parent), today)
		if text == "" {
			text = sigil.NoteMark
			if state := row.Fields[sigil.FieldState]; state != "" {
				text = "$" + state
			}
		}
		if pastePrefix(text) {
			text = `\` + text
		}
		b.WriteString(strings.Repeat("\t", depth) + text + "\n")
		if body := row.Fields[fieldBody]; body != "" {
			// The body follows its row, one tab deeper, each line after >.
			for _, line := range strings.Split(body, "\n") {
				b.WriteString(strings.Repeat("\t", depth+1) + strings.TrimRight("> "+line, " ") + "\n")
			}
		}
		n++
		for _, child := range m.tree.Children(id) {
			walk(child, depth+1)
		}
	}
	for _, id := range roots {
		walk(id, 0)
	}
	return b.String(), n
}

// savedFilter is a query kept under a name, with the place it was made in.
// It is stored as a row under a hidden top-level row, so it is undone,
// backed up and synced like everything else.
type savedFilter struct {
	ID, Name, Root, Query string
	Flat                  bool
	Builtin               bool `json:"-"` // one of builtins, kept in no row
}

// builtins are the filters every outline has, for the passes a day and a
// week ask for: what is being done, with the steps still open under it,
// what could be picked for Today, what is slipping, what has stalled, what
// was picked day after day and never started, what
// is held up by other work, what is held up in a loop of links, what is
// due soon, what is still to do, newest
// first, what is small enough to start on cold, and what was done, by day. They are not rows, so
// they
// cannot be forgotten; a filter saved under one of their names is used in
// its place, and forgetting that brings the built-in one back.
var builtins = []savedFilter{
	{Name: "now", Query: "$doing | ^$doing $open", Builtin: true},
	{Name: "suggest", Query: "( $keystone | $doing | @week | $next ) -$today", Flat: true, Builtin: true},
	{Name: "slipping", Query: "$missed | @overdue", Flat: true, Builtin: true},
	{Name: "stuck", Query: "$doing -~7d | $waiting -~2w", Flat: true, Builtin: true},
	{Name: "dodged", Query: "$dodged", Flat: true, Builtin: true},
	{Name: "blocked", Query: "$blocked", Flat: true, Builtin: true},
	{Name: "keystone", Query: "$keystone", Flat: true, Builtin: true},
	{Name: "loops", Query: "$loop", Flat: true, Builtin: true},
	{Name: kindUnlocked, Query: "$unlocked", Flat: true, Builtin: true},
	{Name: "deliveries", Query: "$near", Flat: true, Builtin: true},
	{Name: "recent", Query: "$open|doing|waiting ~", Flat: true, Builtin: true},
	{Name: "small", Query: "$open ( #est<15m | #quick ) -@@later", Flat: true, Builtin: true},
	{Name: "logbook", Query: "$done ~", Flat: true, Builtin: true},
}

const (
	fieldQuery = "query"
	fieldFlat  = "flat"
	fieldRoot  = "root"
)

// keepFilter saves the pane's filter under a name, or forgets a saved one.
func (m *Model) keepFilter(save bool, name string) {
	id := ""
	for _, f := range m.filters {
		if f.Name == name {
			id = f.ID
		}
	}
	var ops []outline.Op
	set := func(field, value string) {
		ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: field, Value: value})
	}
	switch {
	case name == "":
		m.msg = keysIn("name it: `save name`, or `forget name`")
		return
	case save && (m.at.query == "" || m.at.list != ""):
		m.msg = keysIn("filter an outline first (`/`), then save it")
		return
	case !save && id == "" && slices.ContainsFunc(builtins, func(f savedFilter) bool { return f.Name == name }):
		m.msg = "/" + name + " is built in: " + keyName(":save "+name) + " over it puts your own in its place"
		return
	case !save && id == "":
		m.msg = "no saved filter is called " + name
		return
	case !save:
		set(outline.FieldDeleted, "1")
	default:
		if id == "" {
			id = m.newID()
			ops = append(ops, outline.Op{Kind: outline.Insert, Row: id, Parent: filtersID, Pos: m.tree.PosLast(filtersID, false)})
			set(sigil.FieldText, name)
		}
		flat := ""
		if m.at.flat {
			flat = "1"
		}
		set(fieldQuery, m.at.query)
		set(fieldFlat, flat)
		set(fieldRoot, m.at.root)
	}
	switch {
	case !m.do(ops...):
	case save:
		m.msg = "saved: /" + name + keysIn(" is in the sidebar, and `F` opens it by name")
	default:
		m.msg = "forgot /" + name
	}
}

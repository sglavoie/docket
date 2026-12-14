package tui

import (
	"cmp"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (m *Model) holdsAny(r *outline.Row, l sigil.Line, t term, today time.Time) bool {
	for _, c := range t.any {
		if m.holds(r, l, c, today) {
			return true
		}
	}
	return false
}

// holds reads one row against one reading of a term. The next actions and
// the day's picks are as the last scan found them.
func (m *Model) holds(r *outline.Row, l sigil.Line, c cond, today time.Time) bool {
	switch c.kind {
	case 't':
		if strings.Contains(strings.ToLower(l.Text), c.value) {
			return true
		}
		body := r.Fields[fieldBody]
		return !c.line && body != "" && strings.Contains(strings.ToLower(body), c.value)
	case '!':
		return l.Flag
	case '#':
		// A bare name holds whatever value the tag carries.
		return len(l.Tags) > 0 && (c.value == "" || slices.ContainsFunc(l.Tags, func(tag string) bool {
			return tag == c.value || sigil.TagName(tag) == c.value
		}))
	case 'c':
		return l.Context != "" && (c.value == "" || l.Context == c.value)
	case 'l', 'g':
		for _, tag := range l.Tags {
			if v := sigil.TagValue(tag); v != "" && sigil.TagName(tag) == c.value {
				order := compareValues(v, c.arg)
				return (c.kind == 'l' && order <= 0) || (c.kind == 'g' && order >= 0)
			}
		}
		return false
	case '$':
		return l.State == c.value
	case 'S':
		return l.State != ""
	case '^':
		return l.Pin
	case 'n':
		return m.next[r.ID]
	case 'f':
		return m.first[r.ID]
	case 'R':
		return m.ready[r.ID]
	case 'F':
		// Ready, and its own estimate, whole even when doing, read at the
		// user's pace, within the length.
		limit, _ := estimateMinutes(c.value)
		est, ok := estimateOf(l)
		at, _ := m.atYourPace(est)
		return m.ready[r.ID] && ok && at <= limit
	case 'T':
		return m.inToday[r.ID]
	case 'M':
		return m.missed[r.ID]
	case 'D':
		return m.dodgedDays(r, l) > 0
	case 'B':
		return m.blocked(r, l)
	case 'K':
		return m.behind(r.ID) > 0
	case 'L':
		return m.looped[r.ID]
	case 'O':
		_, ok := m.borrowed[r.ID]
		return ok
	case 'N':
		// A near delivery, by its own deadline or a borrowed one, out of
		// parked work: the scan's own list.
		return slices.Contains(m.near, r.ID)
	case 'A':
		return m.unlocked[r.ID] != ""
	case 'U':
		// A delivery with nothing written to check before it goes.
		return delivery(l) && r.Fields[fieldCheck] == ""
	case 'P':
		// A project is a top-level row: neither the Inbox nor the row
		// that holds the saved filters is one.
		return r.Parent == "" && r.ID != inboxID && r.ID != filtersID
	case '@':
		_, days := sigil.DueLabel(l.Due, today)
		switch c.value {
		case "":
			return l.Due != ""
		case "overdue":
			return l.Due != "" && days < 0 && !l.Closed()
		case "week":
			return l.Due != "" && days <= dueSoonDays && !l.Closed()
		}
		return l.Due == c.value
	case '<':
		return l.Due != "" && l.Due <= c.value && !l.Closed()
	case '>':
		return l.Due != "" && l.Due >= c.value && !l.Closed()
	case 's':
		switch c.value {
		case "":
			return l.Start != ""
		case "later":
			return l.Later(today)
		}
		return l.StartOn(today) == c.value
	case '*':
		return l.Every != "" && (c.value == "" || l.Every == c.value)
	case '&':
		to := r.Fields[fieldLink]
		return to != "" && (c.value == "" || c.rows[to])
	case '~':
		// When the state last changed, or for a row that never had one, when
		// it was made.
		at := r.Created
		if n, err := strconv.ParseInt(r.Fields[sigil.FieldChanged], 10, 64); err == nil {
			at = n
		}
		return time.UnixMilli(at).In(today.Location()).Format("2006-01-02") >= c.value
	case 'e':
		// When a field of the row was last written; a move is not an edit.
		return time.UnixMilli(r.Edited).In(today.Location()).Format("2006-01-02") >= c.value
	}
	return false
}

// blocked reports whether a row is a task still to do whose link points at
// a task that is not finished: the work it waits on is still open.
func (m *Model) blocked(r *outline.Row, l sigil.Line) bool {
	if l.State == "" || l.Closed() || l.State == sigil.Parked {
		return false
	}
	to := r.Fields[fieldLink]
	if to == "" || !m.live(to) {
		return false
	}
	t := sigil.FromFields(m.tree.Row(to).Fields)
	return t.State != "" && !t.Closed()
}

// compareValues orders two tag values: as numbers when both are, else as
// text ignoring case.
func compareValues(a, b string) int {
	x, errA := strconv.ParseFloat(a, 64)
	y, errB := strconv.ParseFloat(b, 64)
	if errA == nil && errB == nil {
		return cmp.Compare(x, y)
	}
	// A value with a unit is a length of time, as #est reads it, so 5m is
	// less than 15m and 3 is three hours.
	if timed(a) || timed(b) {
		if x, ok := estimateMinutes(a); ok {
			if y, ok := estimateMinutes(b); ok {
				return cmp.Compare(x, y)
			}
		}
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// timed is whether a value ends in a unit of time: m, h or d.
func timed(v string) bool {
	return v != "" && strings.ContainsRune("mhd", rune(v[len(v)-1]))
}

// underSets answers a query's below terms for every row at once: for each
// row, which of them some row under it holds. It is one walk of the outline,
// made only when the query has such a term.
func (m *Model) underSets(terms []term, today time.Time) map[string]uint64 {
	if !slices.ContainsFunc(terms, func(t term) bool { return t.below }) {
		return nil
	}
	under := map[string]uint64{}
	var walk func(id string) uint64
	walk = func(id string) uint64 {
		var below uint64
		for _, kid := range m.tree.Children(id) {
			below |= walk(kid)
		}
		if id == "" {
			return 0
		}
		if below != 0 {
			under[id] = below
		}
		r := m.tree.Row(id)
		l := sigil.FromFields(r.Fields)
		for i, t := range terms {
			if t.below && m.holdsAny(r, l, t, today) {
				below |= 1 << min(i, 63)
			}
		}
		return below
	}
	walk("")
	return under
}

// refilter reads the place's query against its rows. In an outline a match
// keeps its ancestors, so it is read where it lives; flat drops them.
func (m *Model) refilter() {
	m.at.hits, m.at.matched = nil, map[string]bool{}
	if m.at.foldsFor != m.at.query {
		m.at.folds, m.at.foldsFor = nil, ""
	}
	today := m.today()
	q := m.query(m.at.query, m.at.here, today)
	terms := q.terms
	m.at.marks = q.marks()
	m.at.since, m.at.byDay = 0, false
	if asks(terms, "~") {
		m.at.since = '~'
	} else if asks(terms, "e") {
		m.at.since = 'e'
	}
	if len(terms) == 0 {
		return
	}
	m.scan() // computed filter words read the scan's answers
	// Each slot records the first matching ancestor's walk level. Restore
	// slots at that level on return, so siblings never inherit one another.
	above := make([]int, len(terms))
	under := m.underSets(terms, today)
	hasAbove := slices.ContainsFunc(terms, func(t term) bool { return t.above })
	include := func(id string, level int) {
		if !hasAbove || id == "" {
			return
		}
		r := m.tree.Row(id)
		l := sigil.FromFields(r.Fields)
		for i, t := range terms {
			if t.above && above[i] == 0 && m.holdsAny(r, l, t, today) {
				above[i] = level
			}
		}
	}
	parents := func(id string) {
		if hasAbove {
			for id != "" {
				include(id, 1)
				id = m.tree.Row(id).Parent
			}
		}
	}
	if m.at.list != "" {
		for _, id := range m.at.rows {
			if !m.live(id) {
				continue
			}
			clear(above)
			parents(m.tree.Row(id).Parent)
			if m.matches(m.tree.Row(id), q, today, above, under) {
				m.at.hits = append(m.at.hits, visRow{id, 0})
				m.at.matched[id] = true
			}
		}
		return
	}
	if m.at.root != "" {
		parents(m.tree.Row(m.at.root).Parent)
	}
	var walk func(parent string, depth, level int) bool
	walk = func(parent string, depth, level int) bool {
		include(parent, level)
		any := false
		for _, id := range m.tree.Children(parent) {
			if hiddenTop(id) {
				continue
			}
			at := len(m.at.hits)
			ok := m.matches(m.tree.Row(id), q, today, above, under)
			if ok {
				m.at.matched[id] = true
			}
			if m.at.flat {
				if ok {
					m.at.hits = append(m.at.hits, visRow{id, 0})
				}
				any = walk(id, 0, level+1) || ok || any
				continue
			}
			m.at.hits = append(m.at.hits, visRow{id, depth})
			below := walk(id, depth+1, level+1)
			if !ok && !below {
				m.at.hits = m.at.hits[:at]
			}
			any = any || ok || below
		}
		for i := range above {
			if above[i] == level {
				above[i] = 0
			}
		}
		return any
	}
	walk(m.at.root, 0, 2)
	if m.at.flat && m.at.since != 0 && !byDeadline(terms) {
		m.at.byDay = true
		// Newest change first, ties in the order found.
		slices.SortStableFunc(m.at.hits, func(a, b visRow) int {
			return cmp.Compare(m.sinceAt(b.id), m.sinceAt(a.id))
		})
	}
	if m.at.flat && byDeadline(terms) {
		// Soonest first, by the deadline a row borrows when that is
		// earlier, ties and rows with no deadline in outline order.
		slices.SortStableFunc(m.at.hits, func(a, b visRow) int {
			da, db := m.dueOf(a.id), m.dueOf(b.id)
			switch {
			case da == db:
				return 0
			case da == "":
				return 1
			case db == "":
				return -1
			}
			return strings.Compare(da, db)
		})
	}
	if m.at.flat && byKeystone(terms) {
		// Most work behind first, the rest after in the order found.
		slices.SortStableFunc(m.at.hits, func(a, b visRow) int {
			return cmp.Compare(m.behind(b.id), m.behind(a.id))
		})
	}
	if m.at.flat {
		// Done and canceled rows go last, each part keeping its order. The
		// order is read with the query, so a row closed here stays put.
		slices.SortStableFunc(m.at.hits, func(a, b visRow) int {
			return cmp.Compare(m.closed(a.id), m.closed(b.id))
		})
	}
}

// sinceAt is when a row last changed in the sense the held filter asks
// about: its state for ~, anything about it for ~~.
func (m *Model) sinceAt(id string) int64 {
	if m.at.since == 'e' {
		return m.tree.Row(id).Edited
	}
	return m.changedAt(id)
}

// closed ranks a row for a flat list: 1 when done or canceled, else 0.
func (m *Model) closed(id string) int {
	if sigil.FromFields(m.tree.Row(id).Fields).Closed() {
		return 1
	}
	return 0
}

// byDeadline reports whether a query asks about deadlines, so a flat list of
// its matches reads soonest first.
func byDeadline(terms []term) bool { return asks(terms, "@<>ON") }

// asks reports whether a query has a term of one of these kinds that the
// row itself must hold.
func asks(terms []term, kinds string) bool {
	for _, t := range terms {
		if t.neg || t.above || t.below || t.parent || t.child {
			continue
		}
		for _, c := range t.any {
			if strings.IndexByte(kinds, c.kind) >= 0 {
				return true
			}
		}
	}
	return false
}

// change is what a stamp asks of each row it lands on.
type change struct {
	set        map[string]string
	add, strip []string         // tags
	unctx      []string         // contexts -##name takes off; -## takes any
	shift      map[string]shift // days moved on from where each row has them
}

// shift is how far a stamp moves a day a row already has.
type shift struct {
	n    int
	unit byte
}

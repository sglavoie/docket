package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"slices"
	"sort"
	"strings"
)

// visit reads a row and the rows under it. stat is the project they are in,
// nil in the Inbox, and touch the newest change seen in it.
func (s *scanning) visit(id string, stat *entry, touch *int64, hidden bool, path string) taskTotals {
	s.outlineOrder[id] = len(s.outlineOrder)
	r := s.tree.Row(id)
	l := sigil.FromFields(r.Fields)
	path = s.name(r, l, path)
	*touch = max(*touch, r.Modified)
	s.countState(r, l)
	if stat != nil {
		s.readPace(r, l, hidden || l.State == sigil.Parked)
	}
	for _, tag := range l.Tags {
		s.tagged[tag]++
	}
	if l.Context != "" {
		s.contexted[l.Context]++
	}
	s.readPick(r, l)
	if to := r.Fields[fieldLink]; to != "" {
		s.pointers[to] = append(s.pointers[to], id)
	}
	// Parked work, and everything under it, is out of every computed
	// list. Today is a pick, so it is the one list that still shows it.
	hidden = hidden || l.State == sigil.Parked
	if !hidden {
		s.readDue(id, l)
		if todo(l) {
			s.doable[id] = true
		}
		if to := r.Fields[fieldLink]; to != "" && todo(l) {
			s.waits[to] = append(s.waits[to], id)
		}
		s.readWork(r, l, stat)
		if stat != nil {
			s.readStat(l, stat)
		}
	}
	totals := rowTotals{own: countTask(l)}
	for _, kid := range s.tree.Children(id) {
		totals.under.add(s.visit(kid, stat, touch, hidden, path))
	}
	s.totals[id] = totals
	all := totals.under
	all.add(totals.own)
	return all
}

// name offers a row to the pickers and returns the path of the rows under it.
func (s *scanning) name(r *outline.Row, l sigil.Line, path string) string {
	label := strings.TrimSuffix(l.Text, ":")
	if r.Parent == "" {
		return label
	}
	if strings.HasSuffix(l.Text, ":") {
		s.headings = append(s.headings, entry{kind: kindHeading, id: r.ID, label: path + " › " + label})
	} else if l.Text != "" {
		s.rowNames = append(s.rowNames, entry{kind: kindRow, id: r.ID, label: l.Text, hint: path})
	}
	return path + " › " + label
}

// countState counts what is done, by day, and what is being done.
func (s *scanning) countState(r *outline.Row, l sigil.Line) {
	switch l.State {
	case sigil.Done:
		on := s.dayOf(s.changedAt(r.ID))
		if i, ok := s.weekDay[on]; ok && s.project != "" && r.ID != s.project {
			w := s.projectWeek[s.project]
			w[i]++
			s.projectWeek[s.project] = w
		}
		if on == s.day {
			s.doneToday++
		} else if s.before[on] {
			s.doneOn[on]++
		}
	case sigil.Doing:
		s.doing++
		s.doingRow = r.ID
		if r.Fields[fieldResume] == "" {
			s.bare = append(s.bare, r.ID)
		}
	}
}

// readPick lists a row in Today, which holds what was picked, and what was
// set to start today, and in the week's and the month's focus.
func (s *scanning) readPick(r *outline.Row, l sigil.Line) {
	for _, list := range focusLists {
		if isPicked(r.Fields, l, pickField(list), s.focusDay[list]) {
			s.listed[list] = append(s.listed[list], r.ID)
		}
	}
	if !isPicked(r.Fields, l, sigil.FieldToday, s.day) && (l.StartOn(s.asOf) != s.day || l.State == "") {
		return
	}
	s.listed[kindToday] = append(s.listed[kindToday], r.ID)
	if !l.Closed() {
		s.picks++
	}
	if l.State == sigil.Waiting {
		s.waitPicks++
	}
	if carried(r.Fields, l, sigil.FieldToday, s.day) {
		s.missed[r.ID] = true
	}
}

// readDue counts what is overdue and the deliveries of each day.
func (s *scanning) readDue(id string, l sigil.Line) {
	if l.State != "" && !l.Closed() && l.Due != "" && l.Due < s.day {
		s.overdue++
	}
	if !delivery(l) {
		return
	}
	// A delivery is a task still to do with a deadline; near, it is
	// one of the demands the day has to order.
	if l.Due <= s.nearDay {
		s.near = append(s.near, id)
	}
	s.dueOn[l.Due]++
}

// readWork lists what is waiting, stale, ready and unlocked.
func (s *scanning) readWork(r *outline.Row, l sigil.Line, stat *entry) {
	switch l.State {
	case sigil.Waiting:
		s.listed[kindWaiting] = append(s.listed[kindWaiting], r.ID)
		return
	case sigil.Open, sigil.Doing:
	default:
		return
	}
	// Work not due to start yet has not been neglected.
	if s.millis-r.Modified > staleAfter.Milliseconds() && !l.Later(s.asOf) {
		s.listed[kindStale] = append(s.listed[kindStale], r.ID)
	}
	if l.Text == "" || l.Start > s.day || s.blocked(r, l) {
		return
	}
	s.ready[r.ID] = true
	if stat != nil {
		stat.ready++
	}
	if l.State == sigil.Open {
		if completion := s.unacknowledgedCompletion(r); completion != "" {
			s.unlocked[r.ID] = completion
			s.listed[kindUnlocked] = append(s.listed[kindUnlocked], r.ID)
		}
	}
	// A project's next action is its first row, in outline order, that can
	// be worked on now: so the order of its rows is its priority.
	if stat != nil && !s.nextFound {
		s.next[r.ID], s.nextFound = true, true
	}
	if !s.firstFound[r.Parent] {
		s.first[r.ID], s.firstFound[r.Parent] = true, true
	}
}

// readStat adds a task to what its project's entry says.
func (s *scanning) readStat(l sigil.Line, stat *entry) {
	if l.State != sigil.Open && l.State != sigil.Doing && l.State != sigil.Waiting {
		return
	}
	stat.idle = false
	stat.open++
	if l.Due == "" {
		return
	}
	if _, days := sigil.DueLabel(l.Due, s.asOf); days < 0 {
		stat.due = 2
	} else if days <= dueSoonDays {
		stat.due = max(stat.due, 1)
	}
}

// sortLists puts each computed list in the order it is read in.
func (s *scanning) sortLists() {
	today, waiting := s.listed[kindToday], s.listed[kindWaiting]
	unlocked, stale := s.listed[kindUnlocked], s.listed[kindStale]
	s.sortPicks(kindToday, today, s.missed, s.closedOf(today))
	for _, list := range focusLists {
		rows := s.listed[list]
		s.sortPicks(list, rows, s.carriedIn(list, rows), s.closedOf(rows))
	}
	// The soonest delivery leads, by its own deadline or the one it
	// borrows, ties in outline order.
	sort.SliceStable(s.near, func(i, j int) bool {
		if a, b := s.dueOf(s.near[i]), s.dueOf(s.near[j]); a != b {
			return a < b
		}
		return s.outlineOrder[s.near[i]] < s.outlineOrder[s.near[j]]
	})
	// Longest waiting and longest untouched first: the top is what to chase.
	sort.SliceStable(waiting, func(i, j int) bool {
		return s.changedAt(waiting[i]) < s.changedAt(waiting[j])
	})
	sort.SliceStable(unlocked, func(i, j int) bool {
		return s.unlockTime(unlocked[i]) > s.unlockTime(unlocked[j])
	})
	sort.SliceStable(stale, func(i, j int) bool {
		return s.tree.Row(stale[i]).Modified < s.tree.Row(stale[j]).Modified
	})
}

// countPicks notes what is in Today, and the picks with no size.
func (s *scanning) countPicks() {
	today := s.listed[kindToday]
	s.inToday = make(map[string]bool, len(today))
	for _, id := range today {
		s.inToday[id] = true
		// A pick with no estimate and no step under it has no defined size.
		l := sigil.FromFields(s.tree.Row(id).Fields)
		if _, sized := estimateOf(l); !sized && todo(l) && !s.taskUnder(id) {
			s.unsized++
		}
	}
}

// listReview lists every active project, those with work left first, each
// group the longest untouched first.
func (s *scanning) listReview(projects []entry) {
	s.stats = map[string]entry{}
	review := slices.Clone(projects)
	sort.SliceStable(review, func(i, j int) bool {
		if review[i].idle != review[j].idle {
			return !review[i].idle
		}
		return review[i].age > review[j].age
	})
	for _, p := range review {
		s.stats[p.id] = p
		s.listed[kindReview] = append(s.listed[kindReview], p.id)
	}
}

// listFilters reads the saved filters, then the built-in ones, each unless
// one is saved under its name.
func (s *scanning) listFilters() {
	s.filters = s.filters[:0]
	for _, id := range s.tree.Children(filtersID) {
		f := s.tree.Row(id).Fields
		s.filters = append(s.filters, savedFilter{ID: id, Name: f[sigil.FieldText], Root: f[fieldRoot], Query: f[fieldQuery], Flat: f[fieldFlat] != ""})
	}
	for _, b := range builtins {
		if !slices.ContainsFunc(s.filters, func(f savedFilter) bool { return f.Name == b.Name }) {
			s.filters = append(s.filters, b)
		}
	}
}

// cueLists are the lists that are places only while they hold a row: empty,
// they are in neither the sidebar nor Go to.
var cueLists = []entry{
	{kind: kindWeek, label: "This week"},
	{kind: kindMonth, label: "This month"},
	{kind: kindWaiting, label: "Waiting"},
	{kind: kindUnlocked, label: "Unlocked"},
	{kind: kindStale, label: "Stale"},
}

// entries are the sidebar's destinations, in order.
func (s *scanning) entries(projects []entry) []entry {
	// The Inbox counts what is left to file or finish, so it empties as the
	// header's count does.
	inbox := 0
	for _, id := range s.tree.Children(inboxID) {
		if !sigil.FromFields(s.tree.Row(id).Fields).Closed() {
			inbox++
		}
	}
	side := []entry{
		{kind: kindInbox, label: "Inbox", count: inbox},
		{kind: kindToday, label: "Today", count: s.picks, done: s.picks == 0 && len(s.listed[kindToday]) > 0},
	}
	for _, e := range cueLists {
		rows := s.listed[e.kind]
		if len(rows) == 0 {
			continue
		}
		e.count = len(rows)
		if focusList(e.kind) {
			// A focus is the user's to finish, so it counts down as Today does.
			e.count -= len(s.closedOf(rows))
			e.done = e.count == 0
		}
		side = append(side, e)
	}
	// The saved filters follow the lists, in the order they were saved.
	for _, f := range s.filters {
		// The built-in ones are reached with F: saved under its own name,
		// one becomes the user's and takes a place here.
		if !f.Builtin {
			side = append(side, entry{kind: kindFilter, id: f.Name, label: "/" + f.Name})
		}
	}
	return append(append(side, entry{kind: kindProjects, label: "Projects"}), projects...)
}

// open shows a sidebar destination in the outline pane.
func (m *Model) open(e entry) {
	here, slipping := m.current(), false
	m.leave()
	m.sel = e
	m.zoom = nil
	m.clearSelection()
	m.cursor, m.top = 0, 0
	switch e.kind {
	case kindInbox:
		m.at = place{root: inboxID}
	case kindProjects:
		m.at = place{}
	case kindProject:
		m.at = place{root: e.id}
	case kindHeading:
		// A heading opens inside its project, so Esc backs out to it.
		m.at = place{root: e.id}
		if top := m.projectOf(e.id); top != nil {
			m.zoom = []place{{root: top.ID}}
			m.sel = entry{kind: kindProject, id: top.ID}
			if top.ID == inboxID {
				m.sel = entry{kind: kindInbox}
			}
		}
	case kindRow:
		// Any other row is shown among its siblings, inside its project.
		r := m.tree.Row(e.id)
		m.at = place{root: r.Parent}
		m.sel = entry{kind: kindProjects}
		if top := m.projectOf(e.id); top != nil && r.Parent != "" {
			if top.ID != r.Parent {
				m.zoom = []place{{root: top.ID}}
			}
			m.sel = entry{kind: kindProject, id: top.ID}
			if top.ID == inboxID {
				m.sel = entry{kind: kindInbox}
			}
		}
		if m.hiddenRow(e.id) {
			m.at.kept = map[string]bool{e.id: true}
		}
	case kindFilter:
		m.at = place{}
		for _, f := range m.filters {
			if f.Name == e.id {
				m.at = place{query: f.Query, flat: f.Flat, here: here}
				if m.live(f.Root) {
					m.at.root = f.Root
				}
			}
		}
		m.refilter()
		slipping = m.builtin(e.id) && e.id == "slipping"
	case kindUnlocked:
		m.sel.id = ""
		m.at = place{list: kindUnlocked}
		if e.id != "" {
			m.at.query, m.at.here = "&.", e.id
		}
	default:
		m.at = place{list: e.kind, rows: slices.Clone(m.lists[e.kind])}
		m.holdPicks()
	}
	m.arrive()
	if e.kind == kindRow {
		m.seek(e.id)
	}
	if slipping && len(m.vis) > 0 && !failing(m.msg) {
		m.msg = keysIn(slippingHint)
	}
}

// closedOf names the rows that are done or canceled, which a list draws
// after the rest.
func (m *Model) closedOf(rows []string) map[string]bool {
	closed := map[string]bool{}
	for _, id := range rows {
		if r := m.tree.Row(id); r != nil && sigil.FromFields(r.Fields).Closed() {
			closed[id] = true
		}
	}
	return closed
}

// isPicked reports whether a row is in a list by the pick its field holds:
// picked for the span that began on day, or for an earlier one and still to
// do, since a pick left undone stays until it is closed or unpicked.
func isPicked(fields map[string]string, l sigil.Line, field, day string) bool {
	return fields[field] == day || carried(fields, l, field, day)
}

// carried reports a pick from an earlier span that is still to do.
func carried(fields map[string]string, l sigil.Line, field, day string) bool {
	pick := fields[field]
	return pick != "" && pick < day &&
		(l.State == sigil.Open || l.State == sigil.Doing || l.State == sigil.Waiting)
}

// sortPicks puts the span's own rows first and the picks carried from an
// earlier one after them. Within each, the closed rows in sunk come last;
// then, in Today, placed rows come first, with outline order for unplaced
// rows and equal keys (which independent picks on two machines can
// produce). Which rows are carried or sunk is read when the list is opened,
// so a row unpicked or closed there keeps its place until it is opened again.
func (m *Model) sortPicks(list string, rows []string, carried, sunk map[string]bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := m.tree.Row(rows[i]), m.tree.Row(rows[j])
		if a == nil || b == nil {
			return a != nil
		}
		if carried[a.ID] != carried[b.ID] {
			return !carried[a.ID]
		}
		if sunk[a.ID] != sunk[b.ID] {
			return !sunk[a.ID]
		}
		ap, bp := a.Fields[fieldTodayPos], b.Fields[fieldTodayPos]
		if ap == bp || list != kindToday {
			return m.outlineOrder[a.ID] < m.outlineOrder[b.ID]
		}
		return ap != "" && (bp == "" || ap < bp)
	})
}

// nextTodayAfter reads the held order from the cursor, wrapping once. A
// retained row that has been unpicked, or work that cannot start, is skipped.
func (m *Model) nextTodayAfter(id string) string {
	rows := m.at.rows
	start := slices.Index(rows, id) + 1
	for _, part := range [][]string{rows[start:], rows[:start]} {
		for _, id := range part {
			if (m.at.query == "" || m.at.matched[id]) && m.readyPick(id) {
				return id
			}
		}
	}
	return ""
}

func (m *Model) readyPick(id string) bool {
	return m.inToday[id] && m.ready[id] && m.tree.Row(id).Fields[sigil.FieldState] == sigil.Open && !m.elsewhere(id)
}

package tui

import (
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"maps"
	"slices"
	"strconv"
	"time"
)

// The Inbox is an ordinary row with a fixed identity, so every machine agrees
// on it. Its position sorts before any key Between can mint, which keeps it
// first among the top-level rows, where it is never drawn.
const (
	inboxID       = "inbox"
	filtersID     = "filters" // holds the saved filters, one row each
	fixedPos      = "0"
	fieldTodayPos = "todaypos"
	fieldResume   = "resume" // where the row's work was left off, written with R
	fieldCheck    = "check"  // what to verify before the row is delivered, written with C
)

// hiddenTop reports a top-level row that is never drawn among the projects.
func hiddenTop(id string) bool { return id == inboxID || id == filtersID }

const (
	kindInbox    = "inbox"
	kindToday    = "today"
	kindWeek     = "week"  // the rows in focus this week
	kindMonth    = "month" // and this month
	kindWaiting  = "waiting"
	kindUnlocked = "unlocked"
	kindStale    = "stale"
	kindProjects = "projects"
	kindProject  = "project"
	kindHeading  = "heading"
	kindReview   = "review" // active projects, longest untouched first
	kindFilter   = "filter" // a saved filter
	kindHere     = "here"   // a move's destination: where o would open a row
	kindRow      = "row"    // any other row, shown where it lives
	kindNone     = "none"   // a link's destination: no row, which takes the link off
	fieldLink    = "link"   // the row this one points at
	trailDepth   = 100      // how many places Ctrl+O can go back through
)

const (
	staleAfter   = 14 * 24 * time.Hour
	dueSoonDays  = 7
	sidebarCols  = 24
	sidebarFrom  = 72 // the terminal width from which the sidebar is always drawn
	sidebarAlone = 40 // the widest the sidebar is drawn when it takes a narrow pane
	// sidebarFootFrom is the height from which a scrolled sidebar keeps the
	// sync line at its foot.
	sidebarFootFrom = 8
)

// place is what the outline pane shows: the rows under root, or a flat list
// whose rows were fixed when it was opened. Unlocked is live so its
// acknowledged or started tasks can leave as they are handled.
type place struct {
	root       string
	list       string
	rows       []string
	kept       map[string]bool // closed rows still shown because they closed here
	carried    map[string]bool // in a picked list, the picks carried from an earlier span when it was opened
	sunk       map[string]bool // in a picked list, the rows closed when it was opened, drawn last
	nextToday  string          // the next ready pick after a completion here
	unlockScan scanKey         // the scan an open Unlocked list has read
	returnRow  string          // row to seek in the previous place when Esc leaves this zoom

	// A filter narrows the place to the rows answering query. Like a list,
	// it holds the rows it found until the query changes.
	query   string
	flat    bool
	here    string // the row &. stands for: the cursor's when the filter was opened
	hits    []visRow
	matched map[string]bool
	marks   []cond // the text and tags the query looks for, drawn on its matches
	since   byte   // the query asks when rows changed (~) or were edited (e), so each match says when
	byDay   bool   // a flat list ordered by when its rows changed, drawn in days under a rule each

	// In context a filter folds on its own: folds names the rows folded
	// while foldsFor was the query. They are never saved, and changing the
	// query drops them, so the outline's folds never hide a match.
	folds    map[string]bool
	foldsFor string
}

// visit keeps a departure independent of later list sorting, filtering and
// cursor bookkeeping (different filters can share the same placeKey).
type visit struct {
	at   place
	zoom []place
	sel  entry
	row  string
}

func clonePlace(p place) place {
	p.rows = slices.Clone(p.rows)
	p.hits = slices.Clone(p.hits)
	p.kept = maps.Clone(p.kept)
	p.carried = maps.Clone(p.carried)
	p.sunk = maps.Clone(p.sunk)
	p.matched = maps.Clone(p.matched)
	p.folds = maps.Clone(p.folds)
	return p
}

func (m *Model) departure() *visit {
	v := &visit{at: clonePlace(m.at), sel: m.sel, row: m.current()}
	for _, p := range m.zoom {
		v.zoom = append(v.zoom, clonePlace(p))
	}
	return v
}

// leaveTrail remembers a place a jump left, for Ctrl+O. A new jump drops
// the places Ctrl+I would have gone on to.
func (m *Model) leaveTrail(v *visit) {
	m.older = append(m.older, v)
	if n := len(m.older); n > trailDepth {
		m.older = m.older[n-trailDepth:]
	}
	m.newer = nil
}

// travel goes one place back along the trail of jumps, or forward again. It
// passes over a place whose row is gone, and reports whether it moved.
func (m *Model) travel(back bool) bool {
	from, to := &m.older, &m.newer
	if !back {
		from, to = to, from
	}
	for len(*from) > 0 {
		v := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		if !m.live(v.at.root) {
			continue
		}
		*to = append(*to, m.departure())
		m.leave()
		m.at, m.zoom, m.sel = v.at, v.zoom, v.sel
		m.clearSelection()
		m.cursor, m.top = 0, 0
		m.rebuild()
		m.seek(v.row)
		m.land()
		return true
	}
	m.msg = keysIn("no newer place: `Ctrl+O` goes back")
	if back {
		m.msg = keysIn("no older place: a jump with `f`, the sidebar or a link leaves one")
	}
	return false
}

func (m *Model) leaveSidebar() {
	if v := m.sideFrom; v != nil {
		if placeKey(v.at) != placeKey(m.at) || v.at.query != m.at.query || v.at.flat != m.at.flat {
			m.leaveTrail(v)
		}
	}
	m.sideFrom = nil
	m.sideFocus = false
	m.prefix = ""
}

func (m *Model) jump(e entry) {
	from := m.sideFrom
	if from == nil {
		from = m.departure()
	}
	m.sideFrom = nil
	m.sideFocus = false
	m.open(e)
	m.leaveTrail(from)
}

// goProject opens the whole project a row is filed in, or the Inbox, with
// the cursor on the row and the rows above it unfolded. It is a jump, so
// Ctrl+O comes back.
func (m *Model) goProject(id string) {
	r, top := m.tree.Row(id), m.projectOf(id)
	if r == nil || top == nil {
		return
	}
	e, name := entry{kind: kindProject, id: top.ID}, sigil.FromFields(top.Fields).Text
	if top.ID == inboxID {
		e, name = entry{kind: kindInbox}, "Inbox"
	}
	if r.Parent == "" {
		m.msg = name + keysIn(" is a project: `gf` goes from a row inside one")
		return
	}
	if m.at.list == "" && m.at.query == "" && m.at.root == top.ID {
		m.msg = "already in " + name
		return
	}
	for p := r.Parent; p != top.ID; p = m.tree.Row(p).Parent {
		m.setFold(p, false)
	}
	m.jump(e)
	if m.hiddenRow(id) {
		m.at.kept = map[string]bool{id: true}
		m.rebuild()
	}
	m.seek(id)
	m.land()
}

// entry is one line of the sidebar, and one destination.
type entry struct {
	kind, id, label string
	hint            string // rows: where the row lives
	count           int    // lists: rows that still need something
	open            int    // projects: tasks to do
	ready           int    // projects: tasks to do that match $ready
	age             int    // projects: whole days since anything inside changed
	due             int    // projects: 1 a deadline within a week, 2 one overdue
	idle            bool   // projects: no task left to do
	done            bool   // picked lists: every pick is closed
}

func (e entry) same(o entry) bool { return e.kind == o.kind && e.id == o.id }

// ensureFixed creates a row every machine agrees on, on first launch. It is
// not an undo step.
func (m *Model) ensureFixed(id, text string) {
	if m.tree.Row(id) != nil {
		return
	}
	ops := []outline.Op{
		{Kind: outline.Insert, Row: id, Pos: fixedPos},
		{Kind: outline.Set, Row: id, Field: sigil.FieldText, Value: text},
	}
	if _, err := m.apply(ops); err != nil {
		m.msg = err.Error()
		return
	}
	if err := m.backend.Commit(ops, m.now()); err != nil {
		m.msg = "not saved: " + err.Error()
	}
}

// live reports a row that exists with no deleted row above it.
func (m *Model) live(id string) bool {
	for id != "" {
		r := m.tree.Row(id)
		if r == nil || r.Deleted() {
			return false
		}
		id = r.Parent
	}
	return true
}

// projectOf is the top-level row a row belongs to.
func (m *Model) projectOf(id string) *outline.Row {
	r := m.tree.Row(id)
	for r != nil && r.Parent != "" {
		r = m.tree.Row(r.Parent)
	}
	return r
}

func (m *Model) changedAt(id string) int64 {
	r := m.tree.Row(id)
	if n, err := strconv.ParseInt(r.Fields[sigil.FieldChanged], 10, 64); err == nil {
		return n
	}
	return r.Created
}

// usualDays is how many days before today the usual day is read from, and
// usualFrom how many of them must have finished something for it to be said.
const (
	usualDays = 28
	usualFrom = 5
)

// usual is the median of the counts of the days that finished anything, the
// lower of the middle two when there is an even number of them, or 0 when
// fewer than usualFrom days did.
func usual(doneOn map[string]int) int {
	if len(doneOn) < usualFrom {
		return 0
	}
	counts := slices.Sorted(maps.Values(doneOn))
	return counts[(len(counts)-1)/2]
}

// scanKey is what a scan's answer depends on: the tree as it stood, and the
// minute it was read in.
type scanKey struct {
	tree   *outline.Tree
	gen    uint64
	minute int64
}

// scanning is one pass over the tree while it runs: what it reads against,
// and what it counts on the way to what the model keeps.
type scanning struct {
	*Model
	asOf         time.Time
	millis       int64             // the moment the pass reads
	day, nearDay string            // today, and the last day a delivery is near
	focusDay     map[string]string // the first day of each focus list's span

	listed     map[string][]string // the computed lists
	tagged     map[string]int
	contexted  map[string]int
	picks      int             // picks not yet closed
	before     map[string]bool // the days the usual day is read from
	doneOn     map[string]int
	weekDay    map[string]int      // each of the last seven days' place, today last
	paceStart  [paceDays + 1]int64 // where each day of the pace window begins, today's midnight last
	firstFound map[string]bool
	waits      map[string][]string // the tasks still to do linking to each row, out of parked work
	doable     map[string]bool     // the tasks still to do, out of parked work
	project    string              // the project being visited
	nextFound  bool                // it has its next action
}

// scan reads the whole tree once and derives everything the sidebar states:
// the computed lists, project lines, tags and headings. Nothing here is stored.
func (m *Model) scan() {
	now := m.now()
	// The pass is skipped while its answer cannot have changed, which is
	// what keeps a keystroke that changes no row, a typed letter above all,
	// from costing a walk of the whole outline. Ages are whole days and the
	// screen is read again each minute, so the minute is as fine as it gets.
	key := scanKey{m.tree, m.tree.Gen(), now / time.Minute.Milliseconds()}
	if key == m.scanned {
		return
	}
	m.scanned = key
	s := m.startScan(now)
	projects := s.visitAll()
	s.findKeystones()
	s.findLoops()
	s.findBorrowed()
	s.sortLists()
	s.countPicks()
	s.listReview(projects)
	s.listFilters()
	m.lists = s.listed
	m.tags, m.tagUse = tagsByUse(s.tagged), s.tagged
	m.contexts, m.contextUse = tagsByUse(s.contexted), s.contexted
	m.side = s.entries(projects)
}

// startScan clears what the pass derives.
func (m *Model) startScan(now int64) *scanning {
	today := m.today()
	date := func(days int) string { return today.AddDate(0, 0, days).Format("2006-01-02") }
	s := &scanning{
		Model: m, asOf: today, millis: now, day: date(0), nearDay: date(nearDays),
		listed:     map[string][]string{},
		tagged:     map[string]int{},
		contexted:  map[string]int{},
		before:     make(map[string]bool, usualDays),
		doneOn:     make(map[string]int, usualDays),
		weekDay:    make(map[string]int, 7),
		firstFound: map[string]bool{},
		waits:      map[string][]string{},
		doable:     map[string]bool{},
		focusDay:   map[string]string{},
	}
	for _, list := range focusLists {
		s.focusDay[list] = m.pickDay(list)
	}
	// The usual day is read from the days before today that finished
	// anything, by the day each row's changed names.
	for i := 1; i <= usualDays; i++ {
		s.before[date(-i)] = true
	}
	// Each project's own last seven days, today last, for its header.
	for i := range 7 {
		s.weekDay[date(i-6)] = i
	}
	m.parked, m.doneToday, m.overdue, m.doing, m.doingRow = 0, 0, 0, 0, ""
	m.near, m.bare, m.unsized = m.near[:0], m.bare[:0], 0
	m.dueOn = map[string]int{}
	m.waitPicks = 0
	m.projectWeek = map[string][7]int{}
	s.startPace()
	m.headings = m.headings[:0]
	m.rowNames = m.rowNames[:0]
	m.outlineOrder = map[string]int{}
	m.next = map[string]bool{}
	m.first = map[string]bool{}
	m.ready = map[string]bool{}
	m.unlocked = map[string]string{}
	m.missed = map[string]bool{}
	m.pointers = map[string][]string{}
	m.keystones = map[string]keystone{}
	m.looped = map[string]bool{}
	m.borrowed = map[string]borrowed{}
	m.totals = map[string]rowTotals{}
	return s
}

// visitAll reads every row and returns the active projects, in order.
func (s *scanning) visitAll() []entry {
	var projects []entry
	var all taskTotals
	for _, top := range s.tree.Children("") {
		var touch int64
		if top == inboxID {
			s.visit(top, nil, &touch, false, "")
			continue
		}
		if top == filtersID {
			continue
		}
		l := sigil.FromFields(s.tree.Row(top).Fields)
		stat := entry{kind: kindProject, id: top, label: l.Text, idle: true}
		s.nextFound = false
		s.project = top
		all.add(s.visit(top, &stat, &touch, l.Closed(), ""))
		switch {
		case l.State == sigil.Parked:
			s.parked++
		case !l.Closed():
			stat.age = int((s.millis - touch) / (24 * time.Hour).Milliseconds())
			projects = append(projects, stat)
		}
	}
	s.totals[""] = rowTotals{under: all}
	s.usualDay = usual(s.doneOn)
	for i := range s.week {
		s.week[i] = s.doneOn[s.asOf.AddDate(0, 0, i-6).Format("2006-01-02")]
	}
	s.week[6] = s.doneToday
	return projects
}

package tui

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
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
	carried    map[string]bool // in Today, the picks carried from an earlier day when it was opened
	sunk       map[string]bool // in Today, the rows closed when it was opened, drawn last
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
	age             int    // projects: whole days since anything inside changed
	due             int    // projects: 1 a deadline within a week, 2 one overdue
	idle            bool   // projects: no task left to do
	done            bool   // Today: every pick is closed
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
	millis       int64  // the moment the pass reads
	day, nearDay string // today, and the last day a delivery is near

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
// set to start today.
func (s *scanning) readPick(r *outline.Row, l sigil.Line) {
	if !isPicked(r.Fields, l, s.day) && (l.StartOn(s.asOf) != s.day || l.State == "") {
		return
	}
	s.listed[kindToday] = append(s.listed[kindToday], r.ID)
	if !l.Closed() {
		s.picks++
	}
	if l.State == sigil.Waiting {
		s.waitPicks++
	}
	if carried(r.Fields, l, s.day) {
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
	s.sortToday(today, s.missed, s.closedOf(today))
	// The soonest delivery leads, by its own deadline or the one it
	// borrows, ties in outline order.
	sort.SliceStable(s.near, func(i, j int) bool {
		return s.dueOf(s.near[i]) < s.dueOf(s.near[j])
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

// listReview lists every active project, the longest untouched first.
func (s *scanning) listReview(projects []entry) {
	s.stats = map[string]entry{}
	review := slices.Clone(projects)
	sort.SliceStable(review, func(i, j int) bool { return review[i].age > review[j].age })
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
		if e.count = len(s.listed[e.kind]); e.count > 0 {
			side = append(side, e)
		}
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
		if e.kind == kindToday {
			m.at.carried = maps.Clone(m.missed)
			m.at.sunk = m.closedOf(m.at.rows)
		}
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

// isPicked reports whether a row is in Today by its pick: picked on the
// day, or picked on an earlier day and still to do, since a pick left
// undone stays until it is closed or unpicked.
func isPicked(fields map[string]string, l sigil.Line, day string) bool {
	return fields[sigil.FieldToday] == day || carried(fields, l, day)
}

// carried reports a pick from an earlier day that is still to do.
func carried(fields map[string]string, l sigil.Line, day string) bool {
	pick := fields[sigil.FieldToday]
	return pick != "" && pick < day &&
		(l.State == sigil.Open || l.State == sigil.Doing || l.State == sigil.Waiting)
}

// sortToday puts the day's own rows first and the picks carried from an
// earlier day after them. Within each, the closed rows in sunk come last;
// then placed rows come first, with outline order for unplaced rows and
// equal keys (which independent picks on two machines can produce). Which
// rows are carried or sunk is read when Today is opened, so a row unpicked
// or closed there keeps its place until Today is opened again.
func (m *Model) sortToday(rows []string, carried, sunk map[string]bool) {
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
		if ap == bp {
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

func (m *Model) reorderToday(id string, down bool) {
	if m.at.query != "" {
		m.flat()
		return
	}
	rows := make([]string, len(m.vis))
	positions := make([]string, len(m.vis))
	initialize := false
	for i, v := range m.vis {
		rows[i] = v.id
		positions[i] = m.tree.Row(v.id).Fields[fieldTodayPos]
		// Equal keys are possible after sync; make room before using Between.
		if positions[i] == "" || (i > 0 && positions[i] <= positions[i-1]) {
			initialize = true
		}
	}
	at := slices.Index(rows, id)
	next := at - 1
	if down {
		next = at + 1
	}
	if at < 0 || next < 0 || next >= len(rows) {
		return
	}
	// The line between the day's own rows and the carried picks holds: a
	// row is carried by the day it was picked, not by where it is put.
	if m.at.carried[rows[at]] != m.at.carried[rows[next]] {
		if m.at.carried[id] {
			m.msg = keysIn("carried picks stay below the line: `t` `t` picks it for today")
		} else {
			m.msg = keysIn("today's rows stay above the line: `J` `K` order them there")
		}
		return
	}
	// Closed rows sit below the open ones, so J and K order each part.
	if m.at.sunk[rows[at]] != m.at.sunk[rows[next]] {
		if m.at.sunk[id] {
			m.msg = keysIn("closed rows stay below the open ones: `x` reopens it")
		} else {
			m.msg = keysIn("open rows stay above the closed ones: `J` `K` order them there")
		}
		return
	}
	var ops []outline.Op
	if initialize {
		pos := ""
		for i, row := range rows {
			pos = outline.Between(pos, "")
			positions[i] = pos
			ops = append(ops, outline.Op{Kind: outline.Set, Row: row, Field: fieldTodayPos, Value: pos})
		}
	}
	var before, after string
	if down {
		before = positions[next]
		if next+1 < len(rows) {
			after = positions[next+1]
		}
	} else {
		after = positions[next]
		if next > 0 {
			before = positions[next-1]
		}
	}
	ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldTodayPos, Value: outline.Between(before, after)})
	if m.do(ops...) {
		m.rebuild()
		m.seek(id)
	}
}

// sideStep moves the sidebar selection, showing each destination as it goes.
func (m *Model) sideStep(by int) {
	at := -1
	for i, e := range m.side {
		if e.same(m.sel) {
			at = i
		}
	}
	next := max(0, min(at+by, len(m.side)-1))
	if at < 0 {
		next = 0
	}
	if next != at {
		m.open(m.side[next])
	}
}

// sideAt is where the selection sits among the entries, or -1.
func (m *Model) sideAt() int {
	for i, e := range m.side {
		if e.same(m.sel) {
			return i
		}
	}
	return -1
}

// sideKeep opens the entry now at a position whose own entry has gone, so
// the selection never rests on a project that is no longer listed.
func (m *Model) sideKeep(at int) {
	if m.sideAt() < 0 && len(m.side) > 0 {
		m.open(m.side[max(0, min(at, len(m.side)-1))])
	}
}

// sideDelete is dd on the chosen entry. A project's entry is its top-level
// row, so the row goes as it does under the cursor in Projects, as one undo
// step; any other entry is a list or a filter and says what removes it.
func (m *Model) sideDelete() {
	e := m.sel
	switch e.kind {
	case kindProject:
	case kindFilter:
		m.msg = "a saved filter is not deleted here: " + keyName(":forget "+e.id) + " drops it"
		if m.builtin(e.id) {
			m.msg = "/" + e.id + " is built in: " + keyName(":save "+e.id) + " over it puts your own in its place"
		}
		return
	default:
		m.msg = keysIn("only a project is deleted here: `Enter`, then `dd` takes rows")
		return
	}
	at := m.sideAt()
	m.takeRows("d", []string{e.id})
	if m.live(e.id) {
		return
	}
	msg := m.msg
	m.sideKeep(at)
	m.msg = msg
}

// builtin reports whether the filter by that name is a built-in one.
func (m *Model) builtin(name string) bool {
	return slices.ContainsFunc(m.filters, func(f savedFilter) bool { return f.Name == name && f.Builtin })
}

// sideTyped reports whether the chosen entry's name can be typed in, and
// says what works when it cannot. A project's name is its top-level row.
func (m *Model) sideTyped() bool {
	switch m.sel.kind {
	case kindProject:
		return true
	case kindFilter:
		m.msg = keysIn("a saved filter keeps its name: `:save` it as another, then ") + keyName(":forget "+m.sel.id)
	default:
		m.msg = keysIn("only a project is renamed here: `Enter`, then `A` or `I` types in rows")
	}
	return false
}

// sideType opens the chosen project's row for typing in its own entry, as
// the key would on that row in Projects: A and I type at the end and the
// start, and a word motion steps into the text.
func (m *Model) sideType(k string) {
	if !m.sideTyped() {
		return
	}
	id := m.sel.id
	switch k {
	case "A", "I":
		m.editRow(id)
		if k == "I" {
			m.edit.caret = 0
		}
		m.edit.mark(k)
	default:
		m.enterText(id, k, 0)
	}
	m.edit.side = true
}

// sideChange completes c on the chosen project: cc retypes its name keeping
// its fields, and c with a motion or a text object changes that much of the
// name from its start, as the same keys do inside the row.
func (m *Model) sideChange(k string) {
	id := m.sel.id
	if k == "c" {
		m.retypeRow(id)
		m.edit.mark("cc")
		m.edit.side = true
		return
	}
	if len([]rune(k)) != 1 {
		return // Esc, or a key that is no motion, drops the c
	}
	m.editRow(id)
	e := m.edit
	e.side, e.sideC, e.normal, e.caret = true, true, true, 0
	for _, key := range textKeys("c" + k) {
		m.textKey(key)
	}
	switch {
	case m.edit != e:
	case !e.normal:
		e.inside = false // Esc ends the change, as it would one opened by cc
	case e.pend == "":
		m.finishEdit() // the motion went nowhere: nothing was changed
	}
}

// sideWidth is how wide the sidebar is drawn. Beside the pane it is as wide
// as its widest entry needs, as it is alone, so no name pushes its marks out
// of their column; it widens only while the pane keeps the width it has at
// sidebarFrom.
func (m *Model) sideWidth() int {
	w, _ := m.size()
	if w >= sidebarFrom {
		return min(m.sideFit(), w-3-(sidebarFrom-sidebarCols-3))
	}
	return min(w, m.sideFit())
}

// sideReplay is undo or redo with sidebar focus. A project the step brought
// back is chosen again, and one it took away gives up the selection.
func (m *Model) sideReplay(from, to *[][]outline.Op, verb string) {
	n, at := len(*from), m.sideAt()
	if n == 0 {
		m.replay(from, to, verb)
		return
	}
	group := (*from)[n-1]
	row := group[len(group)-1].Row
	m.replay(from, to, verb)
	if len(*from) == n {
		return
	}
	msg := m.msg
	for _, e := range m.side {
		if e.kind == kindProject && e.id == row && !e.same(m.sel) {
			m.open(e)
		}
	}
	m.sideKeep(at)
	m.msg = msg
}

// targets are the destinations a picker offers: every top-level row, the
// Inbox and the headings, and for a jump the lists too. The filters are a
// picker of their own, so a name never has to be told from a filter's.
func (m *Model) targets(kind string) []entry {
	if kind == askFilters {
		out := make([]entry, 0, len(m.filters))
		for _, f := range m.filters {
			if f.Builtin && f.Name == kindUnlocked {
				out = append(out, entry{kind: kindUnlocked, label: "/unlocked"})
			} else {
				out = append(out, entry{kind: kindFilter, id: f.Name, label: "/" + f.Name})
			}
		}
		return out
	}
	out := []entry{{kind: kindInbox, label: "Inbox"}}
	if kind == askJump {
		out = append(out, entry{kind: kindToday, label: "Today"})
		for _, e := range cueLists {
			if len(m.lists[e.kind]) > 0 {
				out = append(out, e)
			}
		}
		out = append(out, entry{kind: kindProjects, label: "Projects"})
	}
	for _, top := range m.tree.Children("") {
		if !hiddenTop(top) {
			out = append(out, entry{kind: kindProject, id: top, label: m.tree.Row(top).Text()})
		}
	}
	return append(out, m.headings...)
}

// offers are the destinations a picker shows for what is typed: its matches,
// with here for a blank move or none for a blank link before them.
func (m *Model) offers(a *prompt, text string) []entry {
	places := m.targets(a.kind)
	if a.kind == askLink {
		places = places[1:] // a link points at a row, and the Inbox is a place
	}
	// A jump and a link reach every row by its text once something is typed;
	// a row must hold the words, where a place may answer to its letters.
	var hits []entry
	if (a.kind == askJump || a.kind == askLink) && text != "" {
		hits = match(text, 3, places, m.rowNames)
	} else {
		hits = match(text, 3, places)
	}
	if a.kind == askMove && text == "" && m.canMoveHere() {
		hits = append([]entry{{kind: kindHere, label: "here"}}, hits...)
	}
	if a.kind == askLink && text == "" && slices.ContainsFunc(a.rows, func(id string) bool {
		return m.tree.Row(id).Fields[fieldLink] != ""
	}) {
		hits = append([]entry{{kind: kindNone, label: "none"}}, hits...)
	}
	return hits
}

// picker reports a prompt that lists matches to choose from.
func picker(kind string) bool {
	return kind == askJump || kind == askFilters || kind == askMove || kind == askLink
}

// linkTo points rows at a row, or at none, as one undo step.
func (m *Model) linkTo(rows []string, to entry) {
	dest := to.rowID()
	if to.kind == kindNone {
		dest = ""
	} else if !m.live(dest) {
		m.msg = "that row is no longer live: " + to.label
		return
	}
	var ops []outline.Op
	for _, id := range rows {
		if m.live(id) && id != dest && m.tree.Row(id).Fields[fieldLink] != dest {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldLink, Value: dest})
		}
	}
	switch {
	case len(ops) == 0 && len(rows) == 1 && rows[0] == dest:
		m.msg = "a row cannot link to itself"
	case len(ops) == 0 || !m.do(ops...):
	case dest == "":
		m.msg = "link removed"
		m.repeat = repeatAct{link: to}
	default:
		m.msg = "linked to " + to.label + keysIn(": `gl` follows it")
		m.repeat = repeatAct{link: to}
	}
}

// openURL starts the system opener without holding up the next key.
func openURL(address string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the process off the keys' path once it finishes.
	go func() { _ = cmd.Wait() }()
	return nil
}

// addressIn is the first address in a row's text that can be opened: a web,
// Mail or file URL, or the path of a file that is there. A path may end in
// `:line` or `:line:column`, as a compiler names a place, and opens the file.
// A path naming nothing is passed over and given back as missing, the first
// of them, so a row holding only that can say why nothing opened.
func addressIn(text string) (address, missing string) {
	for _, word := range strings.Fields(text) {
		if address := linkOf(word); address != "" {
			return address, missing
		}
		path := pathOf(word)
		if path == "" {
			continue
		}
		if file := existingFile(path); file != "" {
			return file, missing
		}
		if missing == "" {
			missing = path
		}
	}
	return "", missing
}

// existingFile is the file a path names, with `~` read as the home folder and
// a trailing `:line` or `:line:column` dropped when the path without it is
// the one there, or nothing.
func existingFile(path string) string {
	full := path
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		full = filepath.Join(home, rest)
	}
	for try := 0; try < 3; try++ {
		if _, err := os.Stat(full); err == nil {
			return full
		}
		i := strings.LastIndexByte(full, ':')
		if i < 0 || i == len(full)-1 || strings.Trim(full[i+1:], "0123456789") != "" {
			return ""
		}
		full = full[:i]
	}
	return ""
}

// follow goes to the row the cursor's row links to, as a jump. It is the one
// thing gl does: an address in the text is gx's and the way back is gL's,
// so a row holding a link and an address reaches both.
func (m *Model) follow() {
	cur := m.current()
	if cur == "" {
		return
	}
	switch dest := m.tree.Row(cur).Fields[fieldLink]; {
	case dest == "":
		m.msg = keysIn("this row has no link: `L` makes one") + m.otherWays(cur, "gl")
	case !m.live(dest):
		m.msg = "the linked row is gone"
	default:
		m.jump(entry{kind: kindRow, id: dest})
	}
}

// openAddress starts the system opener on the first address in the cursor's
// row's text: a web address, a Mail message, a file URL or a path.
func (m *Model) openAddress() {
	cur := m.current()
	if cur == "" {
		return
	}
	address, missing := addressIn(m.tree.Row(cur).Fields[sigil.FieldText])
	switch {
	case address != "":
		if err := m.openURL(address); err != nil {
			m.msg = err.Error()
		} else {
			m.msg = "opened " + address
		}
	case missing != "":
		m.msg = "no file at " + missing
	default:
		m.msg = "no web address, Mail link or file in this row" + m.otherWays(cur, "gx")
	}
}

// goBack goes to the one row that links to the cursor's row, as a jump.
func (m *Model) goBack() {
	cur := m.current()
	if cur == "" {
		return
	}
	m.scan()
	switch from := m.pointers[cur]; len(from) {
	case 0:
		m.msg = keysIn("no row links here: `L` on another row makes one") + m.otherWays(cur, "gL")
	case 1:
		m.jump(entry{kind: kindRow, id: from[0]})
	default:
		var unlocked []string
		for _, id := range from {
			if m.unlocked[id] != "" {
				unlocked = append(unlocked, id)
			}
		}
		switch len(unlocked) {
		case 0:
			m.msg = strconv.Itoa(len(from)) + keysIn(" rows link here: `/&.` lists them")
		case 1:
			m.jump(entry{kind: kindRow, id: unlocked[0]})
		default:
			m.jump(entry{kind: kindUnlocked, id: cur})
		}
	}
}

// otherWays names, after a key that found nothing on the row, the keys of
// gl, gx and gL that would act on it.
func (m *Model) otherWays(cur, key string) string {
	var ways []string
	row := m.tree.Row(cur)
	if key != "gl" && row.Fields[fieldLink] != "" {
		ways = append(ways, keysIn("`gl` follows its link"))
	}
	if address, _ := addressIn(row.Fields[sigil.FieldText]); key != "gx" && address != "" {
		ways = append(ways, keysIn("`gx` opens ")+address)
	}
	if key != "gL" {
		m.scan()
		if len(m.pointers[cur]) > 0 {
			ways = append(ways, keysIn("`gL` goes back to the row linking here"))
		}
	}
	if len(ways) == 0 {
		return ""
	}
	return " · " + strings.Join(ways, " · ")
}

// canMoveHere reports whether the selection can land at the cursor: an
// outline is on screen, and the cursor's row is neither selected nor under a
// selected row.
func (m *Model) canMoveHere() bool {
	cur := m.current()
	if len(m.picked) == 0 || cur == "" || m.at.list != "" || m.at.query != "" {
		return false
	}
	for id := cur; id != ""; id = m.tree.Row(id).Parent {
		if m.picked[id] {
			return false
		}
	}
	return true
}

// rank scores how well a name answers a query: its start, the start of one
// of its words, anywhere inside it, or its letters in order. Lower is better.
func rank(name, query string) (int, bool) {
	n, q := strings.ToLower(name), strings.ToLower(query)
	if q == "" || strings.HasPrefix(n, q) {
		return 0, true
	}
	if i := strings.Index(n, q); i > 0 {
		if prev := []rune(n[:i]); !unicode.IsLetter(prev[len(prev)-1]) && !unicode.IsDigit(prev[len(prev)-1]) {
			return 1, true
		}
		return 2, true
	}
	rest := []rune(q)
	for _, r := range n {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return 3, len(rest) == 0
}

// match returns the entries answering query, best first, ties in list order.
// A row among them must hold the query whole: its letters in order would
// offer half the outline.
func match(query string, worst int, lists ...[]entry) []entry {
	type scored struct {
		e entry
		s int
	}
	var hits []scored
	for _, entries := range lists {
		for _, e := range entries {
			if s, ok := rank(e.label, query); ok && s <= worst && (s < 3 || e.kind != kindRow) {
				hits = append(hits, scored{e, s})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].s < hits[j].s })
	out := make([]entry, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out
}

func (e entry) rowID() string {
	if e.kind == kindInbox {
		return inboxID
	}
	return e.id
}

// create adds a row from a typed line as the last child of parent, as one
// undo step.
func (m *Model) create(parent, line string, extra map[string]string) string {
	parsed := sigil.Parse(line, m.defaultsToNotes(parent), m.today())
	ops := []outline.Op{{Kind: outline.Insert, Row: m.newID(), Parent: parent, Pos: m.tree.PosLast(parent, parsed.Pin)}}
	inv, err := m.apply(ops)
	if err != nil {
		m.msg = err.Error()
		return ""
	}
	fields := m.setFields(ops[0].Row, parsed.Fields())
	for name, value := range extra {
		fields = append(fields, outline.Op{Kind: outline.Set, Row: ops[0].Row, Field: name, Value: value})
	}
	more, err := m.apply(fields)
	if err != nil {
		m.tree.Forget(ops[0].Row)
		m.msg = err.Error()
		return ""
	}
	if !m.record(append(ops, fields...), append(more, inv...)) {
		m.tree.Forget(ops[0].Row)
		return ""
	}
	return ops[0].Row
}

// route reads where a captured line goes: the project or heading a %name
// word matches, else the Inbox. The first unmatched %name is reported for
// the preview, and every unmatched word stays in the text.
func (m *Model) route(line string) (entry, []string, string) {
	target := entry{kind: kindInbox, label: "Inbox"}
	var words []string
	var unmatched string
	for _, w := range strings.Fields(line) {
		if name, ok := strings.CutPrefix(w, "%"); ok && name != "" {
			if hits := match(name, 2, m.targets(askMove)); len(hits) > 0 {
				target = hits[0]
				continue
			}
			if unmatched == "" {
				unmatched = w
			}
		}
		words = append(words, w)
	}
	return target, words, unmatched
}

// CapturePreview describes where a draft would go and the dates it resolves
// to. The same route and sigil parser are used when the draft is submitted.
type CapturePreview struct {
	Destination string `json:"destination"`
	Unmatched   string `json:"unmatched,omitempty"`
	Due         string `json:"due,omitempty"`
	Start       string `json:"start,omitempty"`
}

func PreviewCapture(tree *outline.Tree, line string, now func() int64) CapturePreview {
	m := &Model{tree: tree, now: now}
	if tree == nil {
		m.tree = outline.NewTree(nil)
	} else {
		m.scan()
	}
	target, words, unmatched := m.route(line)
	today := m.today()
	parsed := sigil.Parse(strings.Join(words, " "), m.defaultsToNotes(target.rowID()), today)
	date := func(value string) string {
		day, err := time.ParseInLocation(time.DateOnly, value, today.Location())
		if err != nil {
			return ""
		}
		if day.Year() != today.Year() {
			return day.Format("Mon, Jan 2, 2006")
		}
		return day.Format("Mon, Jan 2")
	}
	return CapturePreview{
		Destination: target.label,
		Unmatched:   unmatched,
		Due:         date(parsed.Due),
		Start:       date(parsed.Start),
	}
}

// capture files a typed line where route says. Opened from Today, the line
// is a pick for the day as well, placed after the day's own picks, since
// the place it was typed in says what it is for.
func (m *Model) capture(line string) {
	target, words, _ := m.route(line)
	if len(words) == 0 {
		return
	}
	var extra map[string]string
	if m.at.list == kindToday {
		m.scan()
		last := ""
		for _, id := range m.lists[kindToday] {
			last = max(last, m.tree.Row(id).Fields[fieldTodayPos])
		}
		extra = map[string]string{
			sigil.FieldToday: m.today().Format("2006-01-02"),
			fieldTodayPos:    outline.Between(last, ""),
		}
	}
	id := m.create(target.rowID(), strings.Join(words, " "), extra)
	if id == "" {
		return
	}
	m.msg = "added to " + target.label
	m.typedRow = id
	if extra != nil {
		m.at.rows = append(m.at.rows, id)
		m.msg += " · picked for Today"
	}
}

// Launch opens the interactive outline, adding a tutorial only when there
// are no projects and no Inbox rows. Capture and List never seed it.
func Launch(tree *outline.Tree, backend Backend, folds map[string]bool, now func() int64) *Model {
	m := newModel(tree, backend, folds, now)
	if len(tree.Children(inboxID)) > 0 {
		m.sayOpening()
		return m
	}
	for _, id := range tree.Children("") {
		if !hiddenTop(id) {
			m.sayOpening()
			return m
		}
	}
	m.tutor()
	m.starterFilters()
	return m
}

// CaptureReceipt describes a row as it was filed, using its stored title.
type CaptureReceipt struct {
	Title       string `json:"title"`
	Destination string `json:"destination"`
	Like        string `json:"like,omitempty"`   // the row already written elsewhere, as `already in Admin: Renew passport`
	Rhythm      string `json:"rhythm,omitempty"` // the pace its words were done at, as `done 4 times, about monthly since July: *1m repeats it`
}

// Capture files lines from outside the app, each as the capture line would,
// and returns what was saved. It is what the docket add command runs: one
// short-lived window on the database, which syncs once before it closes.
func Capture(tree *outline.Tree, backend Backend, lines []string, now func() int64) ([]CaptureReceipt, error) {
	m := newModel(tree, backend, nil, now)
	var receipts []CaptureReceipt
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m.msg = ""
		target, words, _ := m.route(line)
		id := ""
		if len(words) > 0 {
			id = m.create(target.rowID(), strings.Join(words, " "), nil)
		}
		if id == "" {
			if m.msg == "" {
				m.msg = "nothing to add"
			}
			return receipts, errors.New(plainKeys(m.msg))
		}
		m.scan()
		like, _ := m.twinSaid(id)
		receipts = append(receipts, CaptureReceipt{Title: m.tree.Row(id).Text(), Destination: target.label, Like: like,
			Rhythm: plainKeys(m.rhythmSaid(id))})
	}
	m.syncQuit()
	return receipts, nil
}

// List answers a filter from a shell: the rows it matches, one a line, each
// spelled in the row grammar with its state, then a tab and where the row
// lives. With no filter it is the whole outline as export writes it. Nothing
// is changed.
func List(tree *outline.Tree, backend Backend, filter string, now func() int64) []string {
	m := newModel(tree, backend, nil, now)
	if m.picksIO != nil {
		m.picksDone(m.picksIO().(picksMsg))
	}
	return m.list(filter)
}

func (m *Model) list(filter string) []string {
	if strings.TrimSpace(filter) == "" {
		text, _ := m.writeRows(m.tree.Children(""))
		return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	var out []string
	for _, root := range []string{inboxID, ""} {
		m.at = place{root: root, query: filter, flat: true}
		m.refilter()
		for _, hit := range m.at.hits {
			if !m.live(hit.id) {
				continue
			}
			r := m.tree.Row(hit.id)
			var path []string
			for p := m.tree.Row(r.Parent); p != nil; p = m.tree.Row(p.Parent) {
				path = append([]string{strings.TrimSuffix(p.Text(), ":")}, path...)
			}
			// Out of its outline a row has no default to be read against, so
			// a task always says its state.
			out = append(out, sigil.Format(sigil.FromFields(r.Fields), true, m.today())+"\t"+strings.Join(path, " › "))
		}
	}
	return out
}

// inboxLeft is what the sidebar counts in the Inbox: its rows not yet done
// or canceled, so the header there says the same number.
func (m *Model) inboxLeft() int {
	for _, e := range m.side {
		if e.kind == kindInbox {
			return e.count
		}
	}
	return 0
}

// projectCols is how the projects' marks stand at the sidebar's right edge:
// whether any carries a deadline mark, which then has a column of its own,
// and how wide the widest age or ∅ is, which the ages are right-aligned in.
// Packed, an entry gives its columns up and draws its marks side by side.
type projectCols struct {
	mark   bool
	age    int
	packed bool
}

// projectColumns measures the projects' columns, so a deadline mark stands in
// one place whether or not an age follows it, and is read down the sidebar.
func (m *Model) projectColumns() projectCols {
	var c projectCols
	for _, e := range m.side {
		if e.kind != kindProject {
			continue
		}
		c.mark = c.mark || e.due > 0
		c.age = max(c.age, ansi.StringWidth(projectAge(e)))
	}
	return c
}

// projectAge is what a project's entry says of its age: ∅ when nothing is
// left to do, else the whole days since anything inside changed, or nothing
// for a project touched today.
func projectAge(e entry) string {
	switch {
	case e.idle:
		return "∅"
	case e.age > 0:
		return strconv.Itoa(e.age) + "d"
	}
	return ""
}

// sideInfo is what an entry says at its right edge: a count, a finished
// day, or a project's deadline mark and age, each in its column. It starts
// at its first mark: the blank cells before one are the label's to use, and
// the line pads the info to the right edge, which keeps the columns.
func (m *Model) sideInfo(e entry, cols projectCols) string {
	switch {
	case e.kind == kindProject:
		mark := ""
		switch e.due {
		case 2:
			// Bold as well, so overdue is not told by colour alone.
			mark = m.colors().alert + sgrBold + "@" + sgrReset
		case 1:
			mark = m.colors().warn + "@" + sgrReset
		}
		age := projectAge(e)
		if age != "" {
			style := ageStyle(m.colors(), int64(e.age))
			// One mark speaks for an entry: a deadline outranks an age,
			// which then stays dim beside it.
			if e.idle || mark != "" {
				style = m.colors().dim
			}
			age = style + age + sgrReset
		}
		if cols.packed {
			if mark != "" && age != "" {
				mark += " "
			}
			return mark + age
		}
		info := ""
		if cols.mark {
			info = cmp.Or(mark, " ")
			if cols.age > 0 {
				info += " "
			}
		}
		info += strings.Repeat(" ", cols.age-ansi.StringWidth(age)) + age
		return strings.TrimLeft(info, " ")
	case e.count > 0:
		return sideCount(m.colors(), e)
	case e.done:
		// A finished day is told from one with nothing picked.
		return m.colors().dim + "✓" + sgrReset
	}
	return ""
}

// countFrom is the count past which Waiting and Stale say only that they
// hold more than it, as `99+`.
const countFrom = 99

// sideCount is a list's count. The Inbox and Today hold what is the user's
// to do, so theirs are in the text colour; Waiting and Stale hold what is
// not, so theirs are dim, and past countFrom say only `99+`, since a
// number that large is read as a debt and not as a count. The list's own
// header gives it exactly.
func sideCount(c palette, e entry) string {
	switch e.kind {
	case kindWaiting, kindStale:
		n := strconv.Itoa(e.count)
		if e.count > countFrom {
			n = strconv.Itoa(countFrom) + "+"
		}
		return c.dim + n + sgrReset
	}
	return c.text + strconv.Itoa(e.count) + sgrReset
}

// ageCalm is the age, in days, an age stays dim below: the Stale rule, so
// work touched within a fortnight raises nothing.
const ageCalm = 14

// ageRed is the age, in days, an age is drawn red from.
const ageRed = 42

// ageStyle draws an age in days on a fixed scale, so a sidebar of young
// projects stays quiet however one compares with another: dim below
// ageCalm, then the text colour warming smoothly through pale yellow,
// yellow and orange to red at ageRed and past it. Only work left alone for
// weeks is coloured, and so the eye finds it.
func ageStyle(c palette, age int64) string {
	if age < ageCalm {
		return c.dim
	}
	t := min(max(float64(age-ageCalm)/float64(ageRed-ageCalm), 0), 1)
	at := t * float64(len(c.ages)-1)
	i := min(int(at), len(c.ages)-2)
	f := at - float64(i)
	from, to := c.ages[i], c.ages[i+1]
	ch := func(k int) string {
		return strconv.Itoa(int(math.Round(from[k] + (to[k]-from[k])*f)))
	}
	return "\x1b[38;2;" + ch(0) + ";" + ch(1) + ";" + ch(2) + "m"
}

// sideFit is the width the sidebar needs: its widest entry, so each count
// stays beside the name it counts, and never narrower than sidebarCols.
func (m *Model) sideFit() int {
	w := sidebarCols
	cols := m.projectColumns()
	for _, e := range m.side {
		need := 2 + ansi.StringWidth(e.label)
		if info := ansi.StringWidth(m.sideInfo(e, cols)); info > 0 {
			need += 1 + info
		}
		w = max(w, need)
	}
	if m.parked > 0 {
		w = max(w, 2+len(parkedLabel(m.parked)))
	}
	if m.syncNote != "" {
		w = max(w, 2+ansi.StringWidth(m.syncNote))
	}
	return min(w, sidebarAlone)
}

// sideView draws the sidebar at exactly w columns and h rows, and places
// the caret when a project's name is being typed in its entry.
func (m *Model) sideView(w, h int) ([]string, *tea.Cursor) {
	type line struct {
		text  string
		sel   bool
		entry bool // a destination, which a marker counts when it is hidden
		caret int  // the caret's column plus one, on the line that holds it
	}
	var lines []line
	at := make([]int, len(m.side)) // each entry's first line
	cols := m.projectColumns()
	for i, e := range m.side {
		// The filters the user saved are a group of their own, set apart
		// from the four lists every outline has.
		if e.kind == kindProjects || (e.kind == kindFilter && m.side[i-1].kind != kindFilter) {
			lines = append(lines, line{})
		}
		at[i] = len(lines)
		sel := e.same(m.sel)
		if ed := m.edit; ed != nil && ed.side && e.kind == kindProject && e.id == ed.row {
			// The name being typed takes the entry's place, wrapped to the
			// sidebar, with what the line makes of it so far in colour.
			room := max(w-2, 1)
			l := ed.wrapped(room, m.styler(surfaceRow))
			p := l.pos[ed.caret]
			for n, text := range l.lines {
				at := 0
				if n == p.y {
					at = 2 + p.x + 1
				}
				text = m.tint(m.colors().accent+"▌"+sgrReset+" "+text, w, m.colors().cursor)
				lines = append(lines, line{text: text, sel: true, entry: n == 0, caret: at})
			}
			continue
		}
		info := m.sideInfo(e, cols)
		if e.kind == kindProject && ansi.StringWidth(e.label) > w-3-ansi.StringWidth(info) {
			// The columns never cost a name: one they would cut packs its
			// marks to the right edge instead.
			info = m.sideInfo(e, projectCols{packed: true})
		}
		gutter := " "
		if sel {
			gutter = m.colors().dim + "▌" + sgrReset
			if m.sideFocus {
				gutter = m.colors().accent + "▌" + sgrReset
			}
		}
		room := w - 2 - ansi.StringWidth(info)
		if info != "" {
			room--
		}
		label := ansi.Truncate(e.label, max(room, 1), "…")
		pad := strings.Repeat(" ", max(w-2-ansi.StringWidth(label)-ansi.StringWidth(info), 0))
		color, mark := "", " "
		if e.kind == kindProject {
			color = m.projectColor(m.tree.Row(e.id))
			if m.pinned(e.id) {
				// The pin takes the blank column, so no name moves or narrows.
				mark = m.colors().accent + "^" + sgrReset
			}
		}
		switch {
		case sel:
			label = color + sgrBold + label + sgrReset
		case color != "":
			label = color + label + sgrReset
		}
		text := gutter + mark + label + pad + info
		if sel && m.sideFocus {
			text = m.tint(text, w, m.colors().cursor)
		}
		lines = append(lines, line{text: text, sel: sel, entry: true})
	}
	if m.parked > 0 {
		// A parked project has no entry, so the count stands for it while
		// the pane is inside one.
		gutter, here := " ", false
		if r := m.tree.Row(m.sel.id); m.sel.kind == kindProject && r != nil && r.Fields[sigil.FieldState] == sigil.Parked {
			gutter, here = m.colors().dim+"▌"+sgrReset, true
		}
		text := gutter + " " + m.colors().dim + parkedLabel(m.parked) + sgrReset
		lines = append(lines, line{}, line{text: text, sel: here})
	}
	// The last word on sync is the sidebar's last line whatever is scrolled:
	// a pass that failed is an alarm, and an alarm out of sight is none.
	var foot []line
	if m.syncNote != "" {
		style := m.colors().dim
		if m.syncFailed {
			style = m.colors().alert
		}
		foot = []line{{}, {text: "  " + style + ansi.Truncate(m.syncNote, w-2, "…") + sgrReset}}
	}
	if len(lines)+len(foot) <= h || h < sidebarFootFrom {
		// Everything fits, or the sidebar is too short to give two rows up.
		lines, foot = append(lines, foot...), nil
	}
	whole := h
	h -= len(foot)

	// Keep the selection in view when the list is taller than the pane, and
	// off the last row while more follows, which a marker takes.
	off, sel := 0, -1
	for i, l := range lines {
		if l.sel {
			sel = i
		}
		if l.sel && len(lines) > h && i >= h-1 {
			off = max(min(i-h/2, len(lines)-h), 0)
		}
	}
	if s := &m.sideScroll; s.pinned && len(lines) > h {
		// Scrolled by Ctrl+E, Ctrl+Y or a z key, the list stays put while
		// the selection is in view, and moves only as far as to show it.
		off = max(0, min(s.top, len(lines)-h))
		if lo, hi := sideSpan(off, h, len(lines)); sel >= 0 && sel < lo {
			off = max(sel-1, 0)
		} else if sel > hi {
			off = max(0, min(sel-h+2, len(lines)-h))
		}
	}
	m.sideScroll.top, m.sideScroll.height, m.sideScroll.lines, m.sideScroll.at = off, h, len(lines), at
	// What is scrolled out of sight is counted at the edge it left by.
	hidden := func(from, to int) string {
		n := 0
		for _, l := range lines[from:to] {
			if l.entry {
				n++
			}
		}
		return strconv.Itoa(n)
	}
	if h >= 3 && off > 0 {
		lines[off] = line{text: "  " + m.colors().dim + "↑ " + hidden(0, off+1) + sgrReset}
	}
	if last := off + h - 1; h >= 3 && last < len(lines)-1 {
		lines[last] = line{text: "  " + m.colors().dim + "↓ " + hidden(last, len(lines)) + sgrReset}
	}
	out := make([]string, whole)
	var caret *tea.Cursor
	for i := range out {
		text := ""
		if i >= h {
			text = foot[i-h].text
		} else if off+i < len(lines) {
			text = lines[off+i].text
			if at := lines[off+i].caret; at > 0 {
				caret = tea.NewCursor(min(at-1, w-1), i)
				caret.Shape = tea.CursorBar
				if m.edit.normal {
					caret.Shape = tea.CursorBlock
				}
			}
		}
		out[i] = text + strings.Repeat(" ", max(w-ansi.StringWidth(text), 0))
	}
	return out, caret
}

// parkedLabel says what the sidebar's last count counts: projects, since a
// parked task inside an active project is not in it.
func parkedLabel(n int) string {
	if n == 1 {
		return "1 parked project"
	}
	return strconv.Itoa(n) + " parked projects"
}

// sideScroll is how the sidebar was last drawn, for the keys that scroll it.
type sideScroll struct {
	pinned bool  // scrolled by a key, so the list no longer centres itself
	top    int   // the first line drawn
	height int   // the lines the list has, under any sync line
	lines  int   // the lines of the whole list
	at     []int // each entry's first line
}

// sideSpan is the first and last line a list scrolled to off shows a
// destination on: a scrolled edge holds the count of what it hides.
func sideSpan(off, h, lines int) (int, int) {
	lo, hi := off, off+h-1
	if h >= 3 && off > 0 {
		lo++
	}
	if h >= 3 && hi < lines-1 {
		hi--
	}
	return lo, hi
}

// sideNudge scrolls a sidebar taller than its pane by lines, down for
// more, as Ctrl+E and Ctrl+Y do. The selection stays until it would leave
// the pane, and then goes to the nearest destination still shown.
func (m *Model) sideNudge(by int) {
	s := &m.sideScroll
	if s.lines <= s.height || len(s.at) != len(m.side) {
		return
	}
	s.pinned = true
	s.top = max(0, min(s.top+by, s.lines-s.height))
	lo, hi := sideSpan(s.top, s.height, s.lines)
	at := m.sideAt()
	if at >= 0 && s.at[at] >= lo && s.at[at] <= hi {
		return
	}
	next := -1
	for i, line := range s.at {
		if line >= lo && line <= hi && (next < 0 || by < 0) {
			next = i // the first shown going down, the last going up
		}
	}
	if next >= 0 && next != at {
		m.open(m.side[next])
	}
}

// sidePlace draws the selection at the top, middle or bottom of a sidebar
// taller than its pane, as zt, zz and zb do among the rows.
func (m *Model) sidePlace(where string) {
	s := &m.sideScroll
	at := m.sideAt()
	if s.lines <= s.height || at < 0 || at >= len(s.at) || !strings.Contains("tzb", where) || len(where) != 1 {
		return
	}
	line := s.at[at]
	switch where {
	case "t":
		s.top = line - 1 // the line above holds the count of what is hidden
	case "z":
		s.top = line - s.height/2
	default:
		s.top = line - s.height + 2
	}
	s.top, s.pinned = max(0, min(s.top, s.lines-s.height)), true
}

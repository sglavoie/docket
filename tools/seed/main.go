// Command seed fills a fresh database with a large, plausible outline for
// trying Docket under load: dozens of projects, thousands of tasks, a year of
// history. Everything goes through store.Commit, so the log, the stamps and
// the ages the sidebar reads are what real use would leave.
//
//	go run ./tools/seed -db dev.db -tasks 6000
//
// The Inbox opens with a row for each kind of address `gl` opens, and one
// linked to another. Recent use is laid over the outline: priorities and
// estimates as tag values, edits that change no state, notes of where work
// was left off, tasks held up by linked work, picks done today, picks
// carried from earlier days, tasks picked on several days and never
// started, and two keystones with work held up behind them, one of them
// borrowing a deadline from the work behind it. It refuses a database that already holds rows. The same -seed gives the
// same outline, with dates relative to today.
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
)

const day = 24 * time.Hour

// The fixed rows the outline expects, as the TUI would create them.
const (
	inboxID   = "inbox"
	filtersID = "filters"
	fixedPos  = "0"
)

var projectNames = []string{
	"docket-rewrite", "blog", "tax-2026", "homelab", "kitchen-reno", "garden",
	"japan-trip", "thesis", "bike-maintenance", "learn-rust", "photo-archive",
	"newsletter", "side-hustle", "wedding-gifts", "car-lease", "home-insurance",
	"podcast", "dotfiles", "health", "running-plan", "piano", "book-club",
	"client-acme", "client-globex", "client-initech", "conference-talk",
	"open-source", "kids-school", "moving-out", "budget-2027", "reading-list",
	"woodworking", "nas-upgrade", "website-redesign", "job-search", "spanish",
	"family-reunion", "camping-gear", "music-production", "board-games",
	"aquarium", "cookbook", "volunteering", "chess", "3d-printing",
	"retirement-plan", "attic-cleanup", "solar-panels", "keyboard-build",
	"mentoring", "grant-application", "research-paper", "game-jam",
}

// projectColors are given to every fifth project, in turn.
var projectColors = []string{
	"teal", "orange", "purple", "green", "pink", "#3fa7c4", "yellow", "red", "blue", "brown",
}

var headings = []string{
	"Backlog:", "Next up:", "Design:", "Research:", "Admin:", "Errands:",
	"Ideas:", "Bugs:", "Writing:", "Purchases:", "Follow-ups:", "Someday:",
	"Planning:", "Infrastructure:", "Notes:", "Review:",
}

var verbs = []string{
	"Write", "Review", "Call", "Email", "Fix", "Draft", "Order", "Book",
	"Compare", "Research", "Schedule", "Clean", "Update", "Refactor", "Test",
	"Plan", "Read", "Sketch", "Measure", "Replace", "Back up", "Pay",
	"Renew", "Ask about", "Sort out", "Prototype", "Document", "Benchmark",
	"Cancel", "Pick up", "Return", "Configure", "Migrate", "Outline",
	"Finish", "Check", "Install", "Print", "Submit", "Archive",
}

var objects = []string{
	"the quarterly report", "dentist appointment", "flight options",
	"router firmware", "invoice #4417", "garage shelves", "the intro chapter",
	"sync conflict handling", "backup script", "insurance renewal",
	"birthday present", "grocery list", "landlord about the heater",
	"slides for Thursday", "kitchen faucet", "database migration",
	"cover letter", "tyre pressure", "passport photos", "fence quote",
	"CI pipeline", "the onboarding doc", "the budget spreadsheet",
	"library books", "SSL certificates", "the sidebar layout",
	"recipe for Sunday", "fertiliser for the lawn", "meeting notes",
	"the API contract", "chimney inspection", "hotel in Kyoto",
	"camera lens", "the release checklist", "parking permit",
	"bank statement", "the grant budget", "keyboard switches",
	"tax receipts", "school forms", "monitor arm", "the test fixtures",
	"water filter", "the reading notes", "logo variants", "smoke detectors",
	"vacation photos", "the conference abstract", "pull request #212",
	"old hard drives", "the pricing page", "gym membership",
}

var details = []string{
	"before the deadline", "with Sam", "for next week", "again",
	"properly this time", "v2", "and the spare", "for mum", "draft 3",
	"if time allows", "from scratch", "per the spec", "after lunch",
	"in the shed", "by phone", "online", "with receipts", "",
	"", "", "", "", "", "",
}

var noteLines = []string{
	"Ref: see the thread from last month", "Budget is about 300",
	"Ask for the corporate rate", "Blocked until the parts arrive",
	"Two options: rent or buy", "Model number is on the back",
	"Remember to keep the receipt", "Last done in spring",
	"Prefer the morning slot", "Link is in the shared folder",
}

var tags = []string{
	"home", "work", "errands", "phone", "computer", "deep", "quick",
	"money", "health", "family", "waiting-on", "someday", "admin", "outside",
}

var contexts = []string{"home", "office", "phone", "town", "computer"}

// row is a row to write: its insert at created, and later its state change.
type row struct {
	id, parent, pos string
	fields          map[string]string // written with the insert
	created         int64
	state           string // written at changed, when set
	changed         int64
	edits           []edit // later writes that leave the state alone
}

// edit is one field written after the row was made.
type edit struct {
	at           int64
	field, value string
}

type gen struct {
	r     *rand.Rand
	now   time.Time
	start int64 // when the history begins
	end   int64 // the last moment the project being built was touched
	rows  []*row
	n     int
	tasks int
}

func (g *gen) id() string {
	g.n++
	return fmt.Sprintf("seed%06d", g.n)
}

func (g *gen) pick(xs []string) string { return xs[g.r.IntN(len(xs))] }

func (g *gen) chance(p float64) bool { return g.r.Float64() < p }

// between returns a moment uniformly between a and the end of the project
// being built.
func (g *gen) between(a int64) int64 {
	if a >= g.end {
		return g.end
	}
	return a + g.r.Int64N(g.end-a)
}

func (g *gen) dayOffset(d int) string {
	return g.now.Add(time.Duration(d) * day).Format("2006-01-02")
}

func (g *gen) title() string {
	t := g.pick(verbs) + " " + g.pick(objects)
	if d := g.pick(details); d != "" {
		t += " " + d
	}
	return t
}

func (g *gen) add(parent, pos string, created int64, fields map[string]string) *row {
	r := &row{id: g.id(), parent: parent, pos: pos, fields: fields, created: created}
	g.rows = append(g.rows, r)
	return r
}

// task adds one task under parent, sometimes with subtasks and a note.
func (g *gen) task(parent, pos string, after int64, depth int) {
	created := g.between(after)
	l := sigil.Line{Text: g.title()}
	// The older a task, the likelier it is closed by now.
	age := float64(g.now.UnixMilli()-created) / float64(g.now.UnixMilli()-g.start)
	if g.chance(0.25 + 0.7*age) {
		l.State = sigil.Done
		if g.chance(0.15) {
			l.State = sigil.Canceled
		}
	} else {
		switch x := g.r.Float64(); {
		case x < 0.72:
			l.State = sigil.Open
		case x < 0.82:
			l.State = sigil.Doing
		case x < 0.92:
			l.State = sigil.Waiting
		default:
			l.State = sigil.Parked
		}
	}
	if g.chance(0.05) {
		l.Flag = true
	}
	if g.chance(0.06) {
		// Mostly ahead; now and then one slips past.
		d := 2 + g.r.IntN(120)
		if g.chance(0.04) {
			d = -g.r.IntN(20)
		}
		l.Due = g.dayOffset(d)
	}
	if g.chance(0.04) && !l.Closed() {
		l.Start = g.dayOffset(1 + g.r.IntN(40))
	}
	if g.chance(0.025) {
		l.Every = g.pick([]string{"1w", "2w", "1m", "3m", "1y"})
		if l.Due == "" {
			l.Due = g.dayOffset(g.r.IntN(30))
		}
	}
	if g.chance(0.35) {
		n := 1 + g.r.IntN(2)
		for range n {
			l.Tags = append(l.Tags, g.pick(tags))
		}
		sort.Strings(l.Tags)
		l.Tags = compact(l.Tags)
	}
	if g.chance(0.2) {
		l.Context = g.pick(contexts)
	}
	f := l.Fields()
	f[sigil.FieldState] = ""
	r := g.add(parent, pos, created, f)
	r.state = l.State
	// Work still to do has mostly been looked at lately; closed work
	// changed state some time after it was made.
	r.changed = g.between(created)
	if !l.Closed() && g.chance(0.75) {
		r.changed = max(r.changed, g.between(created), g.between(created), g.between(created))
	}
	g.tasks++

	kid := ""
	if depth < 2 && g.chance(0.12) {
		for range 1 + g.r.IntN(5) {
			kid = outline.Between(kid, "")
			g.task(r.id, kid, created, depth+1)
		}
	}
	if g.chance(0.05) {
		kid = outline.Between(kid, "")
		g.add(r.id, kid, g.between(created), map[string]string{sigil.FieldText: g.pick(noteLines)})
	}
}

func compact(xs []string) []string {
	out := xs[:0]
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// build makes the outline. dir is the folder the database is in, which a
// seeded link opens.
func (g *gen) build(projects, target int, dir string) {
	start := g.now.Add(-400 * day).UnixMilli()
	g.start, g.end = start, g.now.UnixMilli()
	g.add("", fixedPos, start, map[string]string{sigil.FieldText: "Inbox"})
	g.add("", fixedPos, start, map[string]string{sigil.FieldText: "Filters"})
	g.rows[0].id, g.rows[1].id = inboxID, filtersID

	names := append([]string(nil), projectNames...)
	g.r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	for len(names) < projects {
		names = append(names, fmt.Sprintf("project-%d", len(names)+1))
	}
	names = names[:projects]

	perProject := target * 6 / (projects * 5) // quiet projects are a third the size
	pos := fixedPos
	for i, name := range names {
		pos = outline.Between(pos, "")
		// A quarter of the projects have gone quiet: nothing in them has
		// changed for days or months, and they are smaller.
		g.end = g.now.UnixMilli()
		quiet := g.chance(0.25)
		if quiet {
			g.end = g.now.Add(-time.Duration(3+g.r.IntN(120)) * day).UnixMilli()
		}
		created := g.between(start)
		p := g.add("", pos, created, map[string]string{sigil.FieldText: name})
		switch {
		case i%9 == 4:
			p.state, p.changed = sigil.Parked, g.between(created)
		case i%13 == 6:
			p.state, p.changed = sigil.Done, g.between(created)
		case i%17 == 11:
			p.state, p.changed = sigil.Canceled, g.between(created)
		}
		// Every fifth project has a colour, a hex value among the names. It
		// draws on no randomness, so the rest of the outline is unchanged.
		if i%5 == 0 {
			p.fields[sigil.FieldColor] = projectColors[i/5%len(projectColors)]
		}
		if g.chance(0.1) {
			p.fields[sigil.FieldDue] = g.dayOffset(g.r.IntN(30) - 5)
		}
		// Some projects are big, some tiny.
		want := perProject/4 + g.r.IntN(perProject*7/4+1)
		if quiet {
			want /= 3
		}
		goal := g.tasks + want
		hpos := ""
		hs := append([]string(nil), headings...)
		g.r.Shuffle(len(hs), func(i, j int) { hs[i], hs[j] = hs[j], hs[i] })
		hs = hs[:2+g.r.IntN(5)]
		for i, h := range hs {
			hpos = outline.Between(hpos, "")
			hrow := g.add(p.id, hpos, g.between(created), map[string]string{sigil.FieldText: h})
			// Each heading takes an uneven share of what is left.
			share := g.tasks + (goal-g.tasks)*(1+g.r.IntN(3))/(2*(len(hs)-i))
			if i == len(hs)-1 {
				share = goal
			}
			tpos := ""
			for g.tasks < share {
				tpos = outline.Between(tpos, "")
				g.task(hrow.id, tpos, hrow.created, 1)
			}
		}
		// A few loose tasks straight under the project.
		for range g.r.IntN(6) {
			hpos = outline.Between(hpos, "")
			g.task(p.id, hpos, created, 1)
		}
	}

	// The Inbox: recent captures, not yet filed.
	g.end = g.now.UnixMilli()
	ipos, first := "", ""
	for range 30 + g.r.IntN(20) {
		ipos = outline.Between(ipos, "")
		if first == "" {
			first = ipos
		}
		g.task(inboxID, ipos, g.now.Add(-10*day).UnixMilli(), 2)
	}

	g.pickToday()
	// After the picks, which read every row before them.
	g.links(first, dir)
	g.lately()
	// After the links lately makes, so none of them holds a keystone up.
	g.keystones()
}

var resumeLines = []string{
	"Next: reproduce it with an expired token",
	"Stopped at step 3 of the checklist",
	"Waiting on the quote; then pick the cheaper one",
	"Next: compare the two drafts side by side",
	"Halfway through; the second half needs the receipts",
	"Next: call back after 2pm",
	"Left the notes in the shared folder",
	"Next: run the benchmark again on the fast machine",
}

// lately adds what recent use leaves on an outline: priorities and
// estimates, edits that change no state, notes of where work was left off,
// work held up by other work, a few picks done today and a few carried from
// earlier days. It draws on a randomness of its own, so the outline built
// before it is the same as without it.
func (g *gen) lately() {
	r := rand.New(rand.NewPCG(g.r.Uint64(), 1))
	chance := func(p float64) bool { return r.Float64() < p }
	now := g.now.UnixMilli()
	recent := func() int64 { return now - r.Int64N(14*day.Milliseconds()) }
	byID := map[string]*row{}
	for _, x := range g.rows {
		byID[x.id] = x
	}
	project := func(x *row) string {
		for x.parent != "" {
			x = byID[x.parent]
		}
		return x.id
	}
	open := map[string][]*row{} // each project's tasks still to do, in the order made
	var tasks []*row
	for _, x := range g.rows {
		if x.state == "" || x.parent == "" {
			continue
		}
		tasks = append(tasks, x)
		if x.state == sigil.Open || x.state == sigil.Doing || x.state == sigil.Waiting {
			open[project(x)] = append(open[project(x)], x)
		}
	}
	for _, x := range tasks {
		tags := strings.Fields(x.fields[sigil.FieldTags])
		if chance(0.08) {
			// A priority as a tag value, which :sort #p orders by.
			tags = append(tags, "p="+strconv.Itoa(1+r.IntN(3)))
			x.fields[sigil.FieldTags] = strings.Join(tags, " ")
		}
		todo := x.state == sigil.Open || x.state == sigil.Doing || x.state == sigil.Waiting
		if todo && chance(0.12) {
			// An estimate added lately: an edit that changes no state.
			est := append(slices.Clone(tags), "est="+strconv.Itoa(1+r.IntN(6))+"h")
			x.edits = append(x.edits, edit{recent(), sigil.FieldTags, strings.Join(est, " ")})
		}
		if (x.state == sigil.Doing && chance(0.4)) || (todo && chance(0.05)) {
			x.edits = append(x.edits, edit{recent(), "resume", resumeLines[r.IntN(len(resumeLines))]})
		}
	}
	// Work held up by other work: a later task points at an earlier one in
	// its project. Now and then the earlier one is finished already, or the
	// pointer is a note's, and neither is held up.
	links := 0
	for _, x := range tasks {
		mates := open[project(x)]
		if links >= 80 || len(mates) < 2 || !chance(0.04) {
			continue
		}
		to := mates[r.IntN(len(mates))]
		if to == x || x.fields["link"] != "" {
			continue
		}
		if chance(0.2) {
			to = tasks[r.IntN(len(tasks))] // often finished work: not held up
		}
		x.fields["link"] = to.id
		links++
	}
	// Closing times lean towards the present, so without this hundreds of
	// rows would read as finished today. They are spread over the week
	// before, leaving today's tally mostly to the picks below.
	midnight := time.Date(g.now.Year(), g.now.Month(), g.now.Day(), 0, 0, 0, 0, g.now.Location()).UnixMilli()
	parents := map[string]bool{}
	for _, x := range g.rows {
		parents[x.parent] = true
	}
	for _, x := range g.rows {
		if (x.state != sigil.Done && x.state != sigil.Canceled) || x.changed < midnight {
			continue
		}
		at := midnight - 1 - r.Int64N(7*day.Milliseconds())
		if !parents[x.id] && x.parent != "" {
			// With nothing under it, a row can be made earlier too, though
			// never before the row it is under.
			x.created = max(min(x.created, at), byID[x.parent].created)
		}
		x.changed = max(x.created, at)
	}
	// Today: the first picks are done already, and a few picks from earlier
	// days are carried, still to do.
	today := g.now.Format("2006-01-02")
	var picks []*row
	for _, x := range g.rows {
		if x.fields[sigil.FieldToday] == today {
			picks = append(picks, x)
		}
	}
	sort.Slice(picks, func(i, j int) bool { return picks[i].fields["todaypos"] < picks[j].fields["todaypos"] })
	for _, x := range picks[:min(3, len(picks))] {
		x.state, x.changed = sigil.Done, now-r.Int64N(3*time.Hour.Milliseconds())
	}
	carried := 0
	for _, x := range tasks {
		if carried == 3 || x.state != sigil.Open || x.fields[sigil.FieldToday] != "" || !chance(0.01) {
			continue
		}
		x.fields[sigil.FieldToday] = g.dayOffset(-1 - r.IntN(3))
		carried++
	}
	g.dodge(r, tasks, parents, midnight)
}

// dodge picks a few open tasks on several earlier days and never starts
// them, so /dodged has rows to show: each is picked on three to six days of
// the last three weeks, and all but one are unpicked again on the evening
// of their last pick; that one is carried into Today still.
func (g *gen) dodge(r *rand.Rand, tasks []*row, parents map[string]bool, midnight int64) {
	const dodged = 6
	n := 0
	for _, i := range r.Perm(len(tasks)) {
		if n == dodged {
			return
		}
		x := tasks[i]
		if x.state != sigil.Open || parents[x.id] || x.parent == inboxID || x.fields[sigil.FieldToday] != "" {
			continue
		}
		back := r.Perm(21)[:3+r.IntN(4)]
		sort.Sort(sort.Reverse(sort.IntSlice(back)))
		morning := func(b int) int64 {
			return midnight - int64(b+1)*day.Milliseconds() + 8*time.Hour.Milliseconds()
		}
		// Made before its first pick, and never closed since.
		if x.created >= morning(back[0]) || x.changed >= morning(back[0]) {
			continue
		}
		var at int64
		for _, b := range back {
			at = morning(b) + r.Int64N(8*time.Hour.Milliseconds())
			x.edits = append(x.edits, edit{at, sigil.FieldToday, g.dayOffset(-b - 1)})
		}
		if n > 0 {
			x.edits = append(x.edits, edit{at + 2*time.Hour.Milliseconds(), sigil.FieldToday, ""})
		}
		n++
	}
}

// links heads the Inbox with a row for each address `gl` opens: a web page,
// a folder, a file at a line and one from the home folder, then a row linked
// to another, which `gl` follows. A Mail link is left out: one made up names
// no message, and Mail says it cannot open it. They draw on no randomness,
// so the rest of the outline is unchanged.
func (g *gen) links(before, dir string) {
	texts := []string{
		"Read the Go release notes https://go.dev/doc/devel/release",
		"Tidy the folder this database is in " + dir,
		"Fix the first rule in " + filepath.Join(dir, "SPEC.md") + ":10",
		"Sort out ~/Downloads",
	}
	at := g.now.Add(-time.Hour).UnixMilli()
	pos := ""
	var target string
	for i, text := range texts {
		pos = outline.Between(pos, before)
		r := g.add(inboxID, pos, at, map[string]string{sigil.FieldText: text})
		r.state, r.changed = sigil.Open, at
		if i == 0 {
			target = r.id
		}
	}
	pos = outline.Between(pos, before)
	r := g.add(inboxID, pos, at, map[string]string{
		sigil.FieldText: "Follow the link to the release notes task",
		"link":          target,
	})
	r.state, r.changed = sigil.Open, at
}

// keystones adds work held up behind two tasks, so /keystone has rows to
// show. Signing off the launch budget holds up five tasks, two of them only
// through others and one in a second project, so its cue names both
// projects; renewing the passport holds up three in its own project, so its
// cue names none. They go at the foot of the first two active projects and
// draw on no randomness, so the rest of the outline is unchanged.
func (g *gen) keystones() {
	var active []*row
	last := map[string]string{} // each row's last child position
	for _, x := range g.rows {
		if x.parent == "" && x.state == "" && x.id != inboxID && x.id != filtersID {
			active = append(active, x)
		}
		last[x.parent] = max(last[x.parent], x.pos)
	}
	if len(active) < 2 {
		return
	}
	at := g.now.Add(-3 * day).UnixMilli()
	ids := map[string]string{}
	made := map[string]*row{}
	heading := func(project *row, text string) string {
		pos := outline.Between(last[project.id], "")
		last[project.id] = pos
		return g.add(project.id, pos, at, map[string]string{sigil.FieldText: text}).id
	}
	// Each task is added after the one it waits on, by name.
	tasks := func(parent string, rows [][2]string) {
		for _, t := range rows {
			pos := outline.Between(last[parent], "")
			last[parent] = pos
			f := map[string]string{sigil.FieldText: t[0]}
			if t[1] != "" {
				f["link"] = ids[t[1]]
			}
			r := g.add(parent, pos, at, f)
			r.state, r.changed = sigil.Open, at
			ids[t[0]] = r.id
			made[t[0]] = r
		}
	}
	launch := heading(active[0], "Launch:")
	tasks(launch, [][2]string{
		{"Sign off the launch budget", ""},
		{"Order the demo hardware", "Sign off the launch budget"},
		{"Book the venue", "Sign off the launch budget"},
		{"Install the demo hardware", "Order the demo hardware"},
		{"Send the invitations", "Book the venue"},
	})
	// The invitations go out in four days, after a day of booking the
	// venue, so the budget borrows a deadline three days away.
	made["Send the invitations"].fields[sigil.FieldDue] = g.dayOffset(4)
	made["Book the venue"].fields[sigil.FieldTags] = "est=1d"
	travel := heading(active[1], "Travel:")
	tasks(travel, [][2]string{
		{"Confirm the launch date with the press", "Sign off the launch budget"},
		{"Renew the passport", ""},
		{"Apply for the visa", "Renew the passport"},
		{"Book the flights", "Apply for the visa"},
		{"Reserve the hotel", "Book the flights"},
	})
}

// pickToday picks a dozen open tasks for today, in order.
func (g *gen) pickToday() {
	today := g.now.Format("2006-01-02")
	tpos := ""
	picked := 0
	for _, i := range g.r.Perm(len(g.rows)) {
		r := g.rows[i]
		if r.state != sigil.Open && r.state != sigil.Doing {
			continue
		}
		r.fields[sigil.FieldToday] = today
		tpos = outline.Between(tpos, "")
		r.fields["todaypos"] = tpos
		if picked++; picked == 12 {
			return
		}
	}
}

// commit writes the rows oldest moment first, one transaction per day, so the
// clock only ever moves forward and each row's ages are what they claim.
func commit(st *store.Store, rows []*row) (int, error) {
	type event struct {
		at  int64
		ops []outline.Op
	}
	var events []event
	for _, r := range rows {
		ops := []outline.Op{{Kind: outline.Insert, Row: r.id, Parent: r.parent, Pos: r.pos}}
		keys := make([]string, 0, len(r.fields))
		for k, v := range r.fields {
			if v != "" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: r.id, Field: k, Value: r.fields[k]})
		}
		events = append(events, event{r.created, ops})
		for _, e := range r.edits {
			events = append(events, event{e.at, []outline.Op{{Kind: outline.Set, Row: r.id, Field: e.field, Value: e.value}}})
		}
		if r.state != "" {
			events = append(events, event{r.changed, []outline.Op{
				{Kind: outline.Set, Row: r.id, Field: sigil.FieldState, Value: r.state},
				{Kind: outline.Set, Row: r.id, Field: sigil.FieldChanged, Value: strconv.FormatInt(r.changed, 10)},
			}})
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].at < events[j].at })

	total := 0
	for i := 0; i < len(events); {
		bucket := events[i].at / day.Milliseconds()
		at := events[i].at
		var ops []outline.Op
		for ; i < len(events) && events[i].at/day.Milliseconds() == bucket; i++ {
			ops = append(ops, events[i].ops...)
			at = events[i].at
		}
		if err := st.Commit(ops, at); err != nil {
			return total, err
		}
		total += len(ops)
	}
	return total, nil
}

func main() {
	path := flag.String("db", "dev.db", "database to fill; must hold no rows")
	tasks := flag.Int("tasks", 6000, "roughly how many tasks to make")
	projects := flag.Int("projects", 48, "how many projects to make")
	seed := flag.Uint64("seed", 1, "random seed")
	flag.Parse()

	st, err := store.Open(*path)
	if err != nil {
		fail(err)
	}
	defer st.Close()
	tree, err := st.Load()
	if err != nil {
		fail(err)
	}
	if len(tree.Children("")) > 0 {
		fail(fmt.Errorf("%s already holds an outline; remove it first", *path))
	}

	g := &gen{r: rand.New(rand.NewPCG(*seed, 0)), now: time.Now()}
	abs, err := filepath.Abs(*path)
	if err != nil {
		fail(err)
	}
	g.build(*projects, *tasks, filepath.Dir(abs))
	n, err := commit(st, g.rows)
	if err != nil {
		fail(err)
	}
	fmt.Printf("seeded %s: %d rows, %d tasks, %d projects, %d operations\n",
		*path, len(g.rows), g.tasks, *projects, n)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "seed:", strings.TrimSpace(err.Error()))
	os.Exit(1)
}

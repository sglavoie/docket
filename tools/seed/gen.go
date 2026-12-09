package main

import (
	"flag"
	"fmt"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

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

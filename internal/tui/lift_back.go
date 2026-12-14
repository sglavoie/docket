package tui

import (
	"strconv"
	"strings"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

// builtinQuery is the query a built-in filter reads.
func builtinQuery(name string) string {
	for _, f := range builtins {
		if f.Name == name {
			return f.Query
		}
	}
	return ""
}

// found is what a query finds flat over Projects, leaving the pane's place
// as it was.
func (m *Model) found(query string) []string {
	held := m.at
	defer func() { m.at = held }()
	m.at = place{query: query, flat: true}
	m.refilter()
	var ids []string
	for _, hit := range m.at.hits {
		if m.live(hit.id) {
			ids = append(ids, hit.id)
		}
	}
	return ids
}

// resumeToday lands on the only work in hand if it is already in Today.
// At launch the cursor can go straight there without changing the list.
func (m *Model) resumeToday() string {
	if m.at.list != kindToday || m.doing != 1 {
		return ""
	}
	for i, v := range m.vis {
		r := m.tree.Row(v.id)
		if r.Fields[sigil.FieldState] == sigil.Doing {
			m.cursor = i
			m.land()
			if note := r.Fields[fieldResume]; note != "" {
				return "Left off · " + note
			}
			break
		}
	}
	return ""
}

// sayOpening leads with the note on the resumed row, when there is one.
// It also says what slipped while away and what to take up when the
// cursor's row has no note.
func (m *Model) sayOpening() {
	var said []string
	note := m.resumeToday()
	if note != "" {
		said = append(said, note)
	}
	if back := m.lookBack(); back != "" {
		said = append(said, back)
	}
	days := m.awayDays()
	if days >= awayFrom {
		said = append(said, "away "+strconv.Itoa(days)+" days")
		if n := len(m.missed); n == 1 {
			said = append(said, "1 pick carried")
		} else if n > 1 {
			said = append(said, strconv.Itoa(n)+" picks carried")
		}
		if n := len(m.found(builtinQuery("slipping"))); n > 0 {
			said = append(said, strconv.Itoa(n)+keysIn(" slipping: `/slipping` lists them"))
		}
	}
	if note == "" {
		if doing := m.doingSays("left doing"); doing != "" {
			said = append(said, doing)
		} else if start := m.startHere(days >= awayFrom, said...); start != "" {
			said = append(said, start)
		}
	}
	m.msg = strings.Join(said, " · ")
	m.markSeen()
}

// awayDays is how many days have turned since the outline was last open on
// this machine, or 0 when that is not known.
func (m *Model) awayDays() int {
	seen, err := m.backend.Meta(metaSeen)
	if err != nil || seen == "" {
		return 0
	}
	then, err := time.ParseInLocation("2006-01-02", seen, m.today().Location())
	if err != nil {
		return 0
	}
	return m.daysBetween(then.UnixMilli(), m.now())
}

// markSeen notes that the outline is open today, once a day.
func (m *Model) markSeen() {
	if day := m.today().Format("2006-01-02"); day != m.seen {
		if m.backend.SetMeta(metaSeen, day) == nil {
			m.seen = day
		}
	}
}

// welcomeBack reads the work in hand back when the window has its focus
// again after a while away. With the cursor already on the work, the note
// leads. With nothing in hand, it names where to start. It says nothing
// over a message that something was not written, and nothing when there is
// nothing to take up.
func (m *Model) welcomeBack() {
	away := time.Duration(m.now()-m.blurred) * time.Millisecond
	if m.blurred == 0 || away < backAfter || failing(m.msg) {
		m.blurred = 0
		return
	}
	m.blurred = 0
	m.startRow = ""
	back := "back after " + awayFor(away)
	week := m.lookBack()
	if note := m.focusedResume(); note != "" {
		m.msg = "Left off · " + note + " · " + back
		if week != "" {
			m.msg += " · " + week
		}
		return
	}
	var said []string
	if week != "" {
		said = append(said, week)
	}
	if doing := m.doingSays("doing"); doing != "" {
		said = append(said, doing)
	} else if start := m.startHere(away >= 24*time.Hour, append([]string{back}, said...)...); start != "" {
		said = append(said, start)
	}
	if len(said) == 0 {
		return
	}
	m.msg = back + " · " + strings.Join(said, " · ")
}

// metaLookedBack is the Monday of the week whose look back was last said
// on this machine, so it is said once a week.
const metaLookedBack = "looked-back"

// lookBack says, once a week, what the week before finished: `last week:
// 23 done in 9 projects · busiest Tue`. It is said at the first launch of
// the week, or on first coming back to a window left open into it. A week
// that finished nothing says nothing, and nothing counts weeks in a row.
func (m *Model) lookBack() string {
	today := m.today()
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	week := monday.Format("2006-01-02")
	if m.lookedBack == week {
		return ""
	}
	m.lookedBack = week
	if said, err := m.backend.Meta(metaLookedBack); err != nil || said == week {
		return ""
	}
	if m.backend.SetMeta(metaLookedBack, week) != nil {
		return ""
	}
	from := monday.AddDate(0, 0, -7).Format("2006-01-02")
	done := 0
	var onDay [7]int
	projects := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		for _, kid := range m.tree.Children(id) {
			r := m.tree.Row(kid)
			if r.Deleted() || kid == filtersID {
				continue
			}
			if r.Fields[sigil.FieldState] == sigil.Done {
				if on := m.dayOf(m.changedAt(kid)); on >= from && on < week {
					done++
					day, _ := time.ParseInLocation("2006-01-02", on, today.Location())
					onDay[(int(day.Weekday())+6)%7]++
					if p := m.projectOf(kid); p != nil && p.ID != inboxID && p.ID != kid {
						projects[p.ID] = true
					}
				}
			}
			walk(kid)
		}
	}
	walk("")
	if done == 0 {
		return ""
	}
	said := "last week: " + strconv.Itoa(done) + " done"
	switch n := len(projects); n {
	case 0:
	case 1:
		said += " in 1 project"
	default:
		said += " in " + strconv.Itoa(n) + " projects"
	}
	busiest, days := 0, 0
	for i, n := range onDay {
		if n > 0 {
			days++
		}
		if n > onDay[busiest] {
			busiest = i
		}
	}
	if days > 1 {
		said += " · busiest " + monday.AddDate(0, 0, busiest).Format("Mon")
	}
	return said
}

// awayFor spells a time away as 25m, 2h10m or, from a day, 3d.
func awayFor(d time.Duration) string {
	if d >= 24*time.Hour {
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	}
	return duration(d.Minutes())
}

// staleHint is what Stale says when nothing else is to be said: a list
// this long is a weight, and parking it all is one undo away.
const staleHint = ":all, then $p parks every row here · u brings them back"

// slippingHint is what /slipping says when it is opened holding rows: every
// row there says something of its own under the cursor, so the way to set
// the list down is said once, on arriving. An alarm that stands every day
// is soon not read, and putting the days off is one undo away.
const slippingHint = "`:all`, then `7 Ctrl+A` puts each day here off a week · `.` again · `u` brings them back"

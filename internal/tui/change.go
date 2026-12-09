package tui

import (
	"encoding/json"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// history is the undo and redo stacks as they are kept between sessions.
// They belong to this machine: each step undoes a change made here.
type history struct {
	Undo, Redo [][]outline.Op
}

func (m *Model) keepHistory() {
	if n := len(m.undo); n > undoDepth {
		m.undo = m.undo[n-undoDepth:]
	}
	if b, err := json.Marshal(history{m.undo, m.redo}); err == nil {
		_ = m.backend.SetMeta(metaHistory, string(b))
	}
}

// picksLeft is Today's sidebar count: its picks not yet closed.
func (m *Model) picksLeft() int {
	for _, e := range m.side {
		if e.kind == kindToday {
			return e.count
		}
	}
	return 0
}

// sayDayDone marks a day's work as it is done. A change the user made that
// finishes rows says how many the day has finished, as `3 done today`; one
// that closes the last open pick says so, once. An undo, a sync pass or the
// day turning over says nothing. An unlocked cue leads the ordinary Today
// handoff.
func (m *Model) sayDayDone(left, done int, picksBefore, readyBefore map[string]bool) {
	if !m.recorded {
		return
	}
	c := m.closing
	remaining := m.picksLeft()
	if cue := m.unlockCue(readyBefore); cue != "" {
		m.at.nextToday = ""
		if m.msg == "" {
			m.msg = "Done"
		}
		m.msg += " · " + cue
		if left > 0 && remaining == 0 && len(m.lists[kindToday]) > 0 {
			m.msg += " · every Today pick closed"
		}
		if len(c.rows) == 1 && c.doing {
			m.msg += " · " + m.completionTime(c.since, c.line, false)
		}
		return
	}
	handoff := false
	if m.at.list == kindToday {
		for id := range c.rows {
			if picksBefore[id] {
				m.at.nextToday = m.nextTodayAfter(m.current())
				handoff = remaining > 0
				break
			}
		}
	}
	if m.msg != "" {
		return
	}
	var timing string
	if len(c.rows) == 1 && c.doing {
		timing = m.completionTime(c.since, c.line, !handoff)
	}
	if handoff {
		if remaining == m.waitPicks {
			m.msg = "Done · Only waiting picks left"
		} else {
			m.msg = "Done · " + strconv.Itoa(remaining) + " left"
			if next := m.at.nextToday; next != "" {
				m.msg += " · Next › " + m.named(next)
			}
		}
		if timing != "" {
			m.msg += " · " + timing
		}
		return
	}
	tally := ""
	if m.doneToday > done {
		tally = strconv.Itoa(m.doneToday) + " done today"
	}
	var said []string
	if timing != "" {
		said = append(said, timing)
	}
	if left > 0 && remaining == 0 && len(m.lists[kindToday]) > 0 {
		said = append(said, "today is done: every pick is closed")
		m.startRise()
	}
	if tally != "" {
		said = append(said, tally)
	}
	m.msg = strings.Join(said, " · ")
}

// sayDoing counts the rows in hand when a change sets one more doing, after
// anything a left-off note said. It asks nothing and changes nothing.
func (m *Model) sayDoing() {
	if !m.closing.started || m.doing < 2 || failing(m.msg) {
		return
	}
	said := strconv.Itoa(m.doing) + keysIn(" rows doing: `/$doing` lists them")
	// The work put down for it is named when nothing says where it stands.
	// One such row is named in place of the way to list them all.
	if bare := m.bareBut(m.closing.starts); len(bare) == 1 {
		said = strconv.Itoa(m.doing) + " rows doing · " + m.named(bare[0]) + keysIn(" has no left-off note · select it, then `R`")
	} else if len(bare) > 1 {
		said += " · " + strconv.Itoa(len(bare)) + keysIn(" have no left-off note · `R` on each")
	}
	if m.msg != "" {
		said = m.msg + " · " + said
	}
	m.msg = said
}

// closing gathers the rows a key's recorded changes closed as done, and,
// for a row that was doing, when it went doing. It also notes a row set
// doing that was not.
type closing struct {
	rows          map[string]bool
	prerequisites map[string]bool // rows that could have blocked a successor before this change
	doing         bool
	since         int64
	line          sigil.Line
	started       bool
	starts        map[string]bool // the rows set doing that were not
	put           map[string]bool // the rows taken off doing, to wait or for later
	dued          map[string]bool // the rows given a deadline, or another one
}

// note reads one recorded group: a row set done that was not done before.
// Its inverse holds what the row was, before its changed was restamped.
func (c *closing) note(m *Model, ops, inv []outline.Op) {
	before := map[[2]string]string{}
	for i := len(inv) - 1; i >= 0; i-- {
		// The first op on a field is undone last: its inverse holds the
		// value the field had before the group.
		if op := inv[i]; op.Kind == outline.Set {
			if _, ok := before[[2]string{op.Row, op.Field}]; !ok {
				before[[2]string{op.Row, op.Field}] = op.Value
			}
		}
	}
	for _, op := range ops {
		state, ok := before[[2]string{op.Row, sigil.FieldState}]
		if op.Kind == outline.Set && op.Field == sigil.FieldState && op.Value == sigil.Doing && ok && state != sigil.Doing {
			c.started = true
			if c.starts == nil {
				c.starts = map[string]bool{}
			}
			c.starts[op.Row] = true
		}
		if op.Kind == outline.Set && op.Field == sigil.FieldState && ok && state == sigil.Doing &&
			(op.Value == sigil.Open || op.Value == sigil.Waiting || op.Value == sigil.Parked) {
			if c.put == nil {
				c.put = map[string]bool{}
			}
			c.put[op.Row] = true
		}
		if was, had := before[[2]string{op.Row, sigil.FieldDue}]; op.Kind == outline.Set && op.Field == sigil.FieldDue &&
			op.Value != "" && had && was != op.Value {
			if c.dued == nil {
				c.dued = map[string]bool{}
			}
			c.dued[op.Row] = true
		}
		if op.Kind != outline.Set || op.Field != sigil.FieldState || op.Value != sigil.Done || !ok || state == sigil.Done || c.rows[op.Row] {
			continue
		}
		if c.rows == nil {
			c.rows = map[string]bool{}
		}
		c.rows[op.Row] = true
		if state != "" && state != sigil.Canceled {
			if c.prerequisites == nil {
				c.prerequisites = map[string]bool{}
			}
			c.prerequisites[op.Row] = true
		}
		r := m.tree.Row(op.Row)
		c.doing = state == sigil.Doing && r != nil
		if c.doing {
			c.since = r.Created
			if n, err := strconv.ParseInt(before[[2]string{op.Row, sigil.FieldChanged}], 10, 64); err == nil {
				c.since = n
			}
			c.line = sigil.FromFields(r.Fields)
		}
	}
}

// apply runs ops against the tree and returns the group that undoes them,
// newest first. A failure leaves the tree as it was.
func (m *Model) apply(ops []outline.Op) ([]outline.Op, error) {
	now := m.now()
	inv := make([]outline.Op, 0, len(ops))
	for _, op := range ops {
		undo, err := m.tree.Apply(op, now)
		if err != nil {
			for _, u := range inv {
				_, _ = m.tree.Apply(u, now)
			}
			return nil, err
		}
		inv = append([]outline.Op{undo}, inv...)
	}
	return inv, nil
}

// save stores an applied group. If it cannot be stored the group is taken
// back out of the tree, so memory never holds what the disk does not.
func (m *Model) save(ops, inv []outline.Op) bool {
	err := m.backend.Commit(ops, m.now())
	if err == nil {
		m.notePicks(ops)
		// The write may have found another window's changes.
		m.refresh()
		return true
	}
	now := m.now()
	for _, u := range inv {
		_, _ = m.tree.Apply(u, now)
	}
	m.msg = "not saved, nothing changed: " + err.Error()
	return false
}

// record stores an applied group and makes it the next undo step.
func (m *Model) record(ops, inv []outline.Op) bool {
	if !m.save(ops, inv) {
		return false
	}
	m.recorded = true
	m.closing.note(m, ops, inv)
	m.noteChange(ops)
	if m.undoGroup != nil {
		m.undoGroup = append(inv, m.undoGroup...)
		m.redo = nil
		return true
	}
	m.undo = append(m.undo, inv)
	m.redo = nil
	m.keepHistory()
	return true
}

func (m *Model) do(ops ...outline.Op) bool {
	// A row taken up again reads back where its work was left off, and
	// what to check before it is delivered.
	note := ""
	for _, op := range ops {
		if r := m.tree.Row(op.Row); op.Kind == outline.Set && op.Field == sigil.FieldState && op.Value == sigil.Doing &&
			r != nil && r.Fields[sigil.FieldState] != sigil.Doing {
			var said []string
			if left := r.Fields[fieldResume]; left != "" {
				said = append(said, "left off: "+left)
			}
			if check := r.Fields[fieldCheck]; check != "" {
				said = append(said, "check: "+check)
			}
			if len(said) > 0 {
				note = strings.Join(said, " · ")
			}
		}
	}
	inv, err := m.apply(ops)
	if err != nil {
		m.msg = err.Error()
		return false
	}
	if !m.record(ops, inv) {
		return false
	}
	if note != "" {
		m.resumed = note
	}
	return true
}

// writeResume keeps, changes or takes off the note of where a row's work
// was left off, as one undo step.
func (m *Model) writeResume(id, note string) {
	if !m.live(id) {
		return
	}
	note = strings.Join(strings.Fields(note), " ")
	had := m.tree.Row(id).Fields[fieldResume]
	if note == had {
		return
	}
	if m.do(outline.Op{Kind: outline.Set, Row: id, Field: fieldResume, Value: note}) {
		switch {
		case note == "":
			m.msg = "left-off note taken off"
		case had == "":
			m.msg = "noted where it was left off"
		default:
			m.msg = "left-off note changed"
		}
	}
}

// replay moves one step between the undo and redo stacks.
func (m *Model) replay(from, to *[][]outline.Op, verb string) {
	if len(*from) == 0 {
		m.msg = "nothing to " + verb
		return
	}
	cur := m.current()
	group := (*from)[len(*from)-1]
	priorState := ""
	if row := m.tree.Row(group[0].Row); row != nil {
		priorState = row.Fields[sigil.FieldState]
	}
	inv, err := m.apply(group)
	if err != nil {
		m.msg = err.Error()
		return
	}
	if !m.save(group, inv) {
		m.rebuild()
		return
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, inv)
	m.at.nextToday = ""
	m.keepHistory()
	m.rebuild()
	m.seek(group[len(group)-1].Row)
	m.msg = m.describeReplay(verb, group, priorState)
	m.lightReplayed(group)
	if m.at.list == kindToday {
		for _, op := range group {
			if op.Field == fieldTodayPos {
				m.seek(cur)
				break
			}
		}
	}
}

// lightReplayed lights the rows an undo or redo changed, as a copy lights
// what it took, so what came back is seen and not only read: a row brought
// back with the rows beneath it, and a row changed. A row it took away has
// nothing left to light.
func (m *Model) lightReplayed(group []outline.Op) {
	if flashFor == 0 {
		return
	}
	lit := map[string]bool{}
	for _, op := range group {
		if !m.live(op.Row) {
			continue
		}
		lit[op.Row] = true
		if op.Field == outline.FieldDeleted {
			for _, kid := range m.under(op.Row) {
				lit[kid] = true
			}
		}
	}
	if len(lit) == 0 {
		return
	}
	m.flashed = lit
	m.pendingCmd = tea.Batch(m.pendingCmd, m.startFlash())
}

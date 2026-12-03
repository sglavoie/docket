package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"github.com/sglavoie/docket/internal/store"
)

// A task picked for Today day after day and never started is not short of
// time: it is too big or too vague to begin. The log knows it, since every
// pick and every start is kept there, so the outline names such a row,
// dodged, and points at the first step that would make it startable.
//
// The days each row was picked, and whether it was ever set doing, are read
// from the log once, away from the keys, and kept in memory; each change
// saved from here adds to them, and a read of the outline written elsewhere
// reads the log again. The log only grows, so what is read is added to what
// is known and nothing is taken away.

// dodgeDays is how many days a task is picked, without ever being started,
// before it is dodged.
const dodgeDays = 3

// Logger is a backend that can read back the values the log has set on
// fields. The store is one; a backend that is not knows nothing of the
// days a row was picked, and calls no row dodged.
type Logger interface {
	Writes(fields ...string) ([]store.Write, error)
}

// pickings is what the log says of one row's picks: the days it was picked
// for Today, and whether it was ever set doing.
type pickings struct {
	days    map[string]bool
	started bool
}

// picksMsg is the picks and starts read from the log.
type picksMsg struct{ writes []store.Write }

// askPicks reads every pick and start from the log, away from the keys.
func (m *Model) askPicks() {
	l, ok := m.backend.(Logger)
	if !ok {
		return
	}
	m.picksIO, m.picksSent = func() tea.Msg {
		writes, _ := l.Writes(sigil.FieldToday, sigil.FieldState, sigil.FieldChanged, sigil.FieldTags)
		return picksMsg{writes}
	}, false
}

// picksCmd hands the program a read of the log that has begun, once.
func (m *Model) picksCmd() tea.Cmd {
	if m.picksIO == nil || m.picksSent {
		return nil
	}
	m.picksSent = true
	return m.picksIO
}

// picksDone adds what the log said to what is known, and reads the pane
// again, since a filter may ask which rows are dodged.
func (m *Model) picksDone(msg picksMsg) {
	m.picksIO, m.picksSent = nil, false
	// The whole log is read again, so each run starts over; a pair already
	// known stays known once.
	m.runs = nil
	for _, w := range msg.writes {
		m.notePick(w.Row, w.Field, w.Value)
		m.noteTimed(w.Row, w.Field, w.Value)
	}
	if m.at.query != "" && m.edit == nil {
		cur := m.current()
		m.refilter()
		m.rebuild()
		m.seek(cur)
	}
}

// notePicks adds the picks and starts of a saved group to what is known.
func (m *Model) notePicks(ops []outline.Op) {
	for _, op := range ops {
		if op.Kind == outline.Set {
			m.notePick(op.Row, op.Field, op.Value)
			m.noteTimed(op.Row, op.Field, op.Value)
		}
	}
}

// notePick adds one write to a row's picks, if it is a pick or a start.
func (m *Model) notePick(row, field, value string) {
	pick := field == sigil.FieldToday && value != ""
	start := field == sigil.FieldState && value == sigil.Doing
	if !pick && !start {
		return
	}
	if m.picks == nil {
		m.picks = map[string]*pickings{}
	}
	p := m.picks[row]
	if p == nil {
		p = &pickings{days: map[string]bool{}}
		m.picks[row] = p
	}
	if pick {
		p.days[value] = true
	}
	p.started = p.started || start
}

// dodgedDays is how many days a row was picked when it is dodged: an open
// task, picked on dodgeDays days or more, never set doing, with no task
// under it yet to make a first step of. It is 0 for any other row.
func (m *Model) dodgedDays(r *outline.Row, l sigil.Line) int {
	p := m.picks[r.ID]
	if p == nil || p.started || len(p.days) < dodgeDays || l.State != sigil.Open || m.taskUnder(r.ID) {
		return 0
	}
	return len(p.days)
}

// sayDodged says that a pick just made is one the row has had too often to
// be a matter of time, and names the act that would make it startable.
func (m *Model) sayDodged(ids []string) {
	if failing(m.msg) {
		return
	}
	var dodged []string
	days := 0
	for _, id := range ids {
		r := m.tree.Row(id)
		if r == nil {
			continue
		}
		if n := m.dodgedDays(r, sigil.FromFields(r.Fields)); n > 0 {
			dodged, days = append(dodged, id), n
		}
	}
	said := ""
	switch {
	case len(dodged) == 1:
		said = "picked on " + strconv.Itoa(days) + " days, never started: Enter, then o writes a smaller first step"
	case len(dodged) > 1:
		said = strconv.Itoa(len(dodged)) + keysIn(" rows picked on "+strconv.Itoa(dodgeDays)+" days or more, never started: `/dodged` lists them")
	default:
		return
	}
	if m.msg != "" {
		said = m.msg + " · " + said
	}
	m.msg = said
}

package tui

import (
	"strings"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// The context the user is in, set with `:context home`, is this machine's
// view state, as the folds are: it is not logged and does not sync.
// Outlines and lists show only the rows of that context, an outline with
// the rows above them, dimmed, to place them, as `:closed` leaves closed
// rows out; a filter names what it shows, so it still shows every row.
// "Start here" and Today's Next name only work that can be
// done here. It lasts until the day turns, since where the work is done
// changes from one day to the next.

// metaContext is the context set on this machine and the day it was set
// on, as `home 2026-12-03`.
const metaContext = "context"

// readContext takes up the context set on this machine today, and forgets
// one left from another day.
func (m *Model) readContext() {
	v, err := m.backend.Meta(metaContext)
	if err != nil || v == "" {
		return
	}
	name, day, _ := strings.Cut(v, " ")
	if day == m.today().Format("2006-01-02") {
		m.context, m.contextDay = name, day
		return
	}
	_ = m.backend.SetMeta(metaContext, "")
}

// expireContext forgets the context once the day it was set on has turned,
// and says so when nothing else is being said.
func (m *Model) expireContext() {
	if m.context == "" || m.contextDay == m.today().Format("2006-01-02") {
		return
	}
	name := m.context
	m.context, m.contextDay = "", ""
	_ = m.backend.SetMeta(metaContext, "")
	if m.msg == "" {
		m.msg = "context [" + name + "] ended with the day"
	}
}

// elsewhere reports a row not of the context the user is in. A row
// without a context takes its nearest ancestor's, so the steps of a
// `##home` task are home work too; a row with none, its own or above it,
// is not of the context either.
func (m *Model) elsewhere(id string) bool {
	if m.context == "" {
		return false
	}
	m.readHere()
	return !m.here.of[id]
}

// placesHere reports a row an outline keeps for the context: one of it, or
// one with a row of it below, which is kept to say where that row sits.
func (m *Model) placesHere(id string) bool {
	if m.context == "" {
		return true
	}
	m.readHere()
	return m.here.of[id] || m.here.above[id]
}

// hereRows is which rows are of the context and which have one below,
// read again only when a row or the context has changed (rule 5).
type hereRows struct {
	tree    *outline.Tree
	gen     uint64
	context string
	of      map[string]bool // of the context, by its own or an ancestor's
	above   map[string]bool // not of it, with a row of it below
}

// readHere walks the outline once for the context, when what it found
// can have changed.
func (m *Model) readHere() {
	if m.here.tree == m.tree && m.here.gen == m.tree.Gen() && m.here.context == m.context {
		return
	}
	h := hereRows{tree: m.tree, gen: m.tree.Gen(), context: m.context, of: map[string]bool{}, above: map[string]bool{}}
	var walk func(id, inherited string) bool
	walk = func(id, inherited string) bool {
		found := false
		for _, kid := range m.tree.Children(id) {
			r := m.tree.Row(kid)
			if r.Deleted() {
				continue
			}
			c := inherited
			if own := r.Fields[sigil.FieldContext]; own != "" {
				c = own
			}
			below := walk(kid, c)
			switch {
			case c == m.context:
				h.of[kid], found = true, true
			case below:
				h.above[kid], found = true, true
			}
		}
		return found
	}
	walk("", "")
	m.here = h
}

// hiddenRow reports a row an outline leaves out: closed while `:closed`
// hides closed rows, or neither of the context the user is in nor above
// a row of it.
func (m *Model) hiddenRow(id string) bool {
	r := m.tree.Row(id)
	if r == nil {
		return false
	}
	return m.hideClosed && sigil.FromFields(r.Fields).Closed() || !m.placesHere(id)
}

// hidesForContext reports a place whose rows the context leaves out, so
// an empty pane says why.
func (m *Model) hidesForContext() bool {
	if m.context == "" || m.at.query != "" {
		return false
	}
	if m.at.list != "" {
		for _, id := range m.at.rows {
			if m.live(id) && m.elsewhere(id) {
				return true
			}
		}
		return false
	}
	for _, id := range m.tree.Children(m.at.root) {
		if m.live(id) && !hiddenTop(id) && !m.placesHere(id) {
			return true
		}
	}
	return false
}

// setContext runs `:context`: with a name it sets where the user is until
// the day turns; alone it clears that, or says how to set one.
func (m *Model) setContext(args []string) {
	if len(args) > 1 {
		m.msg = keysIn("a context is one word, as `:context home`")
		return
	}
	if len(args) == 0 {
		if m.context == "" {
			m.msg = keysIn("name where you are, as `:context home`: only its rows are shown until the day turns")
			return
		}
		name := m.context
		if !m.saveContext("", "") {
			return
		}
		m.msg = "context [" + name + "] cleared: every context shown"
		return
	}
	name, ok := sigil.ParseContext(strings.TrimPrefix(args[0], "##"))
	if !ok {
		m.msg = keysIn("a context is one word, as `:context home`")
		return
	}
	if !m.saveContext(name, m.today().Format("2006-01-02")) {
		return
	}
	m.msg = "context [" + name + "] until the day turns: only its rows shown"
	if m.scan(); m.contextUse[name] == 0 {
		m.msg += keysIn(" · no row has it: `##" + name + "` gives one")
	}
}

// saveContext keeps the context on this machine, or says why it could not.
func (m *Model) saveContext(name, day string) bool {
	value := ""
	if name != "" {
		value = name + " " + day
	}
	if err := m.backend.SetMeta(metaContext, value); err != nil {
		m.msg = "not saved: " + err.Error()
		return false
	}
	m.context, m.contextDay = name, day
	// The pane is read again, so rows of another context leave it and a
	// row the last context left out comes back.
	m.vis, m.at.kept = nil, nil
	return true
}

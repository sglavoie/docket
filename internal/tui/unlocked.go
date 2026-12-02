package tui

import (
	"fmt"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

const fieldCompletion = "completion"

// unacknowledgedCompletion is read for an open, ready task. Older outlines
// have a changed time but no completion ID. Keep that time in the key so
// a completion from an older Docket build can still supersede an ack.
func (m *Model) unacknowledgedCompletion(row *outline.Row) string {
	id := row.Fields[fieldLink]
	prerequisite := m.tree.Row(id)
	if prerequisite == nil || prerequisite.Fields[sigil.FieldState] != sigil.Done || !m.live(id) {
		return ""
	}
	// Independent fields let acknowledgements of different completions
	// sync in any order, including from a device that has yet to see one.
	key := outline.FieldUnlockAckPrefix + id + "/" + prerequisite.Fields[fieldCompletion] + "/" + prerequisite.Fields[sigil.FieldChanged]
	if row.Fields[key] != "" {
		return ""
	}
	return key
}

func (m *Model) unlockTime(id string) int64 {
	return m.changedAt(m.tree.Row(id).Fields[fieldLink])
}

func (m *Model) acknowledgeUnlocks() {
	m.scan()
	var ops []outline.Op
	for _, id := range m.acting() {
		if key := m.unlocked[id]; key != "" {
			ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: key, Value: "1"})
		}
	}
	if len(ops) == 0 {
		m.msg = keysIn("no unlocked tasks here · `F unlocked` lists them")
		return
	}
	if m.do(ops...) {
		m.msg = "acknowledged " + rowCount(len(ops))
	}
}

// unlockCue speaks only for a dependency that cleared on this key.
func (m *Model) unlockCue(readyBefore map[string]bool) string {
	count, named := 0, ""
	here := m.current()
	allHere := true
	for prerequisite := range m.closing.prerequisites {
		for _, id := range m.pointers[prerequisite] {
			if m.unlocked[id] != "" && !readyBefore[id] {
				count++
				named = id
				allHere = allHere && prerequisite == here
			}
		}
	}
	if count == 0 {
		return ""
	}
	hint := keysIn("`F unlocked` lists them")
	if allHere {
		hint = keysIn("`gL` shows them")
	}
	if count == 1 {
		if allHere {
			hint = keysIn("`gL` follows it")
		} else {
			hint = keysIn("`F unlocked` lists it")
		}
		return "Unlocked › " + m.named(named) + " · " + hint
	}
	return fmt.Sprintf("%d tasks unlocked · %s", count, hint)
}

package tui

import (
	_ "embed"
	"strings"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

//go:embed tutor.txt
var tutorText string

// tutorDodged starts the tutorial's row that was picked on earlier days and
// never started. A pasted row has no past, so the tutor gives it one.
const tutorDodged = "This row was picked on three earlier days and never started"

// tutor uses the import reader and builder, independent of the current place.
func (m *Model) tutor() {
	if m.pasteUnder("", "", false, readPaste(tutorText), false, false) == 0 {
		return
	}
	roots := m.tree.Children("")
	id := roots[len(roots)-1]
	m.pastPicks(id)
	m.sideFocus, m.sideFrom = false, nil
	m.open(entry{kind: kindProject, id: id, label: "Welcome"})
	m.msg = keysIn("Welcome · work through these rows; `:help` is the reference")
}

// pastPicks gives the tutorial's dodged row its past: picked on each of the
// dodgeDays days before today, then unpicked, so it is dodged without
// waiting in Today. The picks join the tutorial's own undo step.
func (m *Model) pastPicks(root string) {
	row := ""
	var walk func(string)
	walk = func(id string) {
		for _, kid := range m.tree.Children(id) {
			if strings.HasPrefix(m.tree.Row(kid).Text(), tutorDodged) {
				row = kid
			}
			walk(kid)
		}
	}
	walk(root)
	if row == "" || len(m.undo) == 0 {
		return
	}
	var ops []outline.Op
	for back := dodgeDays; back >= 1; back-- {
		day := m.today().AddDate(0, 0, -back).Format("2006-01-02")
		ops = append(ops, outline.Op{Kind: outline.Set, Row: row, Field: sigil.FieldToday, Value: day})
	}
	ops = append(ops, outline.Op{Kind: outline.Set, Row: row, Field: sigil.FieldToday, Value: ""})
	inv, err := m.apply(ops)
	if err != nil || !m.save(ops, inv) {
		return
	}
	last := len(m.undo) - 1
	m.undo[last] = append(inv, m.undo[last]...)
	m.keepHistory()
}

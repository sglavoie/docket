package tui

import (
	"strconv"
	"strings"
)

// A link says one task waits on another. When a chain of them comes back
// round, no task in it can become ready while the loop holds, and nothing
// else says so: each only reads as blocked. A loop is derived in the scan
// from the links of the tasks still to do, and nothing is stored.

// findLoops marks the tasks still to do, out of parked work, whose links
// lead back to themselves through tasks still to do. A row has one link, so
// each walk is a path that ends at a row that waits on nothing, at a row an
// earlier walk read, or back on itself; every row is read once. A task that
// feeds a loop waits on it but is not in it.
func (s *scanning) findLoops() {
	const walking, read = 1, 2
	state := make(map[string]int8, len(s.doable))
	for id := range s.doable {
		var path []string
		at := id
		for s.doable[at] && state[at] == 0 {
			state[at] = walking
			path = append(path, at)
			at = s.tree.Row(at).Fields[fieldLink]
		}
		if state[at] == walking {
			for i := len(path) - 1; ; i-- {
				s.looped[path[i]] = true
				if path[i] == at {
					break
				}
			}
		}
		for _, p := range path {
			state[p] = read
		}
	}
}

// loopNames is how many tasks of a loop the status line names before it
// counts the rest: past that the line is cut short anyway.
const loopNames = 6

// loopSays is what the status line says of a task in a loop: the chain from
// it, link by link, back to itself, a long one with the middle counted. The
// warning leads, so a narrow line cut short still reads as one.
func (m *Model) loopSays(id string) string {
	if !m.looped[id] {
		return ""
	}
	names, more := []string{m.named(id)}, 0
	for at, n := m.tree.Row(id).Fields[fieldLink], 0; at != id && m.looped[at] && n < len(m.looped); at, n = m.tree.Row(at).Fields[fieldLink], n+1 {
		if len(names) < loopNames {
			names = append(names, m.named(at))
		} else {
			more++
		}
	}
	if more > 0 {
		names = append(names, "… "+strconv.Itoa(more)+" more")
	}
	return "Dependency loop · " + strings.Join(append(names, names[0]), " → ")
}

package tui

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/sglavoie/docket/internal/sigil"
)

// A link says one task waits on another, and Unlocked says when such a wait
// ends. Neither says which task, finished now, would end the most waits. A
// keystone is that task: a ready one that keystoneBehind tasks or more still
// to do wait behind, through links, at any depth. It is derived in the scan
// and nothing is stored.

// keystoneBehind is how many tasks must wait behind a ready task for it to
// be a keystone. One or two is what the row's own ← already shows.
const keystoneBehind = 3

// keystone is what the scan knows of one keystone: how many tasks wait
// behind it, and the projects they are filed in, in outline order.
type keystone struct {
	behind   int
	projects []string // project ids, the Inbox among them
}

// findKeystones reads, for every ready task with work linked to it, how many
// tasks still to do wait behind it, and keeps those with enough. A task
// that waits on another is blocked, so a chain is followed from its ready
// head, and each task behind it is counted once however many ways it is
// reached; a loop of links has no ready head and is no keystone.
func (s *scanning) findKeystones() {
	for id := range s.waits {
		if !s.ready[id] {
			continue
		}
		seen := map[string]bool{id: true}
		queue := []string{id}
		var projects []string
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			for _, from := range s.waits[at] {
				if seen[from] {
					continue
				}
				seen[from] = true
				queue = append(queue, from)
				if p := s.projectOf(from); p != nil && !slices.Contains(projects, p.ID) {
					projects = append(projects, p.ID)
				}
			}
		}
		if behind := len(seen) - 1; behind >= keystoneBehind {
			slices.SortFunc(projects, func(a, b string) int {
				return cmp.Compare(s.outlineOrder[a], s.outlineOrder[b])
			})
			s.keystones[id] = keystone{behind, projects}
		}
	}
}

// keystoneSays is what the status line says of a keystone: how many tasks
// wait behind it, and where they are when that is not only its own project.
func (m *Model) keystoneSays(id string) string {
	k, ok := m.keystones[id]
	if !ok {
		return ""
	}
	said := "keystone: " + strconv.Itoa(k.behind) + " tasks wait behind it"
	own := m.projectOf(id)
	if len(k.projects) == 1 && own != nil && k.projects[0] == own.ID {
		return said
	}
	var names []string
	for _, p := range k.projects {
		if len(names) == 2 {
			names = append(names, strconv.Itoa(len(k.projects)-2)+" more")
			break
		}
		if p == inboxID {
			names = append(names, "Inbox")
			continue
		}
		names = append(names, sigil.FromFields(m.tree.Row(p).Fields).Text)
	}
	switch len(names) {
	case 1:
		return said + ", in " + names[0]
	case 2:
		return said + ", in " + names[0] + " and " + names[1]
	}
	return said + ", in " + names[0] + ", " + names[1] + " and " + names[2]
}

// byKeystone reports whether a query asks about keystones, so a flat list
// of its matches reads most work behind first.
func byKeystone(terms []term) bool { return asks(terms, "K") }

// behind is how many tasks wait behind a row: 0 for one that is no keystone.
func (m *Model) behind(id string) int { return m.keystones[id].behind }

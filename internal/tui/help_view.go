package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpKey scrolls the help; any key it does not know closes it. A count
// repeats the key after it.
func (m *Model) helpKey(k string) {
	pend := m.helpPend
	m.helpPend = ""
	if pend == "" && len(k) == 1 && k[0] >= '0' && k[0] <= '9' && (k != "0" || m.helpCount > 0) {
		m.helpCount = min(m.helpCount*10+int(k[0]-'0'), 1<<20)
		return
	}
	count := m.helpCount
	m.helpCount = 0
	n := max(count, 1)
	rows := m.helpRows()
	p := m.helpLayout()
	if pend != "" {
		k = pend + k
	}
	switch {
	case k == "/":
		m.helpFind, m.helpFrom, m.helpHit = &editor{}, m.helpTop, -1
		return
	case m.helpQuery != "" && (k == "n" || k == "N"):
		for range n {
			m.helpStep(p, k == "N")
		}
		m.clampHelp(p)
		return
	case m.helpQuery != "" && k == "esc":
		// As in the outline, Esc drops what was searched before it leaves.
		m.helpQuery = ""
		return
	case k == "esc" && count > 0:
		// Esc drops a count before it closes help, as it does on the outline.
		return
	}
	switch k {
	case "]":
		for range n {
			for _, head := range p.heads {
				if head > m.helpTop {
					m.helpTop = head
					break
				}
			}
		}
	case "[":
		for range n {
			for i := len(p.heads) - 1; i >= 0; i-- {
				if p.heads[i] < m.helpTop {
					m.helpTop = p.heads[i]
					break
				}
			}
		}
	case "j", "down", "ctrl+n", "ctrl+e":
		m.helpTop += n
	case "k", "up", "ctrl+p", "ctrl+y":
		m.helpTop -= n
	case "ctrl+d":
		m.helpTop += n * max(rows/2, 1)
	case "ctrl+u":
		m.helpTop -= n * max(rows/2, 1)
	case "pgdown", "ctrl+f", "space":
		m.helpTop += n * rows
	case "pgup", "ctrl+b":
		m.helpTop -= n * rows
	case "G", "end":
		m.helpTop = 1 << 30
	case "home", "gg":
		m.helpTop = 0
	case "g", "z":
		m.helpPend, m.helpCount = k, count
		return
	case "zt", "zz", "zb":
		// The line placed is the match stood on; with none kept there is
		// no line to place, and the page stays.
		if m.helpQuery == "" || m.helpHit < 0 {
			return
		}
		switch k {
		case "zt":
			m.helpTop = m.helpHit
		case "zz":
			m.helpTop = m.helpHit - rows/2
		default:
			m.helpTop = m.helpHit - rows + 1
		}
	default:
		if pend == "" {
			m.help = false
		}
	}
	m.clampHelp(p)
}

// clampHelp keeps the final heading reachable even when its section is
// shorter than a page. The view pads the remaining space above its footer.
func (m *Model) clampHelp(p helpPage) {
	last := p.heads[len(p.heads)-1]
	m.helpTop = max(min(m.helpTop, max(last, len(p.lines)-m.helpRows())), 0)
}

// helpView draws the reference as the app draws itself: the sections where
// the sidebar is, the one being read in the pane under a header, and a
// status line.
func (m *Model) helpView() string {
	w, _ := m.size()
	c := m.colors()
	rows := m.helpRows()
	paneW, rail := m.helpWidth()
	p := m.helpLayout()
	m.clampHelp(p)

	at := 0
	for i, head := range p.heads {
		if head <= m.helpTop {
			at = i
		}
	}
	header := c.dim + "Help › " + sgrReset + p.titles[at]
	if !rail {
		header += c.dim + "  · " + strconv.Itoa(at+1) + " of " + strconv.Itoa(len(p.titles)) + sgrReset
	}
	pane := []string{ansi.Truncate(header, paneW, "…") + sgrReset}
	end := min(m.helpTop+rows, len(p.lines))
	for i := m.helpTop; i < end; i++ {
		line := p.lines[i]
		if m.helpQuery != "" {
			line = helpMark(line, m.helpQuery)
			if i == m.helpHit {
				line = m.tint(line, paneW, c.cursor)
			}
		}
		pane = append(pane, line)
	}
	for len(pane) < rows+1 {
		pane = append(pane, "")
	}

	out := pane
	if rail {
		out = make([]string, len(pane))
		for i := range pane {
			side := ""
			if i < len(p.titles) {
				side = "  " + ansi.Truncate(p.titles[i], sidebarCols-2, "…")
				if i == at {
					side = c.accent + "▌" + sgrReset + " " + sgrBold + side[2:] + sgrReset
					side = m.tint(side, sidebarCols, c.cursor)
				}
			}
			side += strings.Repeat(" ", max(sidebarCols-ansi.StringWidth(side), 0))
			out[i] = side + c.dim + " │ " + sgrReset + pane[i]
		}
	}

	// Where the page is in the reference, as Vim's ruler says it.
	where := strconv.Itoa(m.helpTop*100/max(len(p.lines)-rows, 1)) + "%"
	switch {
	case len(p.lines) <= rows:
		where = "All"
	case m.helpTop == 0:
		where = "Top"
	case end == len(p.lines):
		where = "Bot"
	}
	right := c.dim + where + sgrReset
	if pend := m.pending(); pend != "" {
		right = sgrBold + pend + sgrReset + "  " + right
	}
	found := helpMatches(p, m.helpQuery)
	if m.helpQuery != "" {
		// Which match is stood on, of how many, as a filter counts its rows.
		of := 0
		for i, line := range found {
			if line == m.helpHit {
				of = i + 1
			}
		}
		count := strconv.Itoa(len(found))
		if of > 0 {
			count = strconv.Itoa(of) + "/" + count
		}
		right = c.dim + count + "  " + sgrReset + right
	}
	if f := m.helpFind; f != nil {
		label := "Search › "
		lw := ansi.StringWidth(label)
		text, _ := f.window(max(w-lw, 1), nil)
		note := "Enter keeps · Esc goes back"
		switch {
		case m.helpQuery == "":
		case len(found) == 0:
			note = "nothing matches"
		case len(found) == 1:
			note = "1 match · " + note
		default:
			note = strconv.Itoa(len(found)) + " matches · " + note
		}
		line := c.accent + label + sgrReset + text
		if room := w - lw - ansi.StringWidth(text) - 3; room > 3 {
			line += "   " + c.dim + ansi.Truncate(note, room, "…") + sgrReset
		}
		return strings.Join(append(out, line), "\n")
	}
	hint := "j k scroll · ] [ section · / search · any other key closes"
	if m.helpQuery != "" {
		hint = "n N next, previous match · Esc drops it · j k scroll · ] [ section"
	}
	left := ansi.Truncate(hint, max(w-ansi.StringWidth(right)-2, 0), "…")
	gap := max(w-ansi.StringWidth(left)-ansi.StringWidth(right), 0)
	out = append(out, c.dim+left+sgrReset+strings.Repeat(" ", gap)+right)
	return strings.Join(out, "\n")
}

// helpCaret is where the caret stands while the help's search is typed.
func (m *Model) helpCaret() *tea.Cursor {
	f := m.helpFind
	if f == nil {
		return nil
	}
	w, h := m.size()
	label := "Search › "
	_, col := f.window(max(w-ansi.StringWidth(label), 1), nil)
	caret := tea.NewCursor(ansi.StringWidth(label)+col, h-1)
	caret.Shape = tea.CursorBar
	return caret
}

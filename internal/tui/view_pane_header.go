package tui

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"strconv"
	"strings"
	"time"
)

// paneHeader says where the pane is: the place in the text colour under its
// dimmed ancestors, what it holds dimmed after it, a held filter in the
// accent colour since it hides rows, and the ruler at the right edge. A
// line too narrow for all of it gives up the ruler, then the rows above the
// place from the project down, since the place is what the pane shows.
func (m *Model) paneHeader(w int, ruler string) string {
	c := m.colors()
	parts := m.placeParts(m.at)
	summary := m.paneTotal.summary()
	if m.at.list == kindWaiting {
		// None of Waiting is the user's to do: it is waited on.
		summary = m.paneTotal.said(m.paneTotal.waiting, "waiting")
	}
	if m.at.list == kindUnlocked {
		summary = m.paneTotal.said(m.paneTotal.todo, "unlocked")
	}
	if m.at.root == inboxID && m.at.list == "" && m.at.query == "" {
		// The Inbox is emptied by filing, so it counts what the sidebar
		// counts beside it: every row in it not yet closed, notes too.
		summary = m.paneTotal.said(m.inboxLeft(), "to file")
	}
	if p := m.projectOf(m.at.root); p != nil && m.at.list == "" {
		// A project out of the sidebar says why, since nothing there marks it.
		switch state := p.Fields[sigil.FieldState]; state {
		case sigil.Parked, sigil.Done, sigil.Canceled:
			if summary != "" {
				state += " · " + summary
			}
			summary = state
		}
	}
	if m.at.list == kindReview && len(m.vis) > 0 {
		// A review is walked project by project, so it says how many there are.
		summary = strconv.Itoa(len(m.vis)) + " projects"
		if len(m.vis) == 1 {
			summary = "1 project"
		}
	}
	suffix := ""
	if m.at.query != "" {
		suffix = "  " + c.accent + "/ " + m.at.query + sgrReset
		if m.at.flat {
			suffix += c.dim + "  (flat)" + sgrReset
		}
	} else if m.hideClosed && m.at.list == "" {
		suffix = c.dim + "  · closed hidden" + sgrReset
	}
	if m.context != "" {
		suffix += c.dim + "  · [" + m.context + "]" + sgrReset
	}
	tail := ""
	if m.at.list == kindToday {
		tail = m.todaySummary(w - ansi.StringWidth(parts[0]+suffix))
	} else if summary != "" {
		tail = c.dim + "  · " + summary + sgrReset
	}
	if r := m.tree.Row(m.at.root); r != nil && r.Parent == "" && m.at.list == "" && m.at.query == "" && m.at.root != inboxID {
		// A project's header says when the work left in it lands, and
		// draws its own week, as Today's does, each when the line has room
		// for it whole.
		if text, atRisk := m.projectForecast(m.at.root); text != "" {
			gap, color := c.dim+"  · ", c.dim
			if tail != "" {
				gap = c.dim + " · "
			}
			if atRisk {
				color = c.warn
			}
			if part := gap + sgrReset + color + text + sgrReset; ansi.StringWidth(parts[0]+tail+suffix+part)+len(ruler)+2 <= w {
				tail += part
			}
		}
		if week := m.projectBars(m.at.root); week != "" {
			gap := c.dim + "  · " + sgrReset
			if tail != "" {
				gap = c.dim + " · " + sgrReset
			}
			if ansi.StringWidth(parts[0]+tail+suffix+gap+week)+len(ruler)+2 <= w {
				tail += gap + week
			}
		}
	}
	tail += suffix
	// The project, first of the parts, is named in its colour.
	color := ""
	if m.at.list == "" {
		color = m.projectColor(m.projectOf(m.at.root))
	}
	// The header with the first cut rows above the place left out.
	line := func(cut int) string {
		above := ""
		if cut > 0 {
			above = "… › "
		}
		for i, name := range parts[cut : len(parts)-1] {
			if cut+i == 0 && color != "" {
				name = color + name + sgrReset + c.dim
			}
			above += name + " › "
		}
		if above != "" {
			above = c.dim + above + sgrReset
		}
		place := parts[len(parts)-1]
		if len(parts) == 1 && color != "" {
			place = color + place + sgrReset
		}
		return above + place + tail
	}
	header := line(0)
	if gap := w - ansi.StringWidth(header) - ansi.StringWidth(ruler); ruler != "" && gap >= 2 {
		return header + strings.Repeat(" ", gap) + c.dim + ruler + sgrReset
	}
	for cut := 1; cut < len(parts) && ansi.StringWidth(header) > w; cut++ {
		header = line(cut)
	}
	return ansi.Truncate(header, w, "…") + sgrReset
}

// todaySummary keeps the remaining work and the cue for the next decision
// at the front. A deadline due today or overdue is then all it says; a calm
// day adds the secondary details, each only when it fits on the line in
// full.
func (m *Model) todaySummary(w int) string {
	c := m.colors()
	t := m.paneTotal
	onHold := t.todo - t.waiting - m.paneReady
	waitingOnly := t.todo > 0 && t.todo == t.waiting
	tail := ""
	switch {
	case waitingOnly:
		tail = c.dim + "  · " + sgrReset + strconv.Itoa(t.waiting) + " waiting"
	case t.todo > 0:
		tail = c.dim + "  · " + sgrReset + strconv.Itoa(m.paneReady) + " ready"
	case t.done > 0:
		tail = c.dim + "  · " + c.accent + "all " + strconv.Itoa(t.done) + " done" + sgrReset
	}
	room := w - ansi.StringWidth(tail)
	add := func(text, color string) {
		if text == "" {
			return
		}
		gap := " · "
		if tail == "" {
			gap = "  · "
		}
		if used := ansi.StringWidth(gap + text); used <= room {
			tail += c.dim + gap + sgrReset + color + text + sgrReset
			room -= used
		}
	}

	usual := ""
	if m.usualDay > 0 && !waitingOnly {
		usual = "usually " + strconv.Itoa(m.usualDay) + " a day"
	}
	deadline, deadlineColor, urgent := "", c.warn, false
	if len(m.near) > 0 {
		day := byDay(m.dueOf(m.near[0]), m.today())
		deadline, urgent = "next due "+day, day == "today"
		if m.overdue > 0 {
			deadline, deadlineColor = strconv.Itoa(m.overdue)+" overdue", c.alert
		}
	}
	if urgent {
		// A deadline due today or past is the one thing the day has to
		// say, so nothing else is said beside it: the rest waits for a
		// calm day with room for it.
		add(deadline, deadlineColor)
		return tail
	}
	if !waitingOnly && t.waiting > 0 {
		add(strconv.Itoa(t.waiting)+" waiting", c.dim)
	}
	if onHold > 0 {
		add(strconv.Itoa(onHold)+" on hold", c.dim)
	}
	add(deadline, deadlineColor)
	if t.todo > 0 && t.done > 0 {
		add(strconv.Itoa(t.done)+" done", c.dim)
	}
	if t.estimated && !waitingOnly {
		// The estimate is said as typed, and then at the user's own pace
		// when the log knows one; with no room for both, as typed.
		est := duration(t.minutes)
		if paced, ok := m.atYourPace(t.minutes); ok && ansi.StringWidth(" · "+est+" · ≈ "+duration(paced)+" at your pace") <= room {
			est += " · ≈ " + duration(paced) + " at your pace"
		}
		add(est, c.dim)
	}
	add(m.colliding(), c.dim)
	if m.unsized > 0 && !waitingOnly {
		add(strconv.Itoa(m.unsized)+" unsized", c.dim)
	}
	add(usual, c.dim)
	add(m.weekBars(), c.dim)
	return tail
}

// ruler is where the pane is among its rows, as Vim's ruler says it, given
// how many rows are drawn and whether the last of them is whole. It says
// nothing when every row is on screen.
func (m *Model) ruler(drawn int, whole bool) string {
	end := m.top + drawn
	if !whole {
		end--
	}
	switch {
	case m.top == 0 && end >= len(m.vis):
		return ""
	case m.top == 0:
		return "Top"
	case end >= len(m.vis):
		return "Bot"
	}
	return strconv.Itoa(min(m.top*100/max(len(m.vis)-drawn, 1), 99)) + "%"
}

// savedFilter reports whether a filter is saved under the name, or built in.
func (m *Model) savedFilter(name string) bool {
	m.scan()
	for _, f := range m.filters {
		if f.Name == name {
			return true
		}
	}
	return false
}

// moment is what the pane says, centred, when there is nothing left to do
// in it: an Inbox with everything filed, and a Today with every pick
// closed. Each is the end of a pass, and is seen as one; nil elsewhere.
func (m *Model) moment() []string {
	if m.at.query != "" || m.edit != nil {
		return nil
	}
	c := m.colors()
	date := c.dim + m.today().Format("Monday, January 2") + sgrReset
	switch {
	case len(m.vis) == 0 && m.at.list == "" && m.at.root == inboxID:
		return []string{
			c.accent + "✓" + sgrReset,
			c.text + "Everything is filed" + sgrReset,
			date,
			"",
			m.keyed("`a` captures a thought", c.dim),
		}
	case len(m.vis) > 0 && m.at.list == kindToday && m.paneTotal.todo == 0 && m.paneTotal.done > 0:
		return []string{
			c.accent + "✓" + sgrReset,
			date,
		}
	}
	return nil
}

func (m *Model) emptyText() string {
	switch {
	case m.at.query != "" && m.ask == nil:
		// A held filter is the one thing between the pane and its rows.
		return "Nothing matches. `Esc` drops the filter."
	case m.at.query != "":
		return "Nothing matches."
	case m.hidesForContext():
		return "Nothing here for [" + m.context + "]. `:context` alone shows every context."
	case m.at.list == kindToday && m.savedFilter("next"):
		// What could be done is where a day's picks come from.
		return "Nothing picked for today. `t` picks a row; `/next` lists what can be done."
	case m.at.list == kindToday && m.savedFilter("suggest"):
		return "Nothing picked for today. `t` picks a row; `/suggest` lists what could be."
	case m.at.list == kindToday:
		return "Nothing picked for today. Press `t` on a row to pick it."
	case focusList(m.at.list):
		return "Nothing in focus " + pickWords(m.at.list) + ". `" + map[string]string{kindWeek: "gw", kindMonth: "gm"}[m.at.list] + "` on a row puts it here."
	case m.at.list == kindWaiting:
		return "Nothing is waiting. Stamp a row `$waiting` to list it here."
	case m.at.list == kindUnlocked:
		return "No unlocked tasks to acknowledge."
	case m.at.list == kindStale:
		return "Nothing has gone stale."
	case m.at.list == kindReview:
		return "No active projects to review."
	case m.hideClosed && len(m.tree.Children(m.at.root)) > 0 && m.at.root != "":
		return "Nothing open here. `:closed` shows the closed rows."
	case m.at.root == inboxID:
		return "The Inbox is empty. Press `a` to capture a thought."
	case m.at.root == "":
		return "No projects yet. Press `o` to add one."
	}
	return "Nothing here yet. Press `o` to add a row."
}

// listAge is how long a row has waited, in Waiting, or sat untouched, in
// Stale, in milliseconds.
func (m *Model) listAge(r *outline.Row) int64 {
	if m.at.list == kindStale {
		return m.now() - r.Modified
	}
	return m.now() - m.changedAt(r.ID)
}

func days(ms int64) string {
	return strconv.FormatInt(ms/(24*time.Hour).Milliseconds(), 10) + "d"
}

// statusLine is the bottom row, the prompt's caret column, and any capture
// preview that needs the row above it.
func (m *Model) statusLine(w int, inlineResume string, listed bool) (string, int, string) {
	if m.ask != nil {
		return m.promptLine(w, listed)
	}
	right := ":help"
	if n := len(m.picked); n > 0 {
		// The keys now act on these rows, so the count is in the colour
		// their marks are drawn in and only the hint is dim.
		right = m.colors().accent + strconv.Itoa(n) + " selected" + sgrReset + m.colors().dim
		if m.sweep != "" {
			// A sweep is a mode, and a mode is said while it lasts.
			right += " · V keeps · Esc clears"
		} else {
			right += " · Esc clears"
		}
	}
	left := m.messageLine(inlineResume)
	if left == "" {
		// A standing hint is dimmed, so a message is seen to be one.
		if left = m.nextKeys(); left == "" {
			left = m.standingHint(w, inlineResume, listed)
		}
		if left != "" {
			left = m.colors().dim + left + sgrReset
		}
	}
	if m.edit != nil {
		right = ""
	}
	// What is typed and not yet complete sits at the right, as typed, and
	// is the last thing a narrow line gives up.
	pend := ansi.Truncate(m.pending(), w, "…")
	if pend == "" {
		left = ansi.Truncate(left, w, "…")
		gap := w - ansi.StringWidth(left) - ansi.StringWidth(right)
		if gap < 1 {
			return left, -1, ""
		}
		return left + strings.Repeat(" ", gap) + m.colors().dim + right + sgrReset, -1, ""
	}
	pw := ansi.StringWidth(pend)
	tail := ""
	if right != "" && ansi.StringWidth(left)+1+pw+2+ansi.StringWidth(right) <= w {
		tail = "  " + m.colors().dim + right + sgrReset
	}
	left = ansi.Truncate(left, max(w-pw-1-ansi.StringWidth(tail), 0), "…")
	gap := max(w-ansi.StringWidth(left)-pw-ansi.StringWidth(tail), 0)
	return left + strings.Repeat(" ", gap) + sgrBold + pend + sgrReset + tail, -1, ""
}

// messageLine is the message the status line holds, without the left-off
// note when the row already says it.
func (m *Model) messageLine(inlineResume string) string {
	msg := m.msg
	if inlineResume != "" {
		for _, lead := range []string{"Left off · ", "left off: "} {
			prefix := lead + inlineResume
			if msg == prefix {
				msg = ""
			} else if rest, ok := strings.CutPrefix(msg, prefix+" · "); ok {
				msg = rest
			}
		}
	}
	switch {
	case failing(msg):
		// What did not reach the disk or the sync folder is the one message
		// that must not pass for a confirmation.
		return m.drawKeys(msg, m.colors().alert)
	case msg != "" && m.msgResting():
		// A message read once rests in dim, so the line is quiet until
		// there is something new to say.
		return m.colors().dim + plainKeys(msg) + sgrReset
	}
	return m.drawKeys(msg, "")
}

// standingHint is what the status line says with no message and no key
// waiting. The hints are in order: the first whose turn it is and that has
// something to say is the one read.
func (m *Model) standingHint(w int, inlineResume string, listed bool) string {
	fixed := func(text string) func() string { return func() string { return text } }
	idle := m.edit == nil && !m.sideFocus && len(m.picked) == 0 && m.sweep == "" && m.pending() == ""
	for _, hint := range []struct {
		when bool
		say  func() string
	}{
		{m.edit != nil, func() string { return m.editHint(listed) }},
		// A body is reached from the first row. Only one that is there is
		// named: a hint on every first row would soon go unread.
		{idle && m.cursor == 0 && m.bodyRow() != "" && m.tree.Row(m.bodyRow()).Fields[fieldBody] != "",
			fixed("k edits its body")},
		// Where the row's work was left off, what to check before it is
		// delivered, and a first step too big or not written yet.
		{idle, func() string { return m.rowSays(inlineResume == "") }},
		// A long Stale list names the way to set it down.
		{idle && m.at.list == kindStale && m.at.query == "" && len(m.vis) > 0, fixed(staleHint)},
		{idle && m.at.list == kindUnlocked && m.unlocked[m.current()] != "",
			fixed(":ack clears the cue · t picks it for Today")},
		{m.sideFocus, func() string { return m.sideHint(w) }},
		{m.at.list == kindUnlocked && len(m.picked) > 0 && m.sweep == "" && m.pending() == "",
			fixed(":ack acknowledges the selection")},
	} {
		if hint.when {
			if text := hint.say(); text != "" {
				return text
			}
		}
	}
	return ""
}

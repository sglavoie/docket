package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// openAddress starts the system opener on the first address in the cursor's
// row's text: a web address, a Mail message, a file URL or a path.
func (m *Model) openAddress() {
	cur := m.current()
	if cur == "" {
		return
	}
	address, missing := addressIn(m.tree.Row(cur).Fields[sigil.FieldText])
	switch {
	case address != "":
		if err := m.openURL(address); err != nil {
			m.msg = err.Error()
		} else {
			m.msg = "opened " + address
		}
	case missing != "":
		m.msg = "no file at " + missing
	default:
		m.msg = "no web address, Mail link or file in this row" + m.otherWays(cur, "gx")
	}
}

// goBack goes to the one row that links to the cursor's row, as a jump.
func (m *Model) goBack() {
	cur := m.current()
	if cur == "" {
		return
	}
	m.scan()
	switch from := m.pointers[cur]; len(from) {
	case 0:
		m.msg = keysIn("no row links here: `L` on another row makes one") + m.otherWays(cur, "gL")
	case 1:
		m.jump(entry{kind: kindRow, id: from[0]})
	default:
		var unlocked []string
		for _, id := range from {
			if m.unlocked[id] != "" {
				unlocked = append(unlocked, id)
			}
		}
		switch len(unlocked) {
		case 0:
			m.msg = strconv.Itoa(len(from)) + keysIn(" rows link here: `/&.` lists them")
		case 1:
			m.jump(entry{kind: kindRow, id: unlocked[0]})
		default:
			m.jump(entry{kind: kindUnlocked, id: cur})
		}
	}
}

// otherWays names, after a key that found nothing on the row, the keys of
// gl, gx and gL that would act on it.
func (m *Model) otherWays(cur, key string) string {
	var ways []string
	row := m.tree.Row(cur)
	if key != "gl" && row.Fields[fieldLink] != "" {
		ways = append(ways, keysIn("`gl` follows its link"))
	}
	if address, _ := addressIn(row.Fields[sigil.FieldText]); key != "gx" && address != "" {
		ways = append(ways, keysIn("`gx` opens ")+address)
	}
	if key != "gL" {
		m.scan()
		if len(m.pointers[cur]) > 0 {
			ways = append(ways, keysIn("`gL` goes back to the row linking here"))
		}
	}
	if len(ways) == 0 {
		return ""
	}
	return " · " + strings.Join(ways, " · ")
}

// canMoveHere reports whether the selection can land at the cursor: an
// outline is on screen, and the cursor's row is neither selected nor under a
// selected row.
func (m *Model) canMoveHere() bool {
	cur := m.current()
	if len(m.picked) == 0 || cur == "" || m.at.list != "" || m.at.query != "" {
		return false
	}
	for id := cur; id != ""; id = m.tree.Row(id).Parent {
		if m.picked[id] {
			return false
		}
	}
	return true
}

// rank scores how well a name answers a query: its start, the start of one
// of its words, anywhere inside it, or its letters in order. Lower is better.
func rank(name, query string) (int, bool) {
	n, q := strings.ToLower(name), strings.ToLower(query)
	if q == "" || strings.HasPrefix(n, q) {
		return 0, true
	}
	if i := strings.Index(n, q); i > 0 {
		if prev := []rune(n[:i]); !unicode.IsLetter(prev[len(prev)-1]) && !unicode.IsDigit(prev[len(prev)-1]) {
			return 1, true
		}
		return 2, true
	}
	rest := []rune(q)
	for _, r := range n {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return 3, len(rest) == 0
}

// match returns the entries answering query, best first, ties in list order.
// A row among them must hold the query whole: its letters in order would
// offer half the outline.
func match(query string, worst int, lists ...[]entry) []entry {
	type scored struct {
		e entry
		s int
	}
	var hits []scored
	for _, entries := range lists {
		for _, e := range entries {
			if s, ok := rank(e.label, query); ok && s <= worst && (s < 3 || e.kind != kindRow) {
				hits = append(hits, scored{e, s})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].s < hits[j].s })
	out := make([]entry, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out
}

func (e entry) rowID() string {
	if e.kind == kindInbox {
		return inboxID
	}
	return e.id
}

// create adds a row from a typed line as the last child of parent, as one
// undo step.
func (m *Model) create(parent, line string, extra map[string]string) string {
	parsed := sigil.Parse(line, m.defaultsToNotes(parent), m.today())
	ops := []outline.Op{{Kind: outline.Insert, Row: m.newID(), Parent: parent, Pos: m.tree.PosLast(parent, parsed.Pin)}}
	inv, err := m.apply(ops)
	if err != nil {
		m.msg = err.Error()
		return ""
	}
	fields := m.setFields(ops[0].Row, parsed.Fields())
	for name, value := range extra {
		fields = append(fields, outline.Op{Kind: outline.Set, Row: ops[0].Row, Field: name, Value: value})
	}
	more, err := m.apply(fields)
	if err != nil {
		m.tree.Forget(ops[0].Row)
		m.msg = err.Error()
		return ""
	}
	if !m.record(append(ops, fields...), append(more, inv...)) {
		m.tree.Forget(ops[0].Row)
		return ""
	}
	return ops[0].Row
}

// route reads where a captured line goes: the project or heading a %name
// word matches, else the Inbox. The first unmatched %name is reported for
// the preview, and every unmatched word stays in the text.
func (m *Model) route(line string) (entry, []string, string) {
	target := entry{kind: kindInbox, label: "Inbox"}
	var words []string
	var unmatched string
	for _, w := range strings.Fields(line) {
		if name, ok := strings.CutPrefix(w, "%"); ok && name != "" {
			if hits := match(name, 2, m.targets(askMove)); len(hits) > 0 {
				target = hits[0]
				continue
			}
			if unmatched == "" {
				unmatched = w
			}
		}
		words = append(words, w)
	}
	return target, words, unmatched
}

// CapturePreview describes where a draft would go and the dates it resolves
// to. The same route and sigil parser are used when the draft is submitted.
type CapturePreview struct {
	Destination string `json:"destination"`
	Unmatched   string `json:"unmatched,omitempty"`
	Due         string `json:"due,omitempty"`
	Start       string `json:"start,omitempty"`
}

func PreviewCapture(tree *outline.Tree, line string, now func() int64) CapturePreview {
	m := &Model{tree: tree, now: now}
	if tree == nil {
		m.tree = outline.NewTree(nil)
	} else {
		m.scan()
	}
	target, words, unmatched := m.route(line)
	today := m.today()
	parsed := sigil.Parse(strings.Join(words, " "), m.defaultsToNotes(target.rowID()), today)
	date := func(value string) string {
		day, err := time.ParseInLocation(time.DateOnly, value, today.Location())
		if err != nil {
			return ""
		}
		if day.Year() != today.Year() {
			return day.Format("Mon, Jan 2, 2006")
		}
		return day.Format("Mon, Jan 2")
	}
	return CapturePreview{
		Destination: target.label,
		Unmatched:   unmatched,
		Due:         date(parsed.Due),
		Start:       date(parsed.Start),
	}
}

// capture files a typed line where route says. Opened from Today or a focus
// list, the line is a pick for it as well, placed in Today after the day's
// own picks, since the place it was typed in says what it is for.
func (m *Model) capture(line string) {
	target, words, _ := m.route(line)
	if len(words) == 0 {
		return
	}
	var extra map[string]string
	if field := pickField(m.at.list); field != "" {
		extra = map[string]string{field: m.pickDay(m.at.list)}
	}
	if m.at.list == kindToday {
		m.scan()
		last := ""
		for _, id := range m.lists[kindToday] {
			last = max(last, m.tree.Row(id).Fields[fieldTodayPos])
		}
		extra[fieldTodayPos] = outline.Between(last, "")
	}
	id := m.create(target.rowID(), strings.Join(words, " "), extra)
	if id == "" {
		return
	}
	m.msg = "added to " + target.label
	m.typedRow = id
	if extra != nil {
		m.at.rows = append(m.at.rows, id)
		m.msg += " · picked for " + pickWords(m.at.list)
	}
}

// Launch opens the interactive outline, adding a tutorial only when there
// are no projects and no Inbox rows. Capture and List never seed it.
func Launch(tree *outline.Tree, backend Backend, folds map[string]bool, now func() int64) *Model {
	m := newModel(tree, backend, folds, now)
	if len(tree.Children(inboxID)) > 0 {
		m.sayOpening()
		return m
	}
	for _, id := range tree.Children("") {
		if !hiddenTop(id) {
			m.sayOpening()
			return m
		}
	}
	m.tutor()
	m.starterFilters()
	return m
}

// CaptureReceipt describes a row as it was filed, using its stored title.
type CaptureReceipt struct {
	Title       string `json:"title"`
	Destination string `json:"destination"`
	Like        string `json:"like,omitempty"`   // the row already written elsewhere, as `already in Admin: Renew passport`
	Rhythm      string `json:"rhythm,omitempty"` // the pace its words were done at, as `done 4 times, about monthly since July: *1m repeats it`
}

// Capture files lines from outside the app, each as the capture line would,
// and returns what was saved. It is what the docket add command runs: one
// short-lived window on the database, which syncs once before it closes.
func Capture(tree *outline.Tree, backend Backend, lines []string, now func() int64) ([]CaptureReceipt, error) {
	m := newModel(tree, backend, nil, now)
	var receipts []CaptureReceipt
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m.msg = ""
		target, words, _ := m.route(line)
		id := ""
		if len(words) > 0 {
			id = m.create(target.rowID(), strings.Join(words, " "), nil)
		}
		if id == "" {
			if m.msg == "" {
				m.msg = "nothing to add"
			}
			return receipts, errors.New(plainKeys(m.msg))
		}
		m.scan()
		like, _ := m.twinSaid(id)
		receipts = append(receipts, CaptureReceipt{Title: m.tree.Row(id).Text(), Destination: target.label, Like: like,
			Rhythm: plainKeys(m.rhythmSaid(id))})
	}
	m.syncQuit()
	return receipts, nil
}

// List answers a filter from a shell: the rows it matches, one a line, each
// spelled in the row grammar with its state, then a tab and where the row
// lives. With no filter it is the whole outline as export writes it. Nothing
// is changed.
func List(tree *outline.Tree, backend Backend, filter string, now func() int64) []string {
	m := newModel(tree, backend, nil, now)
	if m.picksIO != nil {
		m.picksDone(m.picksIO().(picksMsg))
	}
	return m.list(filter)
}

func (m *Model) list(filter string) []string {
	if strings.TrimSpace(filter) == "" {
		text, _ := m.writeRows(m.tree.Children(""))
		return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	var out []string
	for _, root := range []string{inboxID, ""} {
		m.at = place{root: root, query: filter, flat: true}
		m.refilter()
		for _, hit := range m.at.hits {
			if !m.live(hit.id) {
				continue
			}
			r := m.tree.Row(hit.id)
			var path []string
			for p := m.tree.Row(r.Parent); p != nil; p = m.tree.Row(p.Parent) {
				path = append([]string{strings.TrimSuffix(p.Text(), ":")}, path...)
			}
			// Out of its outline a row has no default to be read against, so
			// a task always says its state.
			out = append(out, sigil.Format(sigil.FromFields(r.Fields), true, m.today())+"\t"+strings.Join(path, " › "))
		}
	}
	return out
}

// inboxLeft is what the sidebar counts in the Inbox: its rows not yet done
// or canceled, so the header there says the same number.
func (m *Model) inboxLeft() int {
	for _, e := range m.side {
		if e.kind == kindInbox {
			return e.count
		}
	}
	return 0
}

// projectCols is how the projects' marks stand at the sidebar's right edge:
// whether any carries a deadline mark, which then has a column of its own,
// and how wide the widest age or ∅ is, which the ages are right-aligned in.
// Packed, an entry gives its columns up and draws its marks side by side.
type projectCols struct {
	mark   bool
	age    int
	packed bool
}

// projectColumns measures the projects' columns, so a deadline mark stands in
// one place whether or not an age follows it, and is read down the sidebar.
func (m *Model) projectColumns() projectCols {
	var c projectCols
	for _, e := range m.side {
		if e.kind != kindProject {
			continue
		}
		c.mark = c.mark || e.due > 0
		c.age = max(c.age, ansi.StringWidth(projectAge(e)))
	}
	return c
}

// projectAge is what a project's entry says of its age: ∅ when nothing is
// left to do, else the whole days since anything inside changed, or nothing
// for a project touched today.
func projectAge(e entry) string {
	switch {
	case e.idle:
		return "∅"
	case e.age > 0:
		return strconv.Itoa(e.age) + "d"
	}
	return ""
}

// rowLinkPrefix begins the address that names a row by its identity, so it
// still reaches the row once renamed, moved, closed or synced elsewhere.
const rowLinkPrefix = "docket://row/"

// copyLink puts the address of the cursor's row on the system clipboard.
// It changes no row.
func (m *Model) copyLink(cur string) {
	link := rowLinkPrefix + cur
	m.pendingCmd = tea.SetClipboard(link)
	m.msg = "copied " + link + keysIn(": `f` opens it, as does Docket.app")
}

// rowLink reads what Go to was given as a row link. A live row gives its
// id; a link that is malformed or names no live row here gives why not; text
// that is no Docket address gives neither.
func (m *Model) rowLink(text string) (id, why string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(strings.ToLower(text), "docket:") {
		return "", ""
	}
	id, ok := strings.CutPrefix(text, rowLinkPrefix)
	switch {
	case !ok || id == "" || strings.ContainsAny(id, "/?# "):
		return "", "not a row link: one reads " + rowLinkPrefix + "<id>"
	case id == inboxID || !m.live(id):
		return "", "no row has this link in this outline"
	}
	return id, ""
}

// linkOffer is the one destination a row link offers in Go to.
func (m *Model) linkOffer(id string) entry {
	for _, e := range m.rowNames {
		if e.id == id {
			return e
		}
	}
	e := entry{kind: kindRow, id: id, label: m.tree.Row(id).Text()}
	if p := m.projectOf(id); p != nil && p.ID != id {
		e.hint = p.Text()
		if p.ID == inboxID {
			e.hint = "Inbox"
		}
	}
	return e
}

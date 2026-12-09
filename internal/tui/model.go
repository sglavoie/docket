// Package tui is the terminal client of the outline. It holds view state
// only: the zoom, the folds, the cursor, and one row being edited.
package tui

import (
	"encoding/json"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/store"
)

// Backend is what the client needs from storage.
type Backend interface {
	Commit(ops []outline.Op, now int64) error
	SetFold(id string, folded bool) error
	SetFolds(changes map[string]bool) error
	Meta(key string) (string, error)
	SetMeta(key, value string) error
	Sync(dir string) (int, error)
	SyncBegin(dir string) (*store.SyncJob, error)
	SyncEnd(read *store.SyncRead) (store.SyncReport, error)
	DailyBackup(day string) error
	CopyBegin(dir, day string, keep int, force bool) (*store.CopyJob, error)
	CopyEnd(done *store.CopyDone) error
	Copy(dir, day string, keep int) error
	Stale() (bool, error)
	Load() (*outline.Tree, error)
}

const (
	metaHistory    = "history"     // the undo and redo stacks
	metaHideClosed = "hide_closed" // whether outlines leave closed rows out
	metaSyncDir    = "sync_dir"    // the folder shared with other machines
	metaNumbers    = "numbers"     // whether rows say how far they are from the cursor
	metaPrompts    = "prompts"     // lines kept on the filter, stamp and command prompts
	metaBackupDir  = "backup_dir"  // where copies go off this machine: unset is the default, or off
	undoDepth      = 200
	promptDepth    = 50 // lines each prompt remembers
)

type tickMsg struct{}

// recolorMsg asks the terminal for its background again, a moment after it
// reported that the system turned light or dark.
type recolorMsg struct{}

// recolorAfter is how long after a light or dark report the background is
// asked for again, for a terminal such as Docket.app that reports the change
// before it has applied its new colours.
var recolorAfter = 300 * time.Millisecond

// flashMsg ends the flash of copy number gen, unless a later copy has its own.
type flashMsg struct{ gen int }

// flashFor is how long a copy lights what it took. Tests set it to nothing,
// so a copy's timer does not hold them up.
var flashFor = 200 * time.Millisecond

// tick wakes the screen once a minute, so a day that turns over while the
// app is open is seen without a key press.
func tick() tea.Cmd {
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return tickMsg{} })
}

type visRow struct {
	id    string
	depth int
}

// repeatAct holds the last change made to rows, for the dot key: a stamp, a
// named move, a link, a key with its count, an operator with what completed
// it, or text typed into a row. It is view state and is never saved with
// undo history.
type repeatAct struct {
	line   string
	to     entry
	link   entry
	key    string // an act on rows, or an operator
	motion string // what completed the operator: itself doubled, or a motion
	count  int
	how    string // the key that opened typing: o O A I cc
	typed  string // what was typed there
	old    string // text a substitution looks for
	new    string // and what it puts there
}

type Model struct {
	tree    *outline.Tree
	backend Backend
	now     func() int64
	newID   func() string
	openURL func(string) error

	lightPalette  bool    // dark until the terminal answers the background query
	palette       palette // drawn over the terminal's background; zero until it answers
	width, height int
	at            place
	zoom          []place  // where Esc returns to
	older, newer  []*visit // the places jumps left, for Ctrl+O and Ctrl+I
	sideFrom      *visit   // where this sidebar visit began
	folded        map[string]bool
	vis           []visRow
	cursor, top   int

	side       []entry // the sidebar's destinations, top to bottom
	sel        entry   // the one the outline pane was opened from
	sideFocus  bool
	sideScroll sideScroll // where a sidebar taller than its pane is scrolled
	lists      map[string][]string
	stats      map[string]entry // each active project's sidebar line, by row
	colW       []int            // how wide each column at a listed row's right edge is, or none
	filters    []savedFilter
	syncDir    string
	syncNote   string // the sidebar's last word on sync
	syncFailed bool
	// A pass works in the folder off the keys' path. syncIO is that work
	// while a pass is under way; syncSent says the program has been handed
	// it; syncHeld is a finished pass waiting for a line to be typed out.
	syncIO    func() tea.Msg
	syncSent  bool
	syncHeld  *syncDoneMsg
	syncLoud  bool   // the pass was asked for, so its outcome is said
	syncWant  bool   // another pass was asked for while one was under way
	syncAgain bool   // this pass is the one retry a missing file is owed
	backedUp  string // the day of the newest snapshot
	// Copies of the database go to backupDir, off this machine, while one
	// is set. copyIO is a copy under way, copySent says the program has it.
	backupDir  string
	backupHome string // the folder copies go to unless one is named
	copyIO     func() tea.Msg
	copySent   bool
	// historyIO reads the log for the task the pane opened, away from the
	// keys; historySent says the program has it.
	historyIO   func() tea.Msg
	historySent bool
	// picks is what the log says of each row's picks and starts, read
	// by picksIO away from the keys and added to as changes are saved.
	picks     map[string]*pickings
	picksIO   func() tea.Msg
	picksSent bool
	// runs and spans are what the log says of tasks set doing and done, read
	// with the picks; ratio is the pace read from spans, while ratioRead.
	runs  map[string]*timedRun
	spans map[string]timedSpan
	// longs are the long runs the log has shown, and hours the clock hours
	// read from them, while hoursRead.
	longs       map[string]longRun
	hours       [24]bool
	hoursKnown  bool
	hoursRead   bool
	ratio       float64
	ratioRead   bool
	copyLoud    bool  // the copy was asked for, so its outcome is said
	copyWant    bool  // another copy was asked for while one was under way
	copiedAt    int64 // when the last copy began, in ms
	scanned     scanKey
	tags        []string              // tags in use, most used first
	tagUse      map[string]int        // how many live rows carry each tag
	contexts    []string              // contexts in use, most used first
	contextUse  map[string]int        // how many live rows carry each context
	headings    []entry               // live heading destinations, in tree order
	rowNames    []entry               // every other live row with text, for the pickers
	typedRow    string                // the row a key's typing or capture kept, for its twin
	titleWords  map[string]titleWords // each row's title as its twin is looked for, by row
	parked      int
	doneToday   int                     // rows closed as done today, derived in scan
	usualDay    int                     // the median done on the days before today that did any, 0 with too few, derived in scan
	week        [7]int                  // rows done on each of the last seven days, today last, derived in scan
	projectWeek map[string][7]int       // the same for the rows under each project, derived in scan
	pace        map[string]*projectPace // what each project closed, added and has left, derived in scan
	forecast    forecastMemo            // the landing day of the project on screen, read from pace
	doing       int                     // rows doing, derived in scan
	doingRow    string                  // the last row doing the scan found, the one when doing is 1
	bare        []string                // rows doing with no left-off note, in outline order, derived in scan
	near        []string                // deliveries due within nearDays or overdue, soonest first, derived in scan
	dueOn       map[string]int          // deliveries outside parked work by the day they are due, derived in scan
	unsized     int                     // Today picks to do with no #est and no task under them, derived in scan
	closing     closing                 // what this key closed as done, said once the key is done
	resumed     string                  // the left-off and check notes of a row this key set doing, said once the key is done
	overdue     int                     // tasks still to do past their deadline, out of parked work, derived in scan
	next        map[string]bool         // each active project's next action, derived in scan
	first       map[string]bool         // each parent's first workable child, derived in scan
	ready       map[string]bool         // tasks that can be worked on today, derived in scan
	unlocked    map[string]string       // open, ready tasks and their unacknowledged prerequisite completion
	inToday     map[string]bool         // the rows in Today, derived in scan
	waitPicks   int                     // Today's picks still waiting, derived in scan
	missed      map[string]bool         // picks from an earlier day still open, derived in scan
	pointers    map[string][]string     // the rows linking to each row, in outline order, derived in scan
	keystones   map[string]keystone     // ready tasks that enough tasks wait behind, derived in scan
	borrowed    map[string]borrowed     // tasks that must be done before their own deadline, derived in scan

	totals    map[string]rowTotals // own and descendant counts, derived in scan
	paneTotal taskTotals           // held rows, refreshed in rebuild
	paneReady int                  // actionable picks among the rows Today counts
	hides     map[string]int       // in a filter, the rows each of its folds hides directly

	outlineOrder map[string]int // traversal ranks, derived in scan for Today ties

	repeat       repeatAct
	undo, redo   [][]outline.Op
	count        int                 // pending outline count; zero means absent
	undoGroup    []outline.Op        // inverses collected by a counted reorder
	prefix       string              // a pending g or z, or i after an operator
	operator     string              // pending d, y, > or <, or c (cc only)
	replaying    bool                // the dot key is typing: what it types is not remembered again
	textRepeat   textAct             // the last change made inside a row
	textRegister string              // what y, d, c and x inside a row last took
	charFind     charFind            // the last f, F, t or T inside a row
	opCount      int                 // count before the operator
	register     string              // session-local serialized rows
	copied       string              // what y last took, which a delete does not replace
	flashed      map[string]bool     // the rows y last took, lit while they flash
	flashGen     int                 // which copy is flashing
	closeFrame   int                 // the frame of closeSweep a finished row's glyph is drawn in, from 1; 0 when none
	Bell         bool                // ring the terminal's bell when a change finishes rows as done (DOCKET_BELL)
	Tint         bool                // tell Docket.app the project colour its title bar takes (DOCKET_TINT)
	tinted       string              // the tint last told, so each is told once
	blurred      int64               // when the window last lost focus, 0 while it has it
	startRow     string              // the row named by the last Start here cue
	pulsing      bool                // a frame of the doing row's pulse is due
	riseFrame    int                 // how far the week's bars have risen once the day is done, from 1; 0 when still
	riseGen      int                 // which rise a frame belongs to
	glideFrom    int                 // the row the pane was drawn from before a jump
	glideFrame   int                 // the frame a jump's scroll is drawn at, from 1; 0 when still
	glideGen     int                 // which glide a frame belongs to
	seen         string              // the day markSeen last noted
	context      string              // the context the user is in, set with :context; "" when none
	contextDay   string              // the day the context was set on; it lasts until that day turns
	here         hereRows            // which rows are of the context, read when a row or it changes
	lookedBack   string              // the Monday whose week lookBack has said
	past         map[string][]string // lines kept on each recalling prompt, oldest first
	centre       bool                // the cursor has landed somewhere: show it mid-pane if off screen
	scroll       byte                // zt zz zb: draw the cursor's row at the top, middle or bottom
	nudge        int                 // Ctrl+E Ctrl+Y: rows to scroll the pane by, the cursor kept on it
	find         string              // the last filter kept or dropped, for n and N
	changes      []string            // the rows changed this session, oldest first, for g; and g,
	changeAt     int                 // where g; and g, stand in changes
	findHere     string              // the row that filter's &. stands for
	picked       map[string]bool     // the selection
	sweep        string              // anchor row of a live sweep
	sweepBase    map[string]bool     // picks made before the sweep
	lastPicked   map[string]bool     // the selection last cleared, for gv
	typedAt      typedSpot           // where typing in a row last ended, for gi
	last         map[string]string   // each place's cursor row, for coming back
	hideClosed   bool
	numbers      bool // rows say how far they are from the cursor
	quit         bool
	edit         *editor
	ask          *prompt
	help         bool
	helpTop      int     // first visible help line
	helpPend     string  // a g or z waiting for its second key in help
	helpCount    int     // a count typed in help, for the key after it
	helpFind     *editor // the help's search line while it is typed
	helpFrom     int     // where help stood when its search line opened
	helpQuery    string  // what help is searched for; n and N step through it
	helpHit      int     // the help line of the match stood on
	msg          string
	bodyDrawn    bodyCache // the body last drawn, wrapped
	pendingCmd   tea.Cmd   // command produced by normalKey for Update to deliver
	fadeAt       time.Time // when the place on screen began to ease in; zero when none
	fadeGen      int       // which fade the frames on their way belong to
	recorded     bool      // a key made an undo step, so its outcome is the user's
	msgSeen      string    // the message last drawn, and when it was first drawn
	msgSince     int64
	motion       motion // what moves while the pane settles after a key
	carriedRule  string // in Today, the day every carried pick shares when the rule names it; "" when it does not
}

func newModel(tree *outline.Tree, backend Backend, folds map[string]bool, now func() int64) *Model {
	if folds == nil {
		folds = map[string]bool{}
	}
	m := &Model{
		tree:    tree,
		backend: backend,
		folded:  folds,
		picked:  map[string]bool{},
		last:    map[string]string{},
		now:     now,
		newID:   store.NewID,
		openURL: openURL,
	}
	if v, err := backend.Meta(metaHideClosed); err == nil {
		m.hideClosed = v == "1"
	}
	if v, err := backend.Meta(metaNumbers); err == nil {
		m.numbers = v == "1"
	}
	if v, err := backend.Meta(metaHistory); err == nil && v != "" {
		var h history
		if json.Unmarshal([]byte(v), &h) == nil {
			m.undo, m.redo = h.Undo, h.Redo
		}
	}
	m.past = map[string][]string{}
	if v, err := backend.Meta(metaPrompts); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &m.past)
	}
	m.syncDir, _ = backend.Meta(metaSyncDir)
	m.readContext()
	m.ensureFixed(inboxID, "Inbox")
	m.ensureFixed(filtersID, "Filters")
	m.backedUp = m.today().Format("2006-01-02")
	m.syncStart(false)
	m.askPicks()
	m.rebuild()
	// Launch where the day's work is, or among the projects when nothing
	// has been picked yet.
	if len(m.lists[kindToday]) > 0 {
		m.open(entry{kind: kindToday})
	} else {
		m.open(entry{kind: kindProjects})
	}
	return m
}

// Init asks for the background and turns on the terminal's light and dark
// reports (mode 2031), which arrive whether or not the window has focus.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tick(), m.syncCmd(), m.copyCmd(), m.picksCmd(), tea.Raw(ansi.SetModeLightDark), tea.RequestBackgroundColor)
}

// reload reads the outline again from the database, keeping the cursor on
// its row.
func (m *Model) reload() bool {
	tree, err := m.backend.Load()
	if err != nil {
		m.msg = "could not read the outline: " + err.Error()
		return false
	}
	cur := m.current()
	m.tree = tree
	m.askPicks()
	m.refilter()
	m.rebuild()
	m.seek(cur)
	return true
}

// refresh reads the outline again when another window on this database has
// changed it. It waits while a row is being typed, since that row exists
// only here.
func (m *Model) refresh() {
	if m.edit != nil {
		return
	}
	if stale, err := m.backend.Stale(); err == nil && stale {
		m.reload()
	}
}

// placeKey names a place for remembering its cursor.
func placeKey(p place) string { return p.list + "|" + p.root }

// leave remembers where the cursor was, and forgets the rows on screen so
// the next place is read fresh.
func (m *Model) leave() {
	if cur := m.current(); cur != "" {
		m.last[placeKey(m.at)] = cur
	}
	m.vis = nil
}

// arrive puts the cursor back where it was the last time this place showed.
func (m *Model) arrive() {
	m.rebuild()
	if m.at.query != "" {
		m.cursor = m.firstMatch()
	}
	m.seek(m.last[placeKey(m.at)])
	m.land()
}

// Notice shows a message on the status line until the next key.
//
// The opening's welcome is the first thing read, so a notice that is no
// alarm follows it; one saying something was not written leads, and alone,
// so it is drawn as the alarm it is.
func (m *Model) Notice(msg string) {
	if m.msg == "" || failing(msg) || failing(m.msg) {
		if !failing(m.msg) || failing(msg) {
			m.msg = msg
		}
		return
	}
	m.msg += " · " + msg
}

// rebuild recomputes the visible rows and the sidebar, and keeps the cursor
// inside the rows.
func (m *Model) rebuild() {
	cur := m.current()
	m.scan()
	if m.at.list == kindUnlocked && m.at.unlockScan != m.scanned {
		m.at.unlockScan = m.scanned
		m.at.rows = m.lists[kindUnlocked]
		if m.at.query != "" {
			m.refilter()
		}
	}
	if m.at.list == kindToday {
		m.sortToday(m.at.rows, m.at.carried, m.at.sunk)
		if m.at.nextToday != "" && !m.readyPick(m.at.nextToday) {
			m.at.nextToday = ""
		}
	}
	// A closed row, or one of another context, that was on screen stays
	// until the place is left, so changing a row never pulls it from under
	// the cursor.
	onScreen := map[string]bool{}
	for _, v := range m.vis {
		onScreen[v.id] = true
	}
	hidden := func(id string, inOutline bool) bool {
		if inOutline && !m.hiddenRow(id) || !inOutline && !m.elsewhere(id) {
			return false
		}
		if !onScreen[id] && !m.at.kept[id] {
			return true
		}
		if m.at.kept == nil {
			m.at.kept = map[string]bool{}
		}
		m.at.kept[id] = true
		return false
	}
	m.vis = m.vis[:0]
	m.paneTotal = taskTotals{}
	m.paneReady = 0
	countRow := func(id string) {
		t := m.totals[id].own
		// A held unpicked row still draws, but it is no longer work for Today.
		// Keep counting the done rows, including a finished carry.
		if m.at.list != kindToday || m.inToday[id] || t.done > 0 {
			m.paneTotal.add(t)
		}
		if m.at.list == kindToday && m.inToday[id] && m.ready[id] {
			m.paneReady++
		}
	}
	if m.at.query != "" {
		// A filter shows every row it found but those under one of its own
		// folds. It counts every match, folded or not, as an outline does.
		m.hides = map[string]int{}
		fold, under := "", -1 // the fold being skipped and its depth
		for _, v := range m.at.hits {
			if !m.live(v.id) {
				continue
			}
			if m.at.matched[v.id] {
				countRow(v.id)
			}
			if under >= 0 && v.depth > under {
				if v.depth == under+1 {
					m.hides[fold]++
				}
				continue
			}
			fold, under = "", -1
			m.vis = append(m.vis, v)
			if m.isFolded(v.id) {
				fold, under = v.id, v.depth
			}
		}
	} else if m.at.list != "" {
		for _, id := range m.at.rows {
			if m.live(id) && !hidden(id, false) {
				m.vis = append(m.vis, visRow{id, 0})
				countRow(id)
			}
		}
	} else {
		var walk func(parent string, depth int)
		walk = func(parent string, depth int) {
			for _, id := range m.tree.Children(parent) {
				if hiddenTop(id) || hidden(id, true) {
					continue
				}
				m.vis = append(m.vis, visRow{id, depth})
				if !m.folded[id] {
					walk(id, depth+1)
				}
			}
		}
		walk(m.at.root, 0)
		m.paneTotal = m.totals[m.at.root].under
	}
	m.cursor = max(0, min(m.cursor, len(m.vis)-1))
	for id := range m.picked {
		if !m.live(id) || m.at.list == kindUnlocked && m.unlocked[id] == "" {
			delete(m.picked, id)
			delete(m.sweepBase, id)
		}
	}
	if m.at.list == kindToday || m.at.list == kindUnlocked {
		m.seek(cur)
	}
}

// flat refuses an act that needs the whole tree in view: while a list or a
// filter is showing, a row's siblings are not all on screen.
func (m *Model) flat() bool {
	switch {
	case m.at.query != "":
		m.msg = keysIn("clear the filter first (`Esc`)")
	case m.at.list != "":
		m.msg = keysIn("a list has no order: `h` shows the row where it lives, `Enter` works inside it")
	default:
		return false
	}
	return true
}

// single refuses an act that works on one row while several are selected.
func (m *Model) single() bool {
	if len(m.picked) > 0 {
		m.msg = keysIn("that works on one row: press `Esc` to clear the selection")
		return false
	}
	return true
}

// prevSibling is the row drawn above id among its siblings.
func (m *Model) prevSibling(id string) string {
	if prev := m.tree.PrevSibling(id); !hiddenTop(prev) {
		return prev
	}
	return ""
}

func (m *Model) current() string {
	if m.cursor < len(m.vis) {
		return m.vis[m.cursor].id
	}
	return ""
}

// land asks for the cursor's row to be shown mid-pane when the pane was not
// showing it, so a row reached from afar is read with what is around it.
func (m *Model) land() { m.centre = true }

// firstMatch is where the first row a filter found is drawn, since in
// context the rows above it are only there to place it. With no filter it
// is the first row.
func (m *Model) firstMatch() int {
	for i, v := range m.at.hits {
		if m.at.matched[v.id] {
			return i
		}
	}
	return 0
}

// seek puts the cursor on id when it is visible.
func (m *Model) seek(id string) {
	for i, v := range m.vis {
		if v.id == id {
			m.cursor = i
			return
		}
	}
}

// reselect brings back the selection last cleared, the rows of it shown
// here, as Vim's gv. A selection standing now becomes the one gv returns to.
func (m *Model) reselect() {
	if len(m.lastPicked) == 0 {
		m.msg = keysIn("no selection to bring back: `v` selects a row, `V` sweeps")
		return
	}
	shown := map[string]bool{}
	for _, v := range m.vis {
		if m.lastPicked[v.id] && (m.at.query == "" || m.at.matched[v.id]) {
			shown[v.id] = true
		}
	}
	if len(shown) == 0 {
		m.msg = "none of the last selection's rows are shown here"
		return
	}
	if len(m.picked) > 0 {
		m.lastPicked = m.picked
	}
	m.picked = shown
}

func (m *Model) today() time.Time { return time.UnixMilli(m.now()).Local() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	return model, tea.Batch(cmd, m.keepPulse(), m.noteMessage(), m.noteTint())
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case pulseMsg:
		m.pulsing = false
		return m, nil
	case restMsg:
		return m, nil
	case motionMsg:
		m.stepMotion(msg)
		return m, nil
	case historyMsg:
		m.historyDone(msg)
		return m, nil
	case picksMsg:
		m.picksDone(msg)
		return m, nil
	case glideMsg:
		if msg.gen == m.glideGen {
			m.glideFrame = msg.frame
		}
		return m, nil
	case riseMsg:
		if msg.gen == m.riseGen {
			m.riseFrame = msg.frame
		}
		return m, nil
	case tea.BackgroundColorMsg:
		m.paint(msg.Color, msg.IsDark())
		return m, nil
	case tea.BlurMsg:
		m.blurred = m.now()
		return m, nil
	case tea.FocusMsg:
		m.welcomeBack()
		// The terminal may have changed its colours while away, as Docket.app
		// does when macOS turns dark or light.
		return m, tea.RequestBackgroundColor
	case uv.DarkColorSchemeEvent, uv.LightColorSchemeEvent:
		return m, tea.Batch(tea.RequestBackgroundColor,
			tea.Tick(recolorAfter, func(time.Time) tea.Msg { return recolorMsg{} }))
	case recolorMsg:
		return m, tea.RequestBackgroundColor
	case tickMsg:
		m.backup()
		m.markSeen()
		m.expireContext()
		if m.now()-m.copiedAt >= copyEvery.Milliseconds() {
			m.copyStart(false, false)
		}
		m.refresh()
		m.syncSettle()
		m.syncStart(false)
		m.rebuild()
		return m, tea.Batch(tick(), m.syncCmd(), m.copyCmd(), tea.RequestBackgroundColor)
	case flashMsg:
		if msg.gen == m.flashGen {
			m.unflash()
		}
		return m, nil
	case sweepMsg:
		if msg.gen == m.flashGen && m.closeFrame > 0 {
			m.closeFrame = msg.frame
		}
		return m, nil
	case fadeMsg:
		return m, m.stepFade(msg)
	case copyDoneMsg:
		m.copyDone(msg.done)
	case syncDoneMsg:
		m.syncHeld = &msg
		m.syncSettle()
		m.rebuild()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.PasteMsg:
		m.msg = ""
		m.paste(msg.Content)
		m.rebuild()
	case tea.KeyPressMsg:
		m.msg = ""
		m.refresh()
		if msg.String() == "ctrl+c" {
			if m.edit != nil {
				m.finishEdit()
			}
			if m.ask != nil && m.ask.kind == askCapture {
				m.capture(string(m.ask.ed.buf))
			}
			m.ask = nil
			m.syncQuit()
			m.copyQuit()
			return m, m.quitCmd()
		}
		outlineKey := !m.help && m.edit == nil && m.ask == nil && !m.sideFocus
		tree, gen := m.tree, m.tree.Gen()
		left, done := m.picksLeft(), m.doneToday
		picksBefore, readyBefore := m.inToday, m.ready
		shown, help, typing := m.shownKey(), m.help, m.typingFilter()
		m.recorded, m.closing = false, closing{}
		var before []visRow // the rows drawn before the key, for what moves after it
		undone := len(m.undo)
		if outlineKey && motionEvery > 0 {
			before = slices.Clone(m.vis)
		}
		switch {
		case m.help && m.helpFind != nil:
			m.helpFindKey(msg)
		case m.help:
			m.helpKey(msg.String())
		case m.edit != nil:
			m.editKey(msg)
		case m.ask != nil:
			m.askKey(msg)
		case m.sideFocus:
			m.sideKey(msg.String())
		default:
			m.normalKey(msg.String())
		}
		// Outline navigation and pending grammar use the existing visible rows.
		// Place and fold changes rebuild explicitly in their handlers.
		if !outlineKey || m.tree != tree || m.tree.Gen() != gen {
			m.rebuild()
		} else {
			// The sidebar still follows a minute turning over between keys.
			m.scan()
		}
		if m.resumed != "" {
			if m.msg == "" {
				m.msg = m.resumed
			}
			m.resumed = ""
		}
		m.sayDoing()
		m.sayPutDown()
		m.sayDue()
		m.sayDayDone(left, done, picksBefore, readyBefore)
		m.sayProjectDone()
		m.sayTwin()
		m.lightClosed()
		if before != nil && m.tree == tree && !m.help && m.edit == nil && m.ask == nil && m.shownKey() == shown &&
			(m.tree.Gen() != gen || len(m.vis) != len(before)) {
			var moved map[string]bool
			if len(m.undo) > undone {
				moved = movedRows(m.undo[len(m.undo)-1])
			}
			m.startMotion(before, moved)
		}
		// Another place, or help opening, eases in; closing help returns at once.
		if m.help && !help || !m.help && !typing && !m.typingFilter() && m.shownKey() != shown {
			m.startFade()
			m.askHistory()
		}
		if m.quit {
			m.syncQuit()
			m.copyQuit()
			return m, m.quitCmd()
		}
		m.syncSettle()
	}
	cmd := tea.Batch(m.pendingCmd, m.syncCmd(), m.copyCmd(), m.historyCmd(), m.picksCmd())
	m.pendingCmd = nil
	return m, cmd
}

// startFlash lights a copy until its own timer ends it; a copy made sooner
// takes the light over.
func (m *Model) startFlash() tea.Cmd {
	m.closeFrame = 0 // a copy lights what it took, and sweeps no glyph
	m.flashGen++
	gen := m.flashGen
	return tea.Tick(flashFor, func(time.Time) tea.Msg { return flashMsg{gen} })
}

// unflash puts out whatever a copy lit, in the outline and on the line.
func (m *Model) unflash() {
	m.flashed = nil
	m.closeFrame = 0
	if m.edit != nil {
		m.edit.flash = [2]int{}
	}
	if m.ask != nil {
		m.ask.ed.flash = [2]int{}
	}
}

# Docket v2

A keyboard-only terminal outliner for one person with dozens of projects.
Every row is edited in place, metadata is typed as sigils, and a sidebar shows
which projects need attention. This file is the contract: a change that breaks
a rule here changes this file first.

## Rules

1. **Nothing asks a question.** No confirmations and no dialogs. Delete is
   instant; undo is the safety net. A key that cannot act says so on the
   status line and names the way that works, as `this row has no link: L
   makes one`.
2. **Rows never move by themselves.** Changing a row's state leaves it where
   it is. Only the user reorders: by moving a row, or by pinning it with `^`.
   Today and a flat filter draw closed rows after the rest, but they read
   that order only when opened or read again with `:e`, so a row closed
   there stays put until then.
   Unlocked is a list of cues. Each cue leaves when it is handled.
3. **One way to do each thing.** No menu or palette repeats a key. Reaching
   the same rows by a count, a selection or a motion is the grammar, not a
   second route.
4. **Keys follow a grammar.** A key in the outline is a motion, an operator,
   or an act on rows; a count goes before any of them. A key that is none
   of these is not added. The six characters that open the stamp line
   (`#` `@` `$` `*` `-` `~`) are the row grammar typed on a row. The word
   motions `w` `b` `e` step into a row's text, where the same grammar reads
   characters instead of rows; `gn` and `gN` step in on what the last
   filter found, and `k` on the first row steps into the body of the row
   the pane opens, where it reads lines as well. The navigation aliases are the arrows,
   `Ctrl+F` `Ctrl+B`, `PgDn` `PgUp` and `Home` `End`. `zt` `zz` `zb` say
   where in the pane the cursor's row is drawn and change nothing else;
   `Ctrl+E` `Ctrl+Y` scroll the pane under the cursor, moving it only to
   keep it on the pane, and `gS` steps the row Start here names, changing
   nothing else.
5. **Every keystroke paints within one frame.** The tree lives in memory;
   SQLite is written when a change is committed, never while typing. What
   the sidebar states is derived again only when a row has changed or the
   minute has turned, so a typed letter never walks the outline. A test
   holds moving and typing to 16 ms on an outline of 10,000 rows, and to
   32 ms on CI's shared Linux runners alone.
6. **Chrome is the sidebar, one header line and one status line.**

## Model

- One kind of row, in a tree. The root is the empty ID; top-level rows are
  projects. A row with a state is a task; a row without one is a note or a
  heading. Any row may carry a body: free text, read and written at the top
  of the pane when the row is opened (see Body).
- A row is `id`, `parent`, `pos`, and a set of named string fields. Fields are
  the truth; the sigil line on screen is rendered from them and parsed back
  into them.
- Every change is one of three operations: `insert`, `set` (one field of one
  row), `move` (parent and position). There is no delete operation: a row is
  retired by setting its `deleted` field, so every operation is undone by
  another operation.
- `pos` is a fractional string key, so a row is placed between two siblings
  without renumbering either.
- A move under the row itself or one of its descendants is refused.
- When a row was last edited is when any of its fields was last written,
  read from the stamps `fields` keeps; a move is not an edit, and nor is
  `todaypos`, Today's own order. `~~` filters on it and `:sort ~~` orders by
  it, so sorting or archiving rows never makes them look freshly edited.

### Fields

| Field | Meaning |
| --- | --- |
| `text` | The row's title |
| `deleted` | Tombstone |
| `state` | `open`, `doing`, `waiting`, `done`, `canceled`, `parked`; unset is a note |
| `flag` | The single priority mark `!` |
| `due` | A hard deadline, a calendar day. Never "when I plan to do it" |
| `tags` | Space-separated, normalised; a tag may carry a value, as `est=2h` |
| `changed` | When `state` last changed, for Waiting and Stale ages |
| `today` | The day the row was picked for Today |
| `todaypos` | Fractional position in Today; read only while the row is in Today |
| `week` | The Monday of the week the row was put in focus for |
| `month` | The first day of the month the row was put in focus for |
| `start` | Not before this day, a calendar day |
| `repeat` | An interval, as in `2w`: the row comes back after it is closed; a waiting row with a start day and no deadline comes back while it waits instead (see Follow-up) |
| `link` | The row this one points at |
| `color` | A project's colour: a name, or a hex value as `#rrggbb` |
| `context` | Where the work is done: one name, normalised as a tag without a value |
| `pin` | The row is drawn before its unpinned siblings |
| `body` | Free text under the row's line, lines and blanks kept as typed; never read for sigils |
| `resume` | Where the row's work was left off: one line, written with `R` (see Left off) |
| `check` | What to verify before the row is delivered: one line, written with `C` (see Deliveries) |
| `completion` | Identity of a task completion, so the next completion can be acknowledged on its own |
| `unlockack/…` | Acknowledgement of one prerequisite completion, kept independently of later ones |
| `done/…` | A day a repeating row was closed on, as `done/2026-12-12`; one field a day, so undo and sync act on each alone |

## Storage

SQLite, one file, local to the machine. It must never sit in a folder a file
sync tool copies.

- `ops` is the append-only log: every operation with a stamp.
- `rows` and `fields` are the current state, written in the same transaction
  as the log entry. `fields` keeps one stamp per field and `rows` one for the
  last move, which is what a later merge needs to resolve conflicts per field.
- A stamp is `milliseconds-counter-device`, issued by a clock that never runs
  backwards, and sorts bytewise in issue order.
- `folds` and `meta` are this machine's view state and settings. They are
  not logged.
- Adding a field needs no schema change.

**Not a text file, by choice.** TaskPaper keeps the outline in a plain file
any editor, `grep` or `git` can read. Docket does not: a row needs an
identity that survives an edit for undo across restarts, per-field sync,
links and Today's order, and a text file loses it whenever someone else's
editor saves. The text stays one command away instead: `:export` and
`docket ls` write the row grammar, `:import`, paste and `docket add` read it
back, and the daily backups are whole copies. Editing the outline in an
outside editor and reconciling it back is not planned.

**A save that fails changes nothing.** If a change cannot be written, it is
taken back out of memory and the status line says so; the screen never shows
what the disk does not hold.

**Undo is kept.** The undo and redo stacks, 200 steps deep, are stored on
this machine beside the folds and survive a restart. They are not logged and
will not sync: each step undoes a change made here.

**Prompt lines are kept.** The filter, stamp and command lines each
remember the last 50 lines they were given, on this machine beside the
folds, across restarts. They are not logged and do not sync.

**Backups.** The first launch of each day writes a whole copy of the
database to `backups/docket-YYYY-MM-DD.db` beside it, before the outline is
read or changed, and keeps the newest 14. A session left open takes each
later day's copy when the day turns over. Restoring is copying one over the
live file. A failed backup is said on the status line and does not stop the
work.

**Copies off this machine.** `:backup` keeps copies of the database in a
folder another machine can reach, so a lost disk does not take the backups
with it. By default the folder is `Docket Backups` in iCloud Drive, when the
machine has iCloud Drive and the database is at its usual place; one named
by `DOCKET_DB`, as `just run`'s `dev.db`, has no default, so a trial outline
never reaches iCloud unasked. Each copy is a whole snapshot, as a backup is,
written as `<device>/docket-YYYY-MM-DD.db` under the folder: the day's file
is replaced by each later copy that day, each database keeps the newest 14
of its own, and the device names one database, so two Macs on one iCloud
account, or two databases on one Mac, never write the same file.

- A copy is made at launch, every hour the session stays open, and on quit,
  each only when the outline has changed since the last copy to that folder,
  and on `:backup`, changed or not.
- The snapshot is taken beside the database and then written to the folder
  away from the keys, under a temporary name that is renamed once whole, so
  a slow folder never holds up a keystroke and a syncing tool never carries
  half a copy. Only the copy on quit is waited for.
- `:backup` copies now and says where; `:backup folder` names the folder,
  kept on this machine, and copies to it; `:backup off` stops the copies
  until `:backup` turns them on again, at the default folder.
- A folder named to `:backup` or `:sync` is read as a path, not by a shell:
  a backslash before a character is dropped, so `Mobile\ Documents` pasted
  from a terminal names `Mobile Documents`, and a leading `~/` is the home
  folder. One that is not then a full path is refused, since Docket.app and
  a terminal start in different folders. A backup folder whose parent does
  not exist is refused, and a copy makes only the folder and the device's
  folder in it, so a misnamed folder or a drive signed out fails on the
  status line instead of becoming a local tree no one looks in.
- The folder is never the sync folder, inside it, or around it, since the
  database never goes there: `:backup` and `:sync` each refuse the other's
  folder, and a default that falls inside the sync folder is said and not
  used.
- A copy that fails is said on the status line and does not stop the work.
  The local daily backups go on as they were.

**A copy is another machine.** A database remembers the machine and the
path it was named on. Opened anywhere else, as a file copied to a second
machine or to a second place on this one, it takes a new sync name and says
so once. Two databases never share a name, since each would write the same
sync file and pass over the other's lines as its own. A backup restored
over the file it was taken from is not a copy and keeps its name.

### Sync

`:sync folder` shares the outline with other machines through a folder that
any file syncing tool carries. The database never goes in that folder.

- Each machine appends its own operations to `<device>.ops` there, one JSON
  object a line, and reads every file. No file has two writers. A last line
  the machine never finished writing is cut before the next is added.
- A remote operation is applied by its stamp, per field: the newest write to
  a field wins, and the newest move of a row. Renaming a row on one machine
  and closing it on another keeps both. The same field written on both keeps
  the later one; the earlier stays in the log.
- Applying is idempotent and does not depend on arrival order, so machines
  that have seen the same operations hold the same outline.
- An operation on a row, or under a parent, that has not arrived yet waits
  until it has. A last line still being copied is left for the next pass.
- Two machines can each move a row under the other's. Every machine breaks
  that loop the same way when it loads: the row in it that moved last is
  shown at the top level. Nothing is lost.
- After reading, the clock takes the newest stamp seen, so what is written
  next is newer than everything received even if the wall clock is behind.
- A machine reads its own file too, so a database restored from a backup
  gets back what the backup lacks.
- A copy that took a new name writes out, once, everything it held when it
  was copied, whoever made it: the machine it came from may never sync.
- Each file is read from where the last pass stopped, so a pass costs what
  is new and not the length of the log. A file found replaced, or a folder
  not used before, is read from the top.
- A whole line that cannot be read stops that file there, since a tool
  copying in pieces may yet fill it in; nothing after it is applied. If the
  next pass finds it unchanged the sidebar says `sync stuck` in the alarm
  colour and the status line names the file and the line, until the file is
  whole again.
- Sync runs at launch, once a minute, on quit, and on `:sync`. The work in
  the folder is done away from the keys, so a slow folder never holds up a
  keystroke; only the pass on quit is waited for. A pass does not start
  while a line is being typed, and one that ends then is applied when the
  line is kept. `:sync off` stops it.

Undo on one machine is a new operation, so it reaches the others. A row
added under a row that another machine deleted meanwhile is hidden with it,
and returns if the delete is undone. Folds, settings and the undo stacks
stay on their machine. The log is never compacted.

The sidebar's last line says `synced HH:MM`, with a count of operations
still waiting for a row, or `sync failed` or `sync stuck` in the alarm
colour; the status line gives the reason. Work goes on either way.

Convergence is tested by three machines making random changes, moves that
loop and deletes among them, while their files reach one another late, out
of order and cut short. Once every file has arrived whole, all three must
hold the same outline, with every live row reachable.

### Two windows

Two windows may be open on one database. Each notices the other's writes
at its next key, at each save, and once a minute, and reads the outline
again; it waits while a row is being typed, since that row exists only
there. A write passes every stamp already in the log, so no two stamps are
alike and the latest write is the newest whichever window made it. Each
window keeps its own undo history for the session; the stored one is
whichever was written last.

## Screen

```
  Inbox                1 │ docket-rewrite  · 3 to do
  Today                3 │   ▾ Storage: ━━─── 1/3
  Waiting              2 │ ▌ │ ○ Decide op-log format ! @fri
  Stale                9 │   │ │ · per-field, clock-stamped
                         │   │ ● Prototype row parser
▌ Projects               │   │ ✓ Audit grammar reuse
  docket-rewrite         │   ▾ TUI:
  blog               12d │   │ ○ Sidebar counts
  tax-2026         @ 3d  │
  homelab              ∅ │
                         │
  31 parked projects     │
Inbox › Buy milk %home
```

### Header

After the place’s name, the header states the open, doing and waiting tasks
as `14 to do`, followed by their readable `#est` sum, as `14 to do · 6h30m`.
An outline counts every such row under its root, folded or not; a list counts
its held rows and a filter its held matches, excluding context ancestors.
Zero tasks says nothing. Today leads with the work that can be acted on,
as `2 ready`. This counts open and doing picks with text that are neither
blocked nor deferred. Waiting picks and other outstanding picks are counted
separately, as `1 waiting` and `1 on hold`, as room allows. Today says
`all 5 done` in the accent colour when nothing is left. When the only
remaining picks shown are waiting, it says `2 waiting` and skips estimates
and workload cues. An unpicked row stays in the pane but stops counting as
remaining work. A deadline due today or already overdue is then the only
thing said: the counts and workload below wait for a calm day, so the
header of a day with an alarm reads as one fact, as `10 ready · 48
overdue`. The earliest near deadline
reads as `next due Wed` in the warning colour, or as an overdue count in
the alert colour. The usual day is the median of the rows
done on each of the 28 days before today that finished anything, by the day
`changed` names, the lower of the middle two when there is an even number
of them. It is available once five such days exist.

On a day with no such deadline, as room allows, Today adds the count done, the total estimate, followed by what it comes to at the user's pace when there is one, as `3h · ≈ 6h at your pace` (see Your pace), and the
number of picks left with no readable `#est` and no task under them, as
`2 unsized`. When two or more deliveries are near it can also show how
many, the last day they are due by and the name of the soonest, ties in
outline order, as `3 due by Wed · first: Tax report`. The usual workload,
as `usually 3 a day`, is secondary and dim. With
enough history and room, the last seven days appear as bars, today last,
as `7d ▂▅ ▃▇▁`. Each day is drawn against the busiest of the seven, with
a blank when nothing finished and today's bar in the text colour. When
the last pick of the day closes, the bars stand up one day after another,
oldest first and today last, each from the lowest bar, 75 ms a day, and
then stay at their heights: a finished day is seen as well as said.

None of Waiting is the user's to do, so it counts its
rows still waiting instead, as `270 waiting`. The Inbox is emptied by
filing, so it counts what the sidebar counts beside it, every row in it not
yet done or canceled, notes included, as `24 to file`; one number is never
shown two ways side by side. The review list holds projects, not tasks, so it
counts those, as `Review · 43 projects`. These totals and heading progress are derived in
the existing scan, never stored.

The header reads in three weights. The place is in the text colour, and the
rows above it in a breadcrumb are dim, as is everything said about it. A
project with a colour is named in it, as the place or above it. A
project that is parked, done or canceled has no entry in the sidebar, so the
header says which before its totals, as `tax-2026 · parked · 50 to do`. A held
filter is in the accent colour, since it hides rows. When the rows overflow
the pane, the header's right edge says where the pane is among them, as
`Top`, `40%` or `Bot`; it says nothing while every row is on screen, and
gives way to the place when the line is too narrow for both. A line still
too narrow gives up the rows above the place, from the project down, behind
a `…`, as `… › Sidebar  · 3 to do`: the place is what the pane shows, so it
is the last thing cut. A heading in the header drops its colon, as it does
in the pickers and after a flat row.

### Colours and messages

On the status line a message is in the text colour and a standing hint
about keys is dim, so a message is seen to be one. A key or typed word a
message names is drawn as `:help` draws keys, in the accent colour and bold,
until the message rests; backticks in a title or note it quotes mark
nothing. A message that something
was not written (a save, a backup, a sync pass) is in the alert colour, so
it does not pass for a confirmation. A message rests: after 3 seconds it is
drawn dim, as a hint is, so the line is quiet until there is something new
to say; one that something was not written never rests. At launch the
welcome (what was left doing, where to start) is read first, and a notice
that is no alarm, such as a database copied from another place taking a
sync name of its own, follows it; an alarm leads alone.

The screen uses named text, dim, accent, warning and alert roles in two
built-in true-colour palettes. It asks the terminal for its background at
launch, when the window has focus again, once a minute, and when the
terminal reports that the system turned light or dark (mode 2031, which it
turns on at launch and off on exit), at once and again 300 ms later, so a
terminal that changes its colours (Docket.app does, with macOS's
appearance) is followed, focused or not: light selects the light palette, dark selects dark, and dark is
used until an answer arrives or if none does. The cursor, selection, flash
and header backgrounds are mixed from the background the terminal names,
so they sit on any theme's: the cursor a step toward the text colour, the
selection and a copy's flash toward the accent, the header toward an
indigo. Each is eased back toward the pane where the contrasts below would
fail, as far as the pane itself allows them, and never past a third of its
step. Bubble Tea steps colours
down to the terminal's colour profile and removes them for `NO_COLOR`.
There is no theme command or configuration file.

Beside the five roles, each palette holds a shade of every colour name
`~colour` reads, lighter on dark and deeper on light so each stays
readable. None stands near the alert, the warning or a step of the age
gradient, so a project named in red is not taken for one overdue: `red`
is drawn as a crimson, `orange` an amber and `yellow` a gold. A hex colour
is drawn as it is, whichever palette is in use. Tags
are told apart by a ramp of eight colours, kept clear of the alert and
warning colours. A tag's colour is fixed by its name, without its value,
hashed by FNV-1a, so a tag keeps it on every machine and a tag added later
repaints none of the others; two tags sharing a colour is expected.

The focused cursor row keeps its `▌` mark and has a background across the
pane's full width, on every wrapped line. Selected rows keep `┃` and use
a selection background of their own, a teal, including when the cursor is
on one. It stands further from the cursor's background than that does from
the pane, so a selected row is not taken for the cursor, and a copy's
flash stands as far from it in turn. On that background dim text is drawn
a step nearer the text colour, so it keeps a contrast of 4.5 to 1 there in
both palettes.
The sidebar, review and Stale draw age on one fixed scale, in days: dim
under 14, the Stale rule, then the text colour warming smoothly through
pale yellow, yellow and orange to red at 42 and past it. The scale reads
no other age, so a quiet sidebar stays quiet and only work left alone for
weeks is coloured. Waiting uses dim text for age.
The focused pane shades its header in a muted indigo of its own, so focus
is plain even in a pane with no rows and the shade is not taken for the
cursor on the first row; dim text keeps 4.5 to 1 on it in both palettes.
With sidebar focus its entry is shaded instead; the pane’s header and
cursor lose their tint, while selections remain shaded.

**Closed rows recede.** A done or canceled row is dim on the day it
closed, by the day `changed` names, and recedes toward the pane each day
after, half of the way from dim by 28 days, and no further. A project then
reads as the work it has left, while what was finished lately still shows.
The cursor's row and a selected row keep dim, so each reads where it
stands.

### Motion

**The outline's shape moves as it changes.** After a key that changes
the rows the pane shows, in the same place, what changed is drawn moving
for about a tenth of a second, so the eye follows what the key did: a
deleted row fades out where it stood, from dim toward the pane, and the
rows below close up by the motion's middle; a row that appears, unfolded,
pasted or brought back by an undo, eases in from the pane, each a frame
after the one above it; a row indented or outdented is drawn a column
back toward where it was for the first frames, so it slides; and a row
moved settles from a copy's light into its background. The key's outcome
is drawn from the first frame (rule 5); only the motion around it comes
after. Typing, another place, a sync pass and folding away move nothing.

**A finished pass is a moment.** An Inbox with everything filed draws,
in the middle of the pane, a check in the accent, `Everything is filed`,
the day in words and the key that captures, dim; a Today with every pick
closed draws the check and the day centred in the room below its rows,
since its header already counts what was done. Where the room is too small
the Inbox says its one line, as an empty place does, and Today says
nothing more. A held filter or a row being typed shows neither.

**The row in hand breathes.** While exactly one row is doing and the
window has focus, its `●` eases from the accent toward the pane and back
over 2.4 seconds, drawn again every 150 ms, so the one thing in hand is the
one thing that moves. Two rows doing, help, or a window behind others
hold it still in the accent, and no frame is drawn.

**Indent guides.** Each ancestor the pane shows draws a faint `│` under its
glyph down the rows beneath it, a step from the pane toward dim, so the
outline's shape is seen without being read. The guide of the cursor's own
siblings, under their parent, is drawn in dim instead, so the group the
cursor stands in reads at a glance; with sidebar focus none is. A wrapped
row carries its own guide on its later lines when its children follow, so
the line runs unbroken into them. A flat view has no depth and draws none.

### Behind other windows

The terminal's title counts what waits, as
`Docket · inbox 2 · today 3 · overdue 1`: the Inbox and Today as the
sidebar counts them, and the tasks still to do past their deadline outside
parked work; a count of none is left out, so a quiet day reads `Docket`.
The row in hand comes first, with how long it has been in hand as its row
says it, as `Docket · doing Draft report 25m · today 3`, its text cut at 32
characters, or how many rows are doing, as `2 doing`; Docket.app shows it
beside its menu-bar icon. Once that row is past its estimate, as its row
reads it, the title says so in a part of its own after it, as `Docket ·
doing Draft report 45m · past est 30m · today 3`, since a title has no
colour to say it in; Docket.app then draws the row in hand in orange, so
an overrun is seen from the app the time is being lost in. With `DOCKET_TINT=1`, which Docket.app sets, the
pane also sets palette entry 255 (OSC 4) to the colour of the project it is
in, or to its own background outside one, each time that changes, and
resets it on quitting, so Docket.app tints its title bar; Docket draws in
true colour, so the entry is never drawn.
The terminal's progress bar (OSC 9;4) fills as Today's picks are closed, in
the warning state while anything is overdue, and is cleared when nothing is
picked. Both come from the sidebar's scan and are drawn outside the screen,
so rule 6 holds; a terminal that knows neither shows neither. Docket.app
puts the title on its window.

### Sidebar

Drawn from 72 columns up; narrower, it takes the pane only while focused.
It is as wide as its widest entry needs, from 24 columns up to 40, so each
count stays beside its name and each mark in its column. Beside the pane
it widens only while the pane keeps the 45 columns it has at 72, so a
wider window gives the room to a long name before the pane.
Everything in it is derived by one pass over the tree. Nothing is stored.

- **The lists.** Inbox counts its rows not yet done or
  canceled, so it empties as they are filed or finished; Today counts
  picks not yet closed, and shows a dimmed `✓` once every pick is closed,
  so a finished day is told from one with nothing picked. Waiting counts
  rows in that state; Stale counts open
  and doing rows untouched for 14 days, leaving out rows whose start day is
  still ahead. The counts read in two weights: the Inbox's and Today's are
  the user's to do, so they are in the text colour; Waiting's and Stale's
  are not, so they are dim, and past 99 they say only `99+`, since a number
  that large reads as a debt and not as a count. The list's own header
  gives it exactly, as `374 waiting`. This week and This month appear after
  Today while they hold a row, and count and end in `✓` as it does (see This
  week and this month). Unlocked appears after Waiting while
  it has unacknowledged work (see Unlocked work). Waiting and Stale too are
  listed, here and in Go to, only while they hold a row: one emptied while
  open stays in the pane and leaves the sidebar.
- **Saved filters** follow the lists, each as `/name`, in the order
  they were saved, set apart from the lists by a blank line, since they are
  the user's places and the lists are every outline's. The built-in
  filters follow them (see Saved filters and review). They carry no count,
  so the scan stays one pass.
- **Projects** shows every top-level row as one outline. It is where a
  project is added, renamed, reordered, parked or closed, with the ordinary
  keys.
- **Active projects** follow, in the order of the top-level rows: the order
  is the user's, so it never shuffles as work happens. A project with a
  colour is named in it. Each says `@`, the
  sigil a deadline is written with, in
  the warning colour for a deadline within a week or the alert colour and
  bold for one overdue, so the two are not told apart by colour alone, then
  `∅` when
  it holds no task to do, else the whole days since anything inside changed,
  on the fixed age scale (see Colours and messages), so the project left alone for weeks
  is the one the eye finds. One mark speaks for an entry: beside a deadline
  mark the age stays dim. The two stand in columns at the
  sidebar's right edge, as review's do: the mark in one of its own whenever
  any project carries one, left blank on the rest, and the age or `∅`
  right-aligned in the other, so a mark is read down one column whether or
  not an age follows it. The columns never cost a name: a name runs into
  its own blank cells, the sidebar widens for one they would still cut,
  and where it cannot, that name has its marks drawn side by side against
  the edge instead.
- **Parked** projects are a count, as `31 parked projects`: it counts
  projects only, never the parked rows inside an active one. Done and
  canceled projects are not listed. While the pane is inside a parked
  project the count carries the dimmed selection mark, since no entry can;
  it is still not a destination. `/$parked $project` in Projects
  lists the projects it counts.
- **A sidebar taller than its pane** scrolls to keep its selection in view,
  and counts the destinations scrolled out at each edge, dimmed, as `↑ 6`
  on its first row and `↓ 13` on its last. A count is never drawn over the
  selection. The sync line does not scroll with them: from 8 rows up it
  stays at the sidebar's foot, since a pass that failed is an alarm and an
  alarm out of sight is none.

`Tab` gives the sidebar focus, and the status line then says, before its
keys, what the marks on the chosen entry stand for, each led by the mark as
it is drawn: `@ a deadline is overdue · 97d since anything changed`,
`∅ nothing left to do`, `✓ every pick is closed`, and for Stale the rule
that fills it. `j` and `k` show each destination at
once, as do `gg` and `G` or `Home` and `End` (first, last), `Ctrl+D` and
`Ctrl+U` (half a page) and `Ctrl+F`, `Ctrl+B`, `PgDn` and `PgUp` (a page),
where a page is the pane's usable row height in entries, stopping at either
end. A sidebar taller than its pane scrolls by `Ctrl+E` and `Ctrl+Y`, a
line at a time, with the selection kept until it would leave the pane, when
the nearest destination still shown is chosen; `zt` `zz` `zb` draw the
selection at the top, middle and bottom. Scrolled so, the list stays where
it was put while the selection moves inside it, and moves only as far as
to show it. `Enter`, `Tab` or `Esc` returns to the pane. `:` returns focus to
the pane and opens its command line, so `:tutor` works from the sidebar too.

A project's entry is its top-level row, reached by the sidebar's `j` and
`k`, so `dd` on it deletes the project with everything in it, as `dd` on
that row in Projects does: one undo step, and the selection takes the entry
now in its place. On any other entry `dd` changes nothing and names what
works: `:forget name` for a saved filter, `Enter` and then `dd` for rows.
`u` and `Ctrl+R` undo and redo with the focus kept, and a project that
comes back is chosen again.

The same row is renamed in its entry. `A` and `I` type at the end and the
start of its line, `cc` retypes it keeping its fields, `c` with a motion
or a text object (`cw`, `ce`, `c$`, `ciw`) changes that much from its
start, and `w` `b` `e` `W` `B` `E` step into its text, as each does on
that row in Projects. The line takes the entry's place, wrapped to the
sidebar's width, with the caret in it; the pane stays where it is. It is
one row, so nothing carries the typing out of it: `Tab` does not indent,
`Enter` does not split, `Backspace` at the start does not join, and `j`
`k` `n` inside it stay in it. `Enter` or `Esc` ends the typing, as one undo
step, with the focus kept; a name typed out of the list, by `$parked` or
`$done`, gives the selection to the entry now in its place. On any other
entry the keys change nothing and say what works. The status line offers
`A I cc rename it · dd delete it` on a project's entry. Since a project is a
top-level row and nothing in the sidebar adds one, the line then says where
one is added, `o in Projects adds one`, or `o in it adds a project` on
Projects, wherever the whole line still fits. `^` pins the project (see
Pins). No other operator, and no count, acts in the sidebar.

### Pane

The pane shows the rows under one row, or a list.

Another place, reached from the sidebar, a zoom, a jump or a filter chosen,
eases in: for 160 ms the pane is drawn from 30% of the way out of the
background to its own colours, easing out, so the first frame is still drawn
with the key (rule 5) and stepping quickly through the sidebar never shows
an empty pane. The sidebar and the bottom line stay put. A filter narrowing
as it is typed, a motion and a fold fade nothing. `:help` eases in the same
way; closing it returns to the pane at once.

A jump within the pane, by `gg`, `G`, `Home`, `End` or the paging keys,
glides: when it moves the pane three rows or more, the rows are drawn in
four frames 16 ms apart, easing out from where the pane was toward where
it settles, so the eye keeps its place. The cursor is where the jump put it
from the first frame (rule 5); only the rows drawn around it travel. `j`,
`k` and the other motions scroll at once.

- **A project, the Inbox, or Projects** is the outline, edited where it sits.
  The Inbox is an ordinary row with the fixed identity `inbox`, kept first
  among the top-level rows and never drawn among them. The `filters` row is
  the other such row.
- **Today, This week, This month, Waiting and Stale** are flat. A list is read when it is opened and
  holds those rows until it is opened again, so closing or rescheduling a row
  never pulls it from under the cursor. `:e` reads it again in place. Each row names its project; Waiting
  and Stale lead with the longest wait and say how many days. Waiting shows
  a scheduled follow-up as `Follow up Thu`, using its effective start day,
  with `Follow up today` in the warning colour. Its age reads as dim context,
  as `12d waiting`. Stale draws each age against the oldest row shown. The
  age stands in a column at the pane's right
  edge, on the row's first line, right-aligned and as wide as the widest
  age the list holds, as the sidebar's ages stand: a list sorted by age is
  then read down one column, and an age is not taken for the project named
  beside it. A row wraps short of the column, so the column stays clear on
  every line and nothing is cut. A pane that would leave a row's text
  fewer than 16 columns beside it includes the age in the status before
  the project. The row being typed gives up its column while it is.
  Waiting and Stale name a project dim, whatever its colour. Today, review
  and a flat filter name it in its colour. A Stale list is a weight, so when
  the cursor's row has nothing to say, Stale's status line names, dimmed,
  the way to set it down: `:all, then $p parks every row here · u brings
  them back`. It is a hint, not a second route: the keys are the ordinary
  ones.
  In lists and filters, the title and its marks stay on the left. The
  status lines up at the pane's right edge or just before any fixed
  columns. The project or heading comes last when shown. If the status
  does not fit beside the last line of the title, it starts on a new
  line. Each line of status is right-aligned. In Today, tags and estimates
  are drawn on the cursor's row, and a tag the filter matched is still
  drawn on any row.
  Separator dots appear only between fields on the same line.
  Nothing folds in a flat view, so a note there shows `·` whatever it holds
  and counts the rows under it (`+3`) as a task does, unless it is a heading
  that says its progress. A row unpicked in Today stays, as a held row
  does, and is dimmed, so the pick is seen to be gone. Today alone
  has an editable order: `J` and `K` move the cursor's row down and up,
  keeping the cursor on it without moving it in the outline. They refuse
  selections; Waiting, Stale and review refuse both keys. `o`, `O`, `>` and
  `<` are refused in every list. `Enter` works inside a row, from which
  `Esc` returns to the same list. `h` opens the cursor's row among its
  siblings in its parent's outline; `Esc` returns to the held list on that
  row. In review, a top-level row opens Projects. The row stays visible
  even with `:closed` on. `h` refuses a selection, and `l` does nothing;
  neither changes a fold.
- **Launch** on a database with no project and no Inbox row adds and opens
  a `Welcome` tutorial in one undo step, with three saved filters when none
  is saved yet: `/next` (`$next`), `/week` (`@week`) and `/done`
  (`$done ~7d`), each flat over Projects.
  Otherwise it opens Today when
  something is picked for the day, else Projects. `docket add` and `docket ls`
  never add the tutorial.
- **A row wraps** under its own text at the pane's width, each word keeping
  its colour, so nothing is cut; a word wider than the pane breaks across
  lines. The cursor and selection marks run the row's height, and scrolling
  keeps the cursor's row whole when it fits. A row wraps as it is typed;
  when it is taller than the pane, scrolling keeps the caret's line visible.
- **A row's body heads the pane that opens it.** When the pane shows the
  rows under one row, a project, the Inbox or a zoom, with no filter on,
  that row's body is drawn first, folded to its first line unless it was
  opened, with a dimmed rule between it and the rows when there are any.
  Stepped into, it takes the whole pane. Projects and the lists have no row
  of their own, so no body. See Body.
- **Each place remembers its cursor** for the session, so coming back to a
  project lands on the row you left.
- **A row reached from afar is read in context.** When `n` or `N`, a jump,
  the trail, a filter dropped with `Esc` or coming back to a place puts the
  cursor on a row the pane was not showing, that row is drawn in the middle
  of the pane, with what is above and below it. A row already on screen is
  not scrolled, and the other motions scroll no further than they must.
- **Closed rows can be left out.** `:closed` hides done and canceled rows,
  and what is under them, from outlines; the header says so and the setting
  is kept on this machine. A row closed while on screen stays until the
  place is left. Lists and filters name what they show, so they still show
  closed rows.
- **An empty pane says why, and names the key that changes it**, dimmed
  on its first line: `o` in an outline, `a` in the Inbox, `t` for Today,
  and `/next` beside it when a filter is saved under that name, else the
  built-in `/suggest`, since what could be done is where a day's picks
  come from,
  `$waiting` for Waiting, `:closed` when only closed rows are hidden, and
  `Esc` under a held filter that matches nothing.
- **The screen follows the clock.** It is read again once a minute, so a day
  that turns over while the app is open updates Today, deadlines and ages
  without a key press.
- **The context you are in can be named.** `:context home` says where
  the user is, until the day turns. Outlines and lists then show only the
  rows of that context: a row without a context takes its nearest
  ancestor's, so the steps of a `##home` task are home work too, and a
  row with none, its own or above it, is not of the context. An outline
  keeps the rows above one of the context, dimmed below the project, to
  say where it sits, and leaves out the rest, as `:closed` leaves closed
  rows out: one changed while on screen, one jumped to and one pasted
  stay until the place is left. Which rows are of it is read again only
  when a row or the context changes (rule 5). A filter names what it
  shows, so it still shows every row. The header ends with `· [home]`, a
  place left empty by it says `Nothing here for [home]. :context alone shows every
  context.`, and "start here" (see Coming back) and Today's Next name
  only work that can be done here. It is said as `context [home] until the
  day turns: only its rows shown`, adding `· no row has it: ##home gives
  one` when no row has it. `:context` alone clears it, said as `context
  [home] cleared: every context shown`; with none set it says how to set
  one. It is this machine's view state, kept beside the folds with the day
  it was set on: not logged, not synced, and no undo step. The first
  minute of a new day forgets it and says `context [home] ended with the
  day` when nothing else is said; a launch on a later day does not take it
  up.
- **Rows can say how far they are.** `:numbers` shows, before each row, how
  many shown rows it is from the cursor, so a count is read off the screen:
  the row marked 3 is `3j` away and `d3j` takes through it. The cursor's row
  shows its own place instead, counted from 1, as Vim's `number` and
  `relativenumber` together do, so `12G` goes back to where 12 stood. The
  column widens to the digits of the last row's place. It works in outlines, lists and filters, and the setting is
  kept on this machine.

### Today

Today is hand-picked, and a pick stays until it is dealt with: a row is in
Today when its `today` field is the current day, or an earlier day while the
row is still open, doing or waiting. So what a day left undone is still in
Today the next morning, saying when it was picked as `· picked Nov 15`, and
nothing goes out of sight by itself (rule 2); the sidebar counts it, so a
day with leftovers is never shown as finished. A pick from an earlier day
leaves when it is closed or when `t` unpicks it; one closed on an earlier
day has left already. `t` reads a carried pick as picked, so on a mixed
selection it keeps that pick's day and place and adds the others after it.
Nothing is written when the day turns. A
task whose start day is today is in Today too, which is how a row is made to
come back on a date. Today names that day already, so a start day of today
is not drawn there, as the pick's `★` is not. Picks are kept in the order made: `t` assigns a fresh
`todaypos` after the last placed row, overwriting any earlier day's place
in the same undo step. Unpicking leaves that place stored. Rows with a place
come first, sorted by it; rows without one follow in outline order. Before
`J` or `K` moves a row, any missing places are filled in the order shown,
in the same undo step. Ordering is kept across reopening and restarting.
Done and canceled rows come after the open ones, each part keeping that
order. Which rows are closed is read when Today is opened, as which are
carried is, so a row closed or reopened there stays put until Today is
opened again. `J` and `K` keep a row with its part and say so, as at the
rule.

Today reads in two parts. The day's own rows, picked today or starting
today, come first, as if pinned; the picks carried from an earlier day
follow, below a dim rule across the pane. The rule is a line of the pane,
not a row: the cursor, counts and motions pass over it, and it is drawn
only when the day has rows of its own above carried ones. When every
carried pick was made on the same day the rule names it once, as `──
carried from Nov 20 ──`, and the rows below it say nothing of it; picks
carried from different days each say `· picked Nov 20` and the rule names
no day. Each part keeps
its own order by the rule above. Which rows are carried is read when Today
is opened, so a carried row unpicked there keeps its place, dimmed; `t`
picking a row there for today moves it to the end of the day's own rows,
since the act is the user's. `J` and `K` do not cross the rule and say so,
as `carried picks stay below the line: t t picks it for today`.

A pick that will not start is most often a first step too big. While the
cursor in Today is on a pick carried from an earlier day with no task under
it, at any depth, and nothing else is to be said, the status line says it
dimmed, as `picked yesterday: Enter, then o writes a smaller first step`
or `picked 5 days ago: …`. A task that is too big is told sooner: wherever
the cursor is on a pick still to do, or on a `doing` row, whose `#est` is
past 2 hours with no task under it, the line says `est 4h and no step
under it: Enter, then o writes a smaller first step`. With a pace (see Your
pace), the size is read at it, and said too, as `est 1h30m, ≈ 3h at your
pace, and no step under it: …`. Each cue that names a smaller first step
ends with the form that says when the step starts, as `Enter, then o writes
a smaller first step, as after lunch:: call Ana` (see Triggers). Whatever else the
row has to say comes before it, each part set off by a dot: its left-off
note, then its check (see Deliveries). Nothing moves and nothing is
stored.

### This week and this month

A focus is an outcome for longer than a day, as `Ship sync to the laptop`:
an ordinary row, wherever it belongs, with its steps under it. `gw` puts the
cursor's row, a count of rows or the selection in focus this week and `gm`
this month, as one undo step, and again takes them out, as `t` does for
Today. The two are apart: a row may be in either or both, and neither is
read from the other.

- **Today's rule, over a longer span.** A row is in This week when its `week`
  field is the Monday of the current week, weeks running Monday to Sunday,
  or an earlier one while the row is still open, doing or waiting; `month`
  holds the first of the month and is read the same way. Nothing is written
  when the week or the month turns, and nothing asks for a new focus
  (rule 1). A row carried from an earlier span leaves when it is closed or
  taken out.
- **Listed.** This week and This month are flat lists, held as Today is. The
  span's own rows come first and the carried ones below a dim rule, as `──
  carried from Nov 9 ──` or `── carried from November ──`; with no rule, or
  carried from different spans, each says `· picked Nov 9`. Closed rows come
  last in each part, and the order is otherwise the outline's: `J` and `K`
  are refused.
- **Progress.** Each row there with tasks under it says how far they are, as
  a heading does, `Ship sync ━━─── 2/5`, in place of the count of rows under
  it. Only what is under the row counts: a link to an open task is a wait
  (see Links), so it never says what work serves.
- **On the row.** Anywhere else a row in focus says `· this week` or
  `· this month`, dim, so it says which way the key will go.
- **Capture.** `a` with one of them open puts the line in it too, wherever
  the line is filed, saying `picked for this week`.

A focus changes nothing else: Today, `/suggest` and Start here read none of it.

### Finishing a row

A change the user makes that finishes rows says how many the day has
finished, wherever they are, as `3 done today`; one that closes the last
open pick says so too, once, as `today is done: every pick is closed · 4
done today`. Finishing a pick in Today with work left and no newly unlocked
task leads with `Done · 1 left · Next › Send installer to Ana`. Next names
the first open pick ready to start after the cursor in the held Today order,
wrapping to the top if needed. A `›` in the next row's gutter stays as the
cursor moves. `Next` precedes the title when the label fits without
rewrapping the row. It clears on undo or redo, when the next pick becomes
unavailable, or when Today is reopened. A completion that leaves only
waiting picks says `Done · Only waiting picks left`. The cursor and rows
stay in place, and any elapsed time follows the cue.

The rows such a change finished as done are lit for a moment, as a copy
lights what it took, wherever they are drawn, so a row done is seen to be
done: for 300 ms, while its glyph sweeps from a circle filling, `◍` then
`◉`, to the check, in the accent, a third of the light each, and the check
stays dimmed once the light is out. No frame is a state's own glyph, so none
is read as one, and a copy's light sweeps nothing.

With `DOCKET_BELL` set to `1` the same change rings the terminal's bell
once, which Docket.app plays as a sound when its setting asks for one (see
Docket.app); unset, as it is by default, it rings nothing. Canceling, an
undo or a sync pass lights none and rings nothing.

A change that takes one row from `doing` to `done` first says what it took,
wall-clock time from when it went doing: `done in 1h40m`, or `done in 1h40m
· est 30m` with a readable `#est`, and `done · doing since Nov 18` when it
went doing on an earlier day; several rows closed at once say only the rest.
Neither is said when the key has something of its own to say, and an undo, a
sync pass or the day turning over says nothing.

### Capture and pickers

The status line becomes a prompt for five acts, named at its left edge:

- `a` **Inbox ›** files a typed line in the Inbox. A `%name` word files it in
  the project or heading that name matches instead; the line names where it
  will land, and a blank line names `%name`, the one word no other line
  reads. If the destination preview cannot fit beside the draft, it
  appears above the prompt, below any sigil completions. The preview
  calls out the first unmatched `%name`, and each unmatched word stays
  in the text. Opened from Today, the
  line is a pick for the day as well, in the same undo step: the line says
  `picked for Today` after where it lands, and the row joins the held list
  after the day's own picks, as `t` would place it. It is the place
  answering what the line is for, as `o` takes the pin of where it opens,
  not a second route to `t`; `docket add` picks nothing. `Enter` keeps the line
  and asks for the next, saying where that one went, as `added to Alpha ›
  TUI`, or `added to Inbox · picked for Today`; a blank `Enter` or `Esc` closes, and `Esc` keeps what was typed.
- `f` **Go to ›** opens a project, a heading or a list by
  name. A heading opens inside its project: the sidebar stays on the
  project and `Esc` backs out to it. Once something is typed it reaches
  every other row too, by words of its text: the row is named with where
  it lives, and opens among its siblings with the cursor on it, inside its
  project as a heading does, shown even when it is closed and `:closed` is
  on. A row must hold what is typed, at its start, at the start of a word or
  inside; only a place answers to its letters in order. Places come before
  rows on equal match ranks. A row link (see Links) offers the one row it
  names. A blank `f` `Enter` opens the Inbox.
- `F` **Filters ›** opens a saved or built-in filter by name, and lists
  nothing else, so the filters are read together and never crowded out by
  rows that share a word. The saved ones come first, in the order they were
  saved, then the built-in ones; a blank `F` `Enter` opens the first. Go to
  does not offer them: a filter is reached one way (rule 3).
- `L` **Link to ›** points the cursor's row or selection at a row found the
  same way, as described under Links.
- `m` **Move to ›** makes the cursor's row or selection the last children of
  a project, the Inbox or a heading, in screen order. A heading is any live
  row ending in a colon under a project or the Inbox, at any depth; rows
  under a deleted row are excluded. Headings are labelled by their path,
  with colons dropped: `project › TUI › Sidebar`. Projects precede headings
  on equal match ranks. Moving under oneself or a descendant is refused.
  With rows selected and the cursor on a row that is neither selected nor
  under a selected row, a blank query offers `here` at the front, so `m`
  `Enter` moves the selection where `o` would open a row, as described under
  Selection. Typing a name drops the offer.

**A line that stays open says why.** While the bottom line is a prompt it
is the only place left to say anything, so what an `Enter` did or could not
do is said there, after what was typed and in place of the hint, until the
next key: where a captured line went, the word a stamp cannot read, that a
picker matches nothing. One saying that something was not written is in the
alert colour, as on the status line.

The pickers list their matches one per line above the prompt as you type,
best first. `Down` and `Up` walk them, and `Enter` takes the highlighted
match. The list scrolls to keep it in view. A name matches by its start, the
start of a word, anywhere inside, or its letters in order. `Esc` leaves a
picker without acting.

**Recall.** On the filter, stamp and command lines `Up` brings back the
line last kept there, and again the one before; `Down` comes forward, and
past the newest to the line as it was typed. Only lines beginning with what
was typed come back, so `/#h` `Up` walks the filters that began that way.
The filter narrows the pane to each line as it is shown. A line is kept
when it is used: a filter with `Enter`, a stamp when it is applied, a
command with `Enter`; one given twice is kept once, at the newest end.
`Ctrl+P` and `Ctrl+N` are aliases, except where the line ends in a sigil
that lists values: there they walk the list (see Typing sigils). The
command line recalls once its name is finished, so `:sort ` `Up` walks the
sorts given before; until then the same keys complete the name. The
pickers and the capture line keep nothing: in a picker the arrows, `Tab`
and `Shift+Tab` walk the matches.

### Twins

With dozens of projects, the same work gets written twice, and then it is
done once and kept twice. So a task whose title is typed, on a row or on the
capture line, is compared with every other row still to do when it is kept.
A twin is said after whatever the key said, each part set off by a dot, as
`added to Inbox · already in Admin: Renew passport · f finds it`, or `…,
and 2 more · f finds them`; the first named is in outline order, rows with
the same words before rows with one more. Nothing is asked and nothing
changes (rule 1): both rows stand, and `f` with the title's words reaches
the other, since joining them is the ordinary keys, a link or a delete.

- **Alike.** Two titles are read as their words: lowercased, without
  punctuation, held once in any order, without `a` `an` `the` `to` `of`
  `for` `and` `or` `on` `in` `at` `by` `with` `from` `my`, and with the `s`
  of a word over three letters dropped unless it ends in `ss`. They are
  twins when those words are the same, or when the shorter has two words or
  more and the longer adds one, so `Call Ana back` is `Call Ana`'s twin
  and `Call` is no one's.
- **Still to do.** Only a task still to do, open, doing or waiting, is
  compared, and only with rows still to do or parked; a note, a closed row
  and a row above it, whose step may repeat its words, are not twins.
- **Typed, not copied.** It is said only when a title is typed anew: kept
  unchanged, typed again by `.`, pasted or put, a row was meant to be what
  it is, and nothing is said. An undo, a redo and a sync pass say nothing.
- **When kept.** The comparison walks the outline, so it runs once when a
  row is kept, never while typing (rule 5); each row's words are kept
  between keeps until its title changes. `docket add` says it too (see
  Outside the app).

### Rhythm

Work done again and again at a steady pace is a habit nobody set up, and
retyping it is the cost of not having set it up. So when a task still to do
is typed or captured, as a twin is looked for, the same words already done
are read for a pace. A pace is said after the twin, or after whatever the
key said, as `done 4 times, about monthly since July: *1m repeats it`.
Nothing is asked and nothing changes (rule 1); the stamp named is the
ordinary `*` (rule 3), and no key is added.

- **The same work.** Only rows whose words are the same as the task's, read
  as twins read them, count, and only those done: canceled work is no
  habit. A row above or below the task is not counted.
- **Days, not rows.** Each counts on the day it was closed, by its
  `changed`, and two done on one day are one day. It takes 3 days.
- **One pace.** Every gap between those days, in calendar days, fits one
  of `1w` (7 days), `2w` (14), `1m` (30), `3m` (91) or `1y` (365) within a
  quarter of it, so a month of 28 to 31 days is a month and no gap fits
  two. The month named is the first day's, with its year when that is not
  this one.
- **Still kept.** A pace whose last day is more than two of its intervals
  before today has lapsed, and is not said; nor is one of a task that
  repeats already.
- **When kept.** It is read when a twin is, from the same words, under the
  same rules: typed anew, never copied, undone or synced, and never while
  typing (rule 5). Nothing is stored. `docket add` says it too.

### Your pace

An estimate is a guess, and each person's guesses run off the clock by a
share of their own. Every start and finish is in the log, so the outline
knows that share. It reads Today's estimate at the user's own pace, so
whether the day fits is judged against what work takes them, not what it
was hoped to take. No key is added and nothing is asked.

- **A pair.** A task set `doing` and then `done` on the same day, taking a
  minute or more, with a readable `#est` when it was done, is one pair of
  what was guessed and what it took. The time is from the last time it went
  doing, as `done in` reads it. Work left doing overnight also took the
  night, so it says nothing about the guess.
- **The pace.** The median of took over est across the newest 20 pairs,
  once there are 8. A pace within a quarter of the estimates, from 0.75 to
  1.25, already matches them and is not said. A pace below 1 counts too:
  someone who guesses long gets told so.
- **Where it is read.** Today's header says it after the estimate, as `3h ·
  ≈ 6h at your pace`, when the line has room for both, and otherwise says
  only the estimate. The size that marks a pick or a doing row as too big
  (see Today) is read at it. The pick that takes Today past a day of
  estimate, 8 hours as `#est=1d` reads one, says so once, after anything
  else the key says: `Today holds ≈ 10h at your pace, more than a day`, or
  `Today holds 9h est, more than a day` with no pace. The row in hand is
  past its estimate at it too (see On the row), and `fit 25m` reads each
  estimate at it (see Filter).
- **By count.** Estimates say nothing of picks with none, so a day can be
  too full with no hour counted. The pick that takes Today's picks not yet
  closed past twice the usual day (see Header) says so, once, when the
  estimate has not: `Today holds 7 picks, you usually finish 3 a day`. With
  no usual day yet, it says nothing.
- **When kept.** The pairs are read from the log with the picks dodged
  reads: once at launch and when the outline is read again after another
  window or a sync pass wrote to it, away from the keys (rule 5). Each
  change saved adds to them. A pair is known once, by its row and the
  moment it was done. The pace is worked out again only when a pair is
  added. Nothing is stored. A backend with no log has no pace.

### Your hours

Long work is not finished at every hour alike: a day has hours in which it
gets done, and they are each person's own. Every start and finish is in the
log, so the outline knows them, and "start here" reads them, so that those
hours are not spent on small work nor the others on work that will not
move. No key is added, nothing is asked and nothing is stored.

- **A long run.** A task set `doing` and then `done` on the same day,
  taking 30 minutes or more, estimated or not. The time is from the last
  time it went doing, as a pair's is (see Your pace).
- **The hours.** Each of the newest 30 long runs, once there are 10, counts
  once in every clock hour it ran through. The hours counted at least half
  as often as the busiest are the user's hours. When they cover more than
  12 hours of the day, the day is worked evenly and has none to name.
- **Where they are read.** "Start here" alone (see Coming back). In those
  hours it names the first open, ready pick in Today whose `#est` is 30
  minutes or more at the user's pace, as `start here (gs, gS): Draft report, long
  work at an hour you finish it`. Outside them it names the first that
  `/small` finds, as `start here (gs, gS): Email Ana, a small one outside the hours
  you finish long work`. With no pick that suits the hour, Today's first is
  named as before. Nothing is reordered (rule 2).
- **When kept.** The runs are read from the log with the pairs, and the
  hours worked out again only when a run is added (rule 5).

### Getting back

**Home.** `gf` opens the whole project the cursor's row is filed in, or the
Inbox, from a list, a filter or a zoom inside the project. The cursor lands
on the row: the rows above it are unfolded, and a closed row is shown even
when `:closed` is on. The sidebar moves to the project, and it is a jump, so
`Ctrl+O` comes back. On a project's own row, or already in the whole
project, it says so and stays. It is not a second route to `h` (rule 3):
`h` looks at the row among its siblings and `Esc` returns, while `gf`
travels.

**The change list.** `g;` goes back to the row the last change was made on,
and `g,` forward again; a count goes that many changes. Each saved change
notes its row, a run of changes to one row once, up to 100, for this session
only; a saved filter is not one. A change on the cursor's row is passed over,
so `g;` always moves. A row since deleted stands for its nearest live
ancestor. A row on screen is reached as a motion is; elsewhere it opens where
it lives, as `f` opens a row, and that is a jump, so `Ctrl+O` comes back.
The status line says `change 4 of 9`, or that the walk is at either end.
The trail goes where jumps left and the change list where work was done, so
neither repeats the other (rule 3), and marks are still not needed.

**The trail.** `Ctrl+O` goes back to the place the last jump left, and
`Ctrl+I` forward again; a count goes that many places. A jump is a picker
destination opened with `f` or `F` `Enter`, a project reached with `gf`, a Start
here task reached with `gs`, a link
followed with `gl` or taken back with `gL`, a change
reached with `g;` or `g,` in another place, or a sidebar
visit ending in a different place; walking several sidebar entries counts
once, from where `Tab` was pressed. `Enter` zooming, `Esc` backing out, `h`
and the trail keys themselves are not jumps. Going back restores the place's
held rows, filter, zoom, sidebar entry and cursor. A new jump drops the
places `Ctrl+I` would have reached. A place whose root row is no longer live
is passed over. The trail holds 100 places, for this session only; at either
end the status line says so. The picker offers no way back: that would
repeat a key (rule 3). `Ctrl+I` is told from `Tab` by the keyboard protocol
the app asks every terminal for, which Kitty, Ghostty, WezTerm, foot,
Alacritty, iTerm2 and xterm answer, and tmux passes on with `extended-keys
on`. A terminal that answers nothing sends `Tab` for both, so there `Ctrl+I`
gives the sidebar focus and the trail only goes back.

### Links

A row can point at one other row. `L` asks for it by name, as `f` does but
without the lists and the Inbox, and sets it on the
cursor's row, a count of rows or the selection as one undo step. After linking, the row
shows `→` and the text of the row it points at, as that row reads now,
or `→ gone` once that row is deleted. `gl` follows the link: it is a jump,
so `Ctrl+O` comes back. On a row that has a link, a blank query offers
`none` at the front, which takes the link off. A row cannot point at itself.
The link is the field `link`, so it is undone, backed up and synced like any
other change; copy and export do not carry it, since a pasted row is a new
row.

`gx` opens the first address in the row's text,
dropping trailing sentence punctuation as the drawn hyperlink does: a web
address, a Mail message (`message://`),
a file by its URL (`file://`), or a file by its path, absolute or from the
home folder (`/tmp/a.pdf`, `~/notes.txt`). A path may end in `:line` or
`:line:column`, as a compiler names a place, and opens the file. A path
naming no file is passed over, and when nothing else answers the status line
says `no file at /that/path`; only `gx` reads the disk, never drawing. It
starts the system opener (`open` on macOS, `xdg-open` elsewhere) without
waiting; the status line says `opened <address>` or the error starting the
opener. This changes no row, makes no undo step or log entry, leaves `.`
unchanged and is not a jump. It works in lists and filters; a selection
refuses it. A row with no address says `no web address, Mail link or file
in this row`.

A row that live rows link to shows `←` and the row that links to it, as
that row reads now, or how many do, as `← 3`; the answer comes from the
scan, so drawing it walks nothing. `gL` goes back to the one row that
links to it, as a jump. Several backlinks with unlocked work use the
rule under Unlocked work. Otherwise, when several link, the status line says `3 rows link
here: /&. lists them`, and with none, `no row links here: L on another row
makes one`.

**Row links.** `gy` puts the cursor's row's link on the system clipboard,
as `docket://row/<id>`, and says `copied docket://row/<id>: f opens it, as
does Docket.app`. The link names the row's identity, not its text, so it
still reaches the row once renamed, moved or closed, and on another Mac
once the row has synced there. Given to Go to, `f` `docket://row/<id>`
`Enter` opens that row where it lives, as any row is opened there, and is a
jump. A link that is not whole says `not a row link: one reads
docket://row/<id>`, and one naming no live row here says `no row has this
link in this outline`; either leaves the line open, as a picker matching
nothing does. Neither copying nor opening changes a row, makes an undo
step or is repeated by `.`. Copying takes the cursor's row alone; a
selection refuses it. Docket.app opens these links from any app (see
Docket.app).

**Three keys, one act each.** `gl` follows the row link, `gx` opens the
address and `gL` goes back, so a row holding a link, an address and a row
linking to it reaches all three, and what a key does never hangs on what
else the row holds. A row without a link says `this row has no link: L
makes one`. When one of the three finds nothing, the status line goes on
to name the others that would act on the row, as `this row has no link: L
makes one · gx opens https://example.com · gL goes back to the row linking
here`.

### Filter

`/` opens **Filter ›** on the status line and narrows the pane as the query
is typed. Words match a row's text or its body, ignoring case. A leading `=`
holds a word or phrase to the row's own line, body left out: `=milk` is the
rows whose line says milk, `=milk $` the tasks among them, and `milk -=milk`
the rows whose body alone does. It goes after `-` and any of `^` `_` `<` `>`
and before the word, and is read back as `"milk" on the row's line`; a bare
`=` is skipped while typing and `==` starts literal text. A match found only
in the body draws its `≡` in the accent colour, underlined.

Double quotes match a phrase, blanks included: `"per the spec"`. A quote not
closed yet reads to the end of the line; a quote inside a word (`5"`) stays
part of that word. A bare quote or empty phrase is passed over, including
with prefixes or inside alternatives, until it holds text. Words inside an
open or closed phrase stay plain, without sigil colours or completions.
Phrases take the same prefixes as words: `-"per the spec"` excludes, and
`^`, `_`, `<`, `>` test the phrase on related rows.

`!`, `#tag`, `$state` and `@date` match fields; a leading `-` excludes.
`#name` holds whatever value the tag carries and `#name=value` only that
one; `#name<value` holds for a value at most that and `#name>value` for one
at least that, compared as numbers when both are, as lengths of time when
either ends in `m`, `h` or `d` and both read as `#est` does, and else as
text ignoring case, so `#est<15m` holds `5m` and not `1h`, `#est<3` reads
three hours, and `#who>m` reads. `##name` holds a row with that context,
`##` alone any context, and `-##` a row with none; `##home|town` reads
either. `#` alone is any tag, `$` alone is any state (a task), and `@` alone
is any deadline; `-#` is untagged and `-$` is notes or headings.

`@overdue` and `@week` read the calendar. `@<date` holds for an open row due
on or before that day and `@>date` for one due on or after it, in any form
`@date` takes (`@<+30d`, `@<fri`, `@>12-31`); like `@overdue` they leave out
done and canceled rows, so `-@<+30d` is everything else, rows with no
deadline included.

`~7d`, `~2w`, `~1m`, `~1y` and `~today` match a row whose state last changed
that recently, or which was made that recently if it never had one, so
`$done ~7d` is what was finished this week and `$waiting -~2w` what has
waited longer than two. `~~7d`, `~~today` and the rest match a row last
edited that recently instead (see Model): its text, a tag, a date or any
other field written, so `~~today` is what was touched today and `-~~1m` what
has been left alone for a month. `~` and `~~` alone hold for every row, so
they only order the list.

Every term must hold. A bar standing alone, with a blank on each side,
splits the terms around it into alternatives, and brackets standing alone
set a part off as one term: `#home $open | #work !` is the open rows at home
or the flagged ones at work, `fix ( #docs | cache )` needs `fix` and either
of the two, and `-(` opens a part that must not hold (`#bug -( cache | !
)`). Parts nest. Terms side by side bind before a bar, so brackets are only
needed around a bar that is not the whole line. A part left empty, a bracket
not closed yet and one closed too often are passed over, so the pane follows
the line while it is typed. `(`, `)` and `|` touching a word belong to that
word.

A bar inside a word offers alternatives, and the word holds when any does:
`$open|doing`, `#home|errands`, `milk|eggs`. Each side may carry its own
sigil (`#home|!`, `$waiting|@overdue`, `milk|#food`); a side without one
inherits the first side's sigil. If a side cannot be read as its own or
inherited sigil, the whole word is text. Each side is coloured and completed
according to its sigil.

A leading `^` tests the term on any ancestor, from the parent up to the
project, excluding the row itself: `^#work` finds rows under a tagged row,
`^docket $next` a project's next action, and `^$waiting` rows under a
waiting row. `-^#work` means no ancestor has that tag; `^#work|home` accepts
either tag. Write `^` once, before the alternatives. Ancestors above the
pane's root count too, including in lists. A bare `^` is skipped while
typing; `^^` starts literal text. Colour and completion use the term after
`^`.

A leading `_` tests the term on the rows under the row, at any depth,
excluding the row itself: `_@overdue` finds every row with an overdue row
somewhere beneath it, `_#bug alpha` the rows named alpha that hold a bug,
and `-_$open|doing` the rows with nothing left to do under them. It reads as
`^` does: once, before the alternatives, with `-` before it; a bare `_` is
skipped while typing and `__` starts literal text. Rows under a row count
whether or not a fold or `:closed` hides them.

A leading `<` tests the term on the row's parent alone, and a leading `>` on
the rows directly under it: `<#work` is the rows whose parent is tagged,
`>$waiting` the rows holding a waiting row of their own, and `->$` the rows
with no task directly under them. They read as `^` and `_` do: once, before
the alternatives, with `-` before them; a bare `<` or `>` is skipped while
typing and `<<` or `>>` starts literal text. A top-level row has no parent,
so `<term` never holds for it.

`$next` holds for each active project's next action: its first row, in
outline order, that matches `$ready`, so the order of a project's rows is
its priority. It is one row per project, not per heading; the Inbox has
none. It combines like any state word (`$next #home`, `-$next`,
`$next|waiting`), so `/$next`, `Tab` and `:save next` keep the daily list of
what could be done.

`$first` holds for the first sibling matching `$ready` under each parent. It
includes the Inbox and combines like any state word (`$first #home`,
`$first|waiting`). `$first -<$` gives the next action under each heading and
project, leaving out children of tasks. Both phrases and `$first` work in
saved filters and with `n` and `N`, just as they do on the filter line.

`$ready` holds for an open or doing task with text, no future start day and
no unresolved dependency, outside parked work and closed projects. Today
uses the same rule for its ready count, and Start here and the completion
cue choose from its open tasks.

`fit 25m` holds for a task that matches `$ready` and whose own `#est`, read
at the user's pace (see Your pace), is at most that length: what can be
finished in the time before the next thing. It is one term, read like
`$next`, so `fit 25m #home`, `-fit 25m` and `( fit 25m | #quick )` combine
as any term does, and a saved filter or `docket ls 'fit 25m #home'` finds the
same rows. The length is written as `#est` writes one, with its unit:
`25m`, `1.5h`, `1d`. The comparison is made before any rounding, so a match
exactly on the length holds. With no pace the estimate is read as written.
A doing task counts its whole estimate, since the time since it went doing
says little of what is left. A task with no readable `#est` never fits, even
if tagged `#quick`; `/small` and `#est<15m` are unchanged. `fit` alone, `fit`
before a word that is not such a length, as `fit 25`, and a phrase such as
`"fit 25m"` stay text.

`$today` holds for a row in Today, picked or starting on the day, and is
read like `$next`: a filter word, not a state.

`$missed` holds for a pick carried into Today from an earlier day, a task
still open, doing or waiting, so `$missed #work` is what the work days left
undone. It is read like `$next`.

`$blocked` holds for a task still to do, not parked, whose link points at a
task that is not done or canceled: work held up by other work. A note that
links to a task is a reference, not a wait, and is not blocked. It is read
like `$next`.

`$keystone` holds for a keystone (see Keystones): a ready task that 3
tasks or more still to do wait behind, through links. A flat list that asks
for it reads most work behind first. It is read like `$next`.

`$loop` holds for a task in a dependency loop (see Dependency loops): its
links lead back to it. It is read like `$next`.

`$borrowed` holds for a task with a borrowed deadline (see Borrowed
deadlines), and `$near` for a near delivery (see Deliveries), by its own
deadline or one borrowed. A flat list that asks for either reads soonest
first, by the borrowed day where it is earlier, as one that asks about a
deadline does. Each is read like `$next`.

`$unlocked` holds for the tasks in Unlocked, so it combines with other
terms, as `$unlocked #work`.

`$unchecked` holds for a delivery with no check note (see Deliveries), near
or not, so `@today $unchecked` is what goes out today unverified. It is read
like `$next`.

`$dodged` holds for a dodged task (see A row's past): open, picked for
Today on three days or more, never set doing, and with no task under it. It
is read like `$next`.

`$project` holds for a project, a top-level row other than the Inbox, and is
read like `$next`, so `$parked $project` is the parked projects the sidebar
counts. `$pinned` holds for a row pinned with `^` (see Pins) and is read
like `$next`: a leading `^` reads the ancestors, so the pin is a word here.
`$p` still reads as `parked`, since only a state is read from a prefix;
`Tab` after it offers both.

`&` holds for a row that links to another (see Links): `&` alone for any
link, `&word` for a link to a row whose text holds the word, and `&.` for a
link to the row the cursor was on when the filter was opened, which is how
the rows pointing at a row are found. It reads like any sigil (`-&`,
`&ann|bob`, `^&.`). A filter reads the pane, so in Projects `&.` finds every
such row. A saved filter and `n` read `&.` as the cursor's row when the
filter was opened.

In an outline a match keeps its ancestors, dimmed, so it is read where it
lives; `Ctrl+T` switches to a flat list of matches and back, wherever the
caret stands. `Tab` only completes, so a `Tab` pressed once too often never
changes what the pane shows: while the line ends in a sigil that has values
to take (`$`, `$d`, `#ho`, `@to`, `$next|w`), `Tab` completes it: it writes
the first value in the list, again the next, and past the last the sigil as
typed; `Shift+Tab` walks back. A sigil only one value finishes is finished
at once. The list appears as you type, under the letters it completes or at
the pane's left edge when those stand under the sidebar. The value written
from the list is reversed. A list longer than ten, or than the pane, scrolls
to keep it in view. `Ctrl+N` and `Ctrl+P` walk it as `Tab` and
`Shift+Tab` do; once a walk is begun, `Down` and `Up` walk it too. Typing again ends the walk and
updates the list. The status line says `Tab completes` while `Tab` has
something to complete, and `Ctrl+T switches` otherwise.

A match is drawn with what was found in it: each word of its text that a
looked-for word or phrase touches, and each tag the query names, in the
accent colour and underlined. A term that excludes, one read on other rows
(`^ _ < >`) and one inside `-(` mark nothing.

While the line is typed the status line reads it back in words, after the
count of matches (`no match`, `1 match`, `12 matches`), so its marks need
not be remembered. A blank line hides nothing, so it counts nothing and
names what the line reads, as `words, #tag, $state, @date, ! · - excludes`:
`-_$open|doing` says `no row under it: open or doing`, `$done ~7d` says
`done and changed since Nov 8`, and a bar or brackets standing alone read as
`, or` and brackets. A word that starts like a sigil and cannot be read is
looked for as text, and says so with what a word of its kind reads as, as
the stamp line does: `"@tomorow" as text: a day reads as @fri, @+3d, @dec4
or @2026-12-04`. A tag being typed names the tags in use instead.

When the query has an un-negated `~` term on the row itself, each match says
the day its state last changed, or it was made, as `~today` or `~Nov 12`,
after its fields; a flat list of such matches reads newest first, ties in
outline order, unless a deadline term orders it. A `~~` term does the same
with the day the row was last edited, as `~~Nov 12`; a query with both reads
the `~` one. A flat list read newest first reads in days instead: a dim rule
stands above the first row of each day and names it, as `── Yesterday ──` or
`── Tue Nov 24 · 7 done ──`, the count said when every row of the day is
done, and no row repeats its day. Like Today's rule it is a line of the
pane, not a row.

When the query has an un-negated deadline term (`@`, `@date`, `@overdue`,
`@week`, `@<`, `@>`), the flat list reads soonest deadline first, ties in
outline order; in context, and in Today, Waiting and Stale, the order is the
outline's or the list's. A flat list then puts its done and canceled rows
last, each part keeping its order, so what is left to do reads first. The
order is set when the query is read, and nothing in the outline moves: a row
closed while the filter shows stays where it is.

The cursor goes to the first match as the line is typed: in context the rows
above it are only there to place it, and no key is meant for them. `Enter`
keeps the filter and returns to the rows, where the header names it, and the
status line says what is held and the keys that are new while it is, as `12
matches kept · n N step through them · Esc drops the filter`, since the
count leaves with the line; `Esc` drops it.

Like a list, a filter holds the rows it found until the query changes, and
refuses the keys that restructure the tree. Changing the filter clears the
selection. A filter shows every match: the outline's folds never hide one.
In context it folds on its own instead: `h`, `l`, `zc`, `zo`, `zM` and `zR`
fold and unfold as in the outline, a folded row counts the rows the filter
found under it (`+1`), and `h` on a folded row or one with nothing under it
steps to the parent shown. These folds are held with the filter, never
saved, and dropped when the query changes.

In a flat filter, `h` opens the cursor's row among its siblings in its
parent's outline, keeping it visible even with `:closed` on; `Esc` returns
to the held filter with its query and cursor intact. `h` refuses a selection
and `l` does nothing there. Neither changes a fold. A flat row names its
project, as a list's does; when the pane is inside that project, which the
header names already, it names the nearest heading over the row instead,
colon dropped, and nothing when there is none.

### Stamp line

`#` `@` `$` `*` `-` `~` **Stamp ›** opens holding that character, and lists
what that sigil could become. The line is sigils only: `#tag`, `##context`,
`@date`, `@@date`, `*interval`, `$state`, `~colour`, `!` and `^` set;
`-#tag`, `-##`, `-@`, `-@@`, `-*`, `-~`, `-!` and `-^` remove; `-##name`
takes the context off only the rows that have that one. `#name=value` sets
the value, replacing any the name had; `-#name` takes the tag off whatever
its value and `-#name=value` only that one. `@++1w` and `@--3d` move a
deadline on or back from the day the row has, not from today, by a count of
`d`, `w`, `m` or `y`, a month keeping its day as a repeat does; `@@++1w`
moves a start day. A row with no such day is left as it is, so a selection
of rows each slips from its own date, and `.` slips them again. These two
forms are read on the stamp line only. `Enter` applies them to the
selection, else to the cursor's row, as one undo step. A word it cannot read
is named on the line, with what a word of its kind reads as (`cannot read
@firday: a day reads as @fri, @+3d, @dec4 or @2026-12-04`); nothing is
applied and the line stays open to be put right.

### Commands

`:` runs a command. A scrollable list above the prompt shows the commands
and what each takes, narrowed by the name as it is typed. The status line
describes the command when one is written or matches the name, as `order
siblings once: @ deadline, ! flag, $ state, ~ changed, ~~ edited, #tag
value, else text`; a line that starts none says `no such command`. A name is
read in any case, so `:Q` is `:q` when Shift or Caps Lock was held. `Enter`
on a name that only one command starts, as `hel`, runs that command; one
given anyway is named with the list. While the line holds no more than a
name, `Tab` writes the first command it could become and `Tab` again the
next, each with the space or slash that what it takes is typed after, and
past the last the line as it was typed; `Shift+Tab` walks back. The command
written in the prompt is reversed in the list. A name only one command
starts is finished at once. `Down` and `Ctrl+N` are aliases of `Tab`, and
`Up` and `Ctrl+P` of `Shift+Tab`; once the name is
finished the same keys do what they do on any line. After `context `, `Tab`
walks the contexts in use in the same way, most used first, narrowed to
those beginning with the typed word, read with or without its `##` and in
any case, and they are listed while the word is typed; the hint names the
one written and how many rows have it, as `[phone] · 2 rows · Enter sets
it`. One left is written at once, and a word none begins leaves the line.
There `Ctrl+N` and `Ctrl+P` walk as `Tab` and `Shift+Tab` do, and `Down` and `Up` carry on a walk begun and otherwise
recall.

`q` quits; `help` opens help; `tutor` adds a fresh `Welcome` tutorial as the
last project and opens it, from any place, in one undo step; `export [file]`
writes the whole outline as tab-indented lines in the row grammar, to
`~/docket-YYYY-MM-DD.txt` unless a file is named; `import file` reads such a
file back, as described below; `closed` hides or shows closed rows;
`numbers` shows or hides each row's distance from the cursor, and the
cursor's own place; `all` selects every row the pane shows, as described
under Selection; `s/old/new` changes text across rows, as described below;
`archive` moves closed rows under an `Archive:` heading, as described below;
`review` opens the review list; `e` reads the pane's rows again, as
described below; `sort [keys]` orders siblings once, as
described below; `save name` and `forget name` keep and drop a filter; `sync
folder` and `sync off` are described under Sync, and `backup [folder|off]`
under Copies off this machine.

`:s/old/new` puts `new` wherever `old` stands in the text of the cursor's
row, or of every selected row, as one undo step: `/old`, `:all`,
`:s/old/new` renames across a project. It reads the text as typed, capitals
included, and changes every place in a row; fields are not text, so a tag
is renamed with a stamp. The mark after the `s` may be any character that
is not a letter, a digit or a blank, for text that holds a slash
(`:s,a/b,c`). A last mark may close the line, which is how `new` ends in a
blank, and `new` may be nothing. The status line counts the rows changed,
or says no row holds `old`; a line that is not whole changes nothing.

`:sort [keys]` sorts the cursor's row and all its siblings, or a selected
block of adjacent siblings under the Selection rule. Selected descendants
travel with their selected ancestor. Children travel with their rows and
are not sorted. Keys are space-separated: `@` puts soonest deadlines first
and missing deadlines last; `!` puts flagged rows first; `$` orders doing,
open, waiting, notes, parked, done, canceled; `~` puts the newest change
of state first, as the filter's `~` reads it, and `~~` the newest edit;
`#name` orders by the value the tag carries, lowest first, compared as
numbers when both are and else as text ignoring case, as the filter's
`#name<value` compares, then the rows carrying it with no value, then
those without it, so `#p=1` and `:sort #p` stand in for priority levels.
A sort moves rows and edits none, so `:sort ~~` given twice finds them in
order. Each later key breaks ties;
without keys, text is compared ignoring case. Ties keep their original
order. Pinned rows stay first: each group is sorted on its own (see Pins).
Rows stay inside their original sibling span, in one undo step,
with the cursor on its row and the selection kept. The status says how many
rows were sorted, or that they are already in order (with no undo step).
Lists, filters and incompatible selections refuse the command; an unknown
key is named and nothing changes. Rule 2 holds: nothing stays sorted;
sorting only happens when the command is given.

`:e` reads the pane's rows again where it stands, as leaving and coming
back would: a list or a filter takes in the rows that came and drops those
that left since it was opened, so a row rescheduled, unpicked or closed
there goes, and a closed row held in an outline while `:closed` hides them
goes too. Folds and the zoom stay. The cursor stays on its row, or, when
that row went, on the nearest one after it, else before it; the selection
keeps the rows still shown. The status line says `read again` with how many
rows went and came, or `read again: nothing changed`. An outline that holds
nothing says so; a file named after it opens nothing and says `:e` takes
none. It is no undo step, since no row changes.

`:import file` reads a file of indented lines as paste reads them, so what
`:export` wrote, a copy made with `yy`, or any indented list or checklist,
and adds its rows after the cursor's row in one undo step, the cursor on
the last. In Projects an export's lines are projects again, and the rows
under its `Inbox` line go back to the Inbox; anywhere else every line is a
row. The rows are new: importing twice adds them twice, and links are not
carried, as with copy. Lists, filters and selections refuse it; a file that
cannot be read is said and nothing changes.

### Folding

`zM` folds every row with children under the pane's root and `zR` unfolds
them all, as in Vim; a count and the selection play no part. `:fold` and
`:unfold` name them. A filter in context folds
its own rows, as described under Filter; lists and flat filters say there is
nothing to fold. The cursor stays
on its row, or moves to its nearest visible ancestor. Folds are saved together
as this machine's view state, never logged or synced.

`zm` folds one level more and `zr` opens one, as in Vim: `zm` folds the
deepest shown rows whose rows are shown under them, and `zr` opens the
shallowest folded rows shown. A count takes that many levels, `2zm` two,
stopping when there is no level left; with none at all `zm` says every row
is folded and `zr` that nothing is. The selection plays no part.

`zc` folds the cursor's row and every row under it that has rows of its
own, and `zo` unfolds them all, so a branch is shut or laid open whole
where `h` and `l` take one level. They act on the selection, or with a
count on that many shown rows, and a row with nothing under it says so.
`zM` and `zR` work from the pane's root, `zm` and `zr` from the folds it
already shows, and `zc`, `zo` from a row, so none repeats another (rule 3).

### Help

`:help` opens a reference in eight sections. The
first screen gives the essentials; `]` and `[` go to the next and previous
heading. `j` and `k`, `Ctrl+E` and `Ctrl+Y`, paging keys and `gg` and `G`
scroll, and a count repeats any of them and `]` `[`, `n` `N`; `Esc` drops a
count before it closes help. `zt` `zz` `zb` draw the match stood on at the
top, middle and bottom, and do nothing with no search kept; any other key
closes it. `/` opens a `Search ›` line on the status row: the page goes, as
each key is typed, to the first line at or below where it stood that holds
the text, read without case, with every match on screen reversed and the
line stood on tinted; the line counts the matches. `Enter` keeps the
search, `Esc` drops it and returns the page to where it stood. While one is
kept, `n` and `N` go to the next and previous match, round past either end,
the status line says which of how many is stood on, and `Esc` drops the
search before it closes help. It is drawn as the app is (rule 6): the sections stand where the
sidebar does, from 72 columns up, with the one being read marked; a header
names that section; the status line gives the keys, a waiting `g` and where
the page is, as `Top`, `40%` or `Bot`. Each line is keys in the accent
colour in one column and what they do beside them, wrapped under itself at
the pane's width and no wider than 88 columns; keys named inside a
description are bold and a note on the line above is dim. A section groups
its lines under bold sub-headings. Narrower than 48 columns the keys sit
above what they do. `:tutor` teaches on editable outline rows, read through the same
reader as `:import`. It covers every key and feature help lists, ordered by
how much a day uses it: an `Essentials` heading of the daily keys first,
then a heading per subject, each exercise one row to act on. What changes
things outside the outline (`:export`, `:import`, `:sync`, `:backup`,
`docket add` and `docket ls`) is a note to read, not an exercise. `dd` on
its `Welcome` project removes it; another
`:tutor` makes a fresh copy with new row identities. Exercises that act on
the next row have a sibling task to receive the action. The split-and-join
exercise names the space inserted by a join; adding a project is done in
Projects with `O` above Welcome; sidebar travel starts with `k` from
Welcome's last entry.

### Archive

`:archive` moves the closed work under the pane's root to the end of its
project, as the last children of a top-level heading there named
`Archive:`, made when there is none. A done or canceled row goes with
everything under it, and stays where it is while a row under it is still
open, doing or waiting. Rows already under the heading are left alone. In
Projects every project is swept into its own heading. The whole act is one
undo step and says how many rows moved; the cursor stays on its row. Lists,
filters and the Inbox refuse it. Nothing is archived unless the command is
given, so rule 2 holds, and the heading is an ordinary row: it folds, moves
and is deleted like any other.

### Pins

`^` pins the cursor's row, a count of rows or the selection, as one undo
step, and again unpins it; on a selection it pins every row unless all are
pinned already, as `!` flags. A pinned row is drawn first among its
siblings, after any pinned before it in the outline's order, and the cursor
goes with it, so a pinned project leads Projects and the sidebar's active
projects, after the Inbox, and a pinned task becomes its project's `$next`.
The pin is the field `pin` and no row's `pos` changes: siblings are ordered
pinned first, each group by its own `pos`, and a position is only ever
read inside one group. So an unpinned row goes back to where it was among
the rest, undo is one `set`, and a sync merges it like any field. It is the
user's act, so rule 2 holds.

`J` and `K` reorder inside a group and do not cross into the other, saying
`pinned rows stay above the rest: ^ unpins it`, or `^ pins it` from below.
`:sort` sorts each group on its own. `o` and `O` open a row with the pin of
the sibling they open beside, so it is drawn where it was opened, whatever
its line says; a put or pasted line says for itself, by `^`, and lands as
near the spot as its group allows. A row keeps its pin when it moves, by
`m`, `>>`, `<<`, `here` or `:archive`, and is drawn first under its new
parent. Today, Waiting, Stale, review and a held filter keep their own
orders: `^` sets the field there and nothing moves. In the sidebar `^` pins
the chosen project, or unpins it, as it does on that row in Projects, and
the selection stays where it is, on the entry now in its place, so several
are pinned in a row without the sidebar jumping; on any other entry it says `only a project is
pinned here`. A pinned project's entry has `^` directly before its name, in
the column otherwise blank, so the names stay aligned. No rule is drawn
under the pinned rows: the mark says it.

### Left off

`R` writes where the cursor's row was left off, a line such as `Next:
reproduce it with an expired token`, so work put down mid-thought is taken
up from there. It opens a `Left off ›` line on the status row holding the
note as it stands; `Enter` keeps it as one undo step, a blank line takes it
off, and `Esc` leaves it as it was. Blanks inside it are folded to one,
and nothing in it is read as a sigil. It is the field `resume`, so it is
undone, backed up and synced like any other; copy, export and `docket ls`
do not carry it, since a pasted row has not been worked on. It works in
lists and filters.

On Today's focused doing row, the note is read as `· Left off Reproduce
it with an expired token` when it fits on the row without wrapping it.
The status line reads the note back when it does not fit, and in other
places while the cursor is on the row and nothing else is to be said.
A change that sets a row `doing`, by a stamp or its line, says it once
as the change's message. `R` is the only way to write it (rule 3);
the body is for what the row is, the note for where its work stands.

**Work put down is named when nothing says where it stands.** The note is
only worth what is written at the moment of the interruption, so each way
of putting work down says which row has none, and names `R`:

- Setting a row `doing` while others are says, of the others, `2 rows
  doing · Draft report has no left-off note · select it, then R` when one has no
  note, and `3 rows doing: /$doing lists them · 2 have no left-off note · R on
  each` when several do.
- A change that takes a row from `doing` to `open`, `waiting` or `parked`
  with no note says `put down with no left-off note: R writes one`, or how
  many rows were. Finishing or canceling a row puts nothing down.
- The line left in the shell on quitting names it after the day's counts,
  as `4 done today · 2 still in Today · Draft report left doing without a
  note`, or how many rows are.
- Opening the outline says what was left doing and where, as `left doing:
  Draft report · left off: Next: reproduce it with an expired token`, or
  `3 rows left doing: /$doing lists them` (see Coming back).

Each is said only when the key has nothing of its own to say; an undo or a
sync pass says none.

### Coming back

Work is lost less at the interruption than at the return, so the outline
takes the user back in when they come back to it, and when nothing is in
hand it names one row to start on. Each is said on the status line until
the next key, and nothing is stored in the outline.

- **Start here.** With no row doing, one row is named: the soonest near
  delivery that is open and ready, as `start here (gs, gS): Tax report, due Wed`, or
  `due Wed via Book movers` for a borrowed deadline, else,
  after time away (a launch after two days or more, or coming back to the window
  after a day or more), the first open, ready row `/small` finds, as `start here (gs, gS): Email
  Ana, a small one · /small lists more`, since a cold start stalls least
  on a small step, else the pick in Today that suits the hour (see Your
  hours), else the first open, ready pick in Today's order, as `start here (gs, gS): Draft report,
  first in Today`, else the first open, ready row `/suggest` finds, as `start here (gs, gS):
  Call the bank · /suggest lists more`. A row waiting on someone else is
  never the one named, nor, with a context named, a row of another
  context. Press `gs` to jump to the named row among its siblings and
  `Ctrl+O` to come back. The jump works after the cue fades while the task
  stays open, ready and in context. The next qualifying return refreshes
  the target. The jump leaves the task's state and Today picks alone.
  Not this one: `gS`, before or after the cue fades, names the next row in
  the same order on the status line, each row once with the first reason it
  qualifies, wrapping after the last, and `gs` then jumps to the row named
  last. Every cue keeps in sight the nearest deadline among the rows it
  can name, by their own or a borrowed date, near or not, as `start here
  (gs, gS): Email Ana, next in Today · Tax report due Wed`; a row that is
  itself that deadline says it after its reason, as `Draft report, first in
  Today · due Mon`, unless the deadline is its reason. On a narrow line the reason, then the via, then `start here`
  give way, as `gs gS: Email Ana · Tax report due Wed`, and last both names
  shorten, so the row, the day and both keys stay in sight. The cue fits in
  what the line leaves after anything said before it, as `back after 25m`,
  and fits again when the window is resized while it is still shown. A count steps
  that many. A named row that no longer qualifies gives
  way to the one now in its place; with none, `gS` says `no ready Start
  here task`. Where it stands is held for the session only: a return that
  names a row, or a new session, starts again at the first. Stepping moves
  no cursor, pane or jump, and changes no row, Today pick or undo history.
- **Opening the outline** says what was left doing, as Left off has it,
  or, with nothing doing, where to start. If there is exactly one doing
  row and the opening Today list holds it, the cursor lands there and any
  left-off note appears on the row when it fits, otherwise it leads the
  status line. After two or more days without
  the outline open on this machine it says how long, and what slipped
  meanwhile, after the note and the week behind (below): `away 6 days · 3 picks carried · 5 slipping:
  /slipping lists them`, each part left out at none. The last day the
  outline was open is kept on this machine beside the folds, written at
  launch and as each day turns over in a session left open; it is not
  logged and does not sync.
- **Coming back to the window.** The terminal reports when the window
  loses and regains focus. Back after 10 minutes or more, the status line
  reads the work in hand back. If the pane's cursor is already on a
  doing row with a note in Today, it reads the note on the row when it
  fits and puts the time away in the status line. Otherwise, on the doing
  row, the status line leads with `Left off · Reproduce it with an expired
  token` and puts the time away after the note. Elsewhere it names
  the work, as `back after 25m · doing: Draft report · left off: Reproduce
  it with an expired token` or `back after 1d · 3 rows doing: /$doing lists
  them`. With nothing doing it names where to start. With nothing to
  take up it says nothing, and it never covers a
  message that something was not written. A terminal that reports no
  focus says none of it.
- **The week behind.** The first launch of a week, Monday to Sunday, or
  the first coming back to a window left open into one, says first what
  the week before finished, as `last week: 23 done in 9 projects · busiest
  Tue`: the rows done in it by the day `changed` names, the projects they
  are filed in (the Inbox is none), and the day that finished most, said
  only when more than one day finished anything, ties to the earlier. It
  is said once a week, noted on this machine beside the folds as the
  week's Monday; a week that finished nothing says nothing, and nothing
  counts weeks in a row, as the week's bars count no days. A finished week
  is soon forgotten, and seeing it is what makes the next one start.

### Deliveries

A delivery is a task still to do, open, doing or waiting, with a deadline.
It is near when it is due within 3 days, or overdue, and not parked or
under a parked row. A task whose borrowed deadline falls within 3 days is
near too, by that day (see Borrowed deadlines); a near delivery is always
read by its own deadline or the one it borrows, whichever is earlier. Near deliveries are what the day has to put in order,
so the outline says three things of them, each derived in the scan and
none stored.

- **Which comes first.** Today's header gives the soonest near deadline
  or the number overdue, with the group of near deliveries named when
  space allows (see Header). A change that writes a deadline landing a row among other
  near deliveries says so when it is made, as `2 others due by Wed:
  /deliveries lists them`, and `/deliveries` is the pass that orders them.
- **Its first step.** While the cursor is on a near delivery with no task
  under it that is not `doing`, the status line says `due Wed, first step
  not written: Enter, then o`.
- **Its check.** `C` writes what to verify before the row is delivered, a
  line such as `totals, names, the attachment`. It opens a `Check ›` line
  holding the note as it stands, and is typed, kept, taken off and carried as the
  left-off note is, in the field `check`. Any row may have one. It is read back, never drawn on the row (rule 6): while the cursor
  is on a near delivery the status line says it dimmed, as `check: totals,
  names, the attachment`, and a change that sets a row `doing` says it
  once, after any left-off note. A near delivery with none says `due Wed,
  no check written: C writes one`. `C` is the only way to write it
  (rule 3).

The cursor's line says these in one order, each part set off by a dot:
the left-off note, the check or that none is written, then the first step.
The day is said once, before the first thing the delivery lacks, and a
deadline already past is `due today`. A closed row, a note and a parked
row are no delivery and say none of it.

### Unlocked work

Finishing a prerequisite in any pane says `Done · Unlocked › Install the
build` when one open task becomes ready, even outside Today. Several say
`Done · 3 tasks unlocked`. In Today this cue takes the place of the usual
Next suggestion. The cursor stays put in the outline and Today picks are
kept as they were.
Undo, redo and sync update the list without speaking the completion cue.

When a completed prerequisite has several backlinks and some still have
an unlocked cue, `gL` jumps to the single unlocked task or opens Unlocked
filtered to that prerequisite when there are several. Esc drops the filter.

Unlocked lists open, ready tasks that link to a completed row, newest
prerequisite completion first and outline order for ties. A deferred
task appears once it becomes ready. Use the sidebar entry when present,
or `F` and `unlocked` for the same list. `:ack` on a task or selection
clears its cue and keeps its state, link and Today pick. A started or
otherwise ineligible task leaves the list, and can return when eligible.
The last cue leaving hides the sidebar entry and leaves an empty list
when it was open. The acknowledgement is undoable, syncs with the
outline, and applies only to that prerequisite completion.

### Keystones

A link says that one task waits on another, and Unlocked says when such a
wait ends; neither says which task, finished now, would end the most waits.
A keystone is that task: a ready one (see `$ready`) that 3 tasks or more
still to do wait behind, through links, at any depth. Signing a lease that
packing waits on, that booking movers waits on through packing, is a
keystone of both. It is derived in the scan and nothing is stored, so it
adds no key and asks nothing (rule 1).

- **Who waits.** A task still to do, open, doing or waiting, whose link
  points at the keystone or at a task already waiting behind it. A task
  reached by two paths counts once. A parked task, the rows under parked
  work and those of a closed project wait behind nothing, as they are in
  no computed list. A note that links is a reference, not a wait.
- **A ready head.** A task that itself waits on another is blocked, so
  only the ready head of a chain is a keystone, and a loop of links has
  none. One or two tasks behind a row is what its `←` already shows.
- **What is said.** While the cursor is on a keystone the status line says,
  after the row's other cues, `keystone: 4 tasks wait behind it, in Move
  and Budget`, naming the projects those tasks are filed in, in outline
  order, the Inbox among them, the first two and then how many more. When
  they are all in the keystone's own project, it names none.
- **Where it is listed.** `$keystone` holds for one, and the built-in
  `/keystone` lists them, most work behind first. `/suggest` holds them too
  and reads them first, so the pick that frees most of the week leads what
  could be picked. Finishing one is how the work behind it reaches Unlocked.

### Dependency loops

A link says that one task waits on another. When a chain of links comes
back round, as drafting a proposal waits on approval, approval on the
budget and the budget on the draft, no task in it can become ready while
the loop holds, and each only reads as blocked. A loop is derived in the
scan and nothing is stored, so it adds no key and asks nothing (rule 1).

- **Who is in it.** A task still to do, open, doing or waiting, out of
  parked work and closed projects, whose link leads, through tasks still to
  do, back to itself, across projects or not. A task whose link leads into
  a loop waits on it but is not in it: it stays blocked, and gets no
  warning. A note that links is a reference, not a wait, so it closes no
  loop; nor does a finished or parked task. Each row has one link, so the
  scan reads each row once.
- **What is said.** When `L` makes a link that closes a loop, the status
  line says the chain at once, from the linked row, `Dependency loop ·
  Draft proposal → Get approval → Confirm budget → Draft proposal`. While
  the cursor is on a member it says the chain again from that task, before
  the row's other cues. Each task is named as a cue names it, cut to a few
  words, and a loop of more than six names the first six and counts the
  rest, as `… 4 more`. The warning leads, so a narrow line cut short still
  reads as one.
- **Nothing is repaired.** The link stays as written. `gl` follows it, `L`
  changes it or a blank `L` `Enter` takes it off, and `u` undoes the link
  that closed the loop; the cue and `/loops` change with the outline.
- **Where it is listed.** `$loop` holds for a member, and the built-in
  `/loops` lists every member once, across projects.

### Borrowed deadlines

A deadline is written on one task, but every task it waits on shares it.
Booking movers due Friday, after a day of packing, after signing the lease,
makes the lease due Thursday, though nothing on it says so, and nothing
lists it until Friday is too close. A borrowed deadline is that day. It is
derived in the scan and nothing is stored, so it adds no key and asks
nothing (rule 1).

- **The day.** A task still to do lends its deadline to the task its link
  points at, less the whole days of work it takes itself: its own `#est`,
  else the estimates of the tasks under it, read at the user's pace (see
  Your pace), a day being 8 hours as `#est=1d` reads one, and part of a day
  counting whole. A task with no estimate takes no day, so the day lent is
  the latest it could be. The day is lent on along the chain, each task
  taking off its own days, and a task lent several keeps the earliest,
  ties to the deadline first in the outline. A task keeps its own deadline
  when that is as early.
- **What lends.** As Keystones has it: a task still to do, out of parked
  work and closed projects, through a link to a task still to do. A
  finished or parked task lends nothing, a note that links is a reference,
  and a loop of links is followed once round.
- **On the row.** After its own fields, dim, `· due Thu via Book movers`,
  naming the task whose deadline it is, so it is not read as one typed.
  When the day is already past, the work behind can no longer land in
  time, and the row says `· can't land Book movers` in the warning colour.
  When the task may not start until after that day (`@@`), and the day is
  still to come, the row says `· starts Fri, needed Thu for Book movers`
  in the warning colour, near or not, and clears once the start is moved
  to the day or before it, or the day moves. A follow-up's start is a day
  to check in, not a day before which nothing can be done, so it says none.
- **What it feeds.** A task borrowed near is a near delivery, so Today's
  header, `/deliveries` and Start here read it by that day, as `start
  here (gs): Sign the lease, due Thu via Book movers`. The cursor's line says
  the day where a near delivery says its own, as `due Thu via Book movers,
  first step not written: Enter, then o`, or alone after the row's other
  cues; a borrowed deadline is kept by starting, so it asks for no check.
  Past, it says `can't land Book movers by Fri at your pace` instead, or
  without `at your pace` when the log has none. A task that starts after the
  day it borrows says `starts Fri, needed Thu so Book movers lands by Fri`,
  near or not, `at your pace` as before.
- **Where it is listed.** `$borrowed` holds for one, and `$near` for every
  near delivery, borrowed or its own (see Filter).

### A row's past

The log keeps every change, so a row can say what it has been through.
Opening a task, a row with a state below a project, reads its operations
back from the log, away from the keys (rule 5), and says once on the status
line, when nothing else is said, how often it was picked for Today and set
doing, and how long it took when it is done: `added Oct 3 · picked 4 times
· started twice · done after 12 days`. Picks are counted by the days they
name, so a pick undone is not one. A task picked and started once, and
still open, has nothing worth saying and says nothing.

A repeating row with a day done says instead how it has been kept up:
`last done Dec 12 · 11 of 12 weeks · next Dec 19`, the next being its
deadline, else its start day. The count reads its `done/` fields, so it
needs the log only to know when the interval was last set:

- A period is the interval in calendar days, weeks from Monday, months or
  years, counted back from the one today is in; `*2w` counts spans of 2
  weeks, said as `5 of 6 spans of 2 weeks`.
- Only the interval as it stands is read: from the first day done, or from
  the day the interval was last changed if that is later. Days before then
  still say when it was last done.
- A partial period, the current one or the first, counts only when it holds
  a day done, so a week not over yet is not a miss.
- Up to the 12 most recent periods are counted. Fewer than 4 would mislead,
  so then the count is left out and only the dates are said.

**Dodged.** A task picked for Today day after day and never begun is not
short of time: it is too big or too vague to start, and only a smaller first
step moves it. Such a task is dodged: open, picked on three days or more, by
the days its picks name, never set `doing`, and with no task under it. The
outline says so in three places, and no key is added:

- The pick that makes or keeps a task dodged says it, after anything else
  the key says: `picked on 3 days, never started: Enter, then o writes a
  smaller first step`, or, of several picked at once, `2 rows picked on 3
  days or more, never started: /dodged lists them`.
- The cursor's line says the first of those wherever the row is, when
  nothing else is to be said, in place of a carried pick's `picked
  yesterday` (see Today). A row whose `#est` is too big, or a near
  delivery with no first step, says that instead, since it asks for the
  same act.
- `$dodged` and the built-in `/dodged` list them (see Filter).

Starting it, closing, waiting or parking it, or writing a task under it
ends it, and one start is enough: a row set doing once is never dodged
again, since what held it was not the start. The days and starts are read
from the log once, at launch and whenever the outline is read again after
another window or a sync pass wrote to it, away from the keys (rule 5), and
added to as each change is saved; the log only grows, so what is read is
added and nothing is taken away. Nothing is stored. A backend with no log
calls no row dodged, and `docket ls '$dodged'` reads the log before it
answers.

Closing a project as done, alone, says what it finished and over how long,
before anything else the key says: `tax-2026 done · 81 tasks over 4 months
· busiest in March`. The span is the time since the project was made, in
days, weeks, months or years; the busiest month is said when it ran for two
months or more, ties to the earlier, with its year when that is not this
one.

A project's header draws its own last seven days as Today's draws the
outline's, `7d ▂▅ ▃▇▁`, when two of them finished something under it and
the line has room, so whether it is moving is seen without reading a
number.

A project's header also says when the work left in it lands, at the pace
it has been going, as `tax-2026 · 23 to do · lands by Jan 14`, dim. The
pace is read from the 42 days before today, from the day the project was
made when that is later: the tasks closed under it on each day, done or
canceled, by the day `changed` names, and the tasks added under it after the
day it was made, by the day each was made, since what is written that first
day is the plan it began with. What is left is its tasks still to do, out of
parked work; a repeating row never closes, so it is no part of either.
The day is drawn from 400 futures, each made of days taken at random from
those, closing and growing as they did, and is the day by which 85 of each
100 have landed, so one busy day does not bring it closer than the pace
does. The draws are seeded by the project, so the same pace says the same
day and the header does not flicker. It is said once five of those days
closed something, and when the project has work left; a project parked,
done or canceled says none.

When the project's own deadline falls before that day, the header says so
in the warning colour, as `due Dec 20 · at this pace Jan 14`, and when 15 of
each 100 futures have not landed within a year, as `due Dec 20 · not
landing at this pace`; with no deadline, such a project says nothing. It is
said when the line has room for it whole, before the week's bars, and only
in the project's own outline, as the bars are. It is worked out only for
the project on screen, once for each scan, so a keystroke never draws the
futures again (rule 5). None of this is stored and no key is added.

### Saved filters and review

`:save name` keeps the pane's filter, with the row it was made under and
whether it was flat. It then appears in the `F` picker as `/name`, and
opens with the cursor on its first match unless the place remembers a row
the filter still shows.
`:forget name` drops it. It is also an entry in the sidebar, after the
lists, reached with the sidebar's ordinary keys: a place, as a list is, and
not a second route to a key (rule 3). Each is a row
under a hidden top-level row with the fixed identity `filters`, so saving
and forgetting are undone, backed up and synced like any other change.

**Built-in filters.** Every outline also has thirteen filters it never
stores, for the passes a day and a week ask for, each over Projects. The
first is read in context: `/now` (`$doing | ^$doing $open`), the work in
hand, each doing row where it lives with the steps still open under it, so
the next step is read beside what it serves and nothing else competes for
the eye. The rest are flat:
`/suggest` (`( $keystone | $doing | @week | $next ) -$today`), what could
be picked for Today, keystones first; `/slipping` (`$missed | @overdue`), what the days are leaving
behind; `/stuck` (`$doing -~7d | $waiting -~2w`), what has stalled;
`/dodged` (`$dodged`), what is picked day after day and never begun;
`/blocked` (`$blocked`), what waits on other work; `/keystone`
(`$keystone`), what would free the most of it; `/loops` (`$loop`), the
tasks whose links lead back to themselves, each once; `/unlocked`
(`$unlocked`), which opens the live Unlocked list; and `/deliveries`
(`$near`), the near deliveries, borrowed ones among them, soonest first; and
`/recent` (`$open|doing|waiting ~`), what is left to do, newest first; and
`/small` (`$open ( #est<15m | #quick ) -@@later`), what is small enough to
start on cold, since a start after time away goes best on a small step; and
`/logbook` (`$done ~`), what was done, newest first, in days, a journal
nobody has to write. The `F` picker offers
them after the saved filters; the sidebar does not list them, so it holds
only the user's places. Each pass is then the ordinary keys: `n`, `t`, a
stamp, `Ctrl+A`. `:save name` over one puts the user's own in its place,
and in the sidebar, and `:forget name` brings the built-in one back; a
built-in one cannot be forgotten and says so, naming `:save`. They are
not rows, so a new outline's `/next`, `/week` and `/done` are still saved
beside them.

`/slipping` is an alarm, and one that stands every day is soon not read.
Every row in it says something of its own under the cursor, so the way to
set the list down is said once, as the message of opening it with a row in
it: `:all, then 7 Ctrl+A puts each day here off a week · . again · u brings
them back`. It is a hint, not a second route: the keys are the ordinary
ones, and a row with no day is passed over as `Ctrl+A` passes it.

`:review` is a list of the active projects, those with work left first and
those with none after them, each group the longest untouched first, each with how many tasks are left to do, how many of them match `$ready`
anywhere in the project, nested ones included, and its age, in three
columns at the pane's right edge as Waiting's ages stand, the age at the
edge: `12 to do  3 ready  8d`. A project with work left and none of it
ready, all of it waiting, blocked or starting later, says `none ready` in
the warning colour, so it is found in a scan; one with nothing left says
`∅` in place of both counts. A pane too narrow for the columns says the
same after the name, as `Tax filing · 5 to do · none ready · 6d`. The age
is drawn as the sidebar draws it: none for a project touched today, its
column left blank, and otherwise against the oldest active project. Every row there is a project, so the glyph column
leaves out a note's `·`, which would say the same of every row; a project
parked or closed during the review keeps its glyph and has no columns
left. It is a list
like the others, so the ordinary keys do the review: moving on keeps a
project, `Enter` looks inside, and a stamp parks (`$p`) or closes (`$done`)
it.

### Selection

`v` selects the cursor's row and steps down; again on a selected row it
deselects. While rows are selected, `x`, `!`, `^`, `t`, `dd`, `m`, `L`, `>`, `<`,
`J`, `K` and a stamp act on the selection, in one undo step. `>` and `<` need
no second key on a selection, as in Vim's visual mode: `Vj>` indents two rows,
and each press shifts them again. `x`, `!`, `^` and `t` set
their value on every row unless all already hold it, in which case they
clear it. The keys that work on one row (`A`, `I`, `cc`, `gi`, `R`, `C`, `o`, `O`, `Enter`,
`gf`, `gl`, `gx`, `gL`, `gn`, `gN` and the word motions that step into a row) are refused and say so. The status line counts the selection, in the accent colour its
marks are drawn in since the keys now act on those rows, and `Esc` clears it.

`V` starts a sweep at the cursor's row. Each motion, with or without a
count, selects the shown span from that anchor to the cursor, both included;
moving back gives rows up again. Picks made before the sweep stay selected.
While it lasts the status line says so beside the count, as `3 selected ·
V keeps · Esc clears`.
`V` ends the sweep and keeps the rows; `v` ends it, then toggles the cursor's
row and steps down as usual. `o` swaps its ends, as in Vim: the cursor goes
to the anchor's row and the row it left becomes the anchor, so the other
end moves next; it opens no row. `zt`, `zz` and `zb` leave it as it is. Any
other non-motion key ends the sweep before acting: `VGdd` deletes through the end in one undo step, and `V2jx` closes
three rows. `Esc` ends the sweep and clears the selection (a pending count
is still canceled first). Sweeps work in lists and filters, passing over
dimmed ancestors in a contextual filter. Changing the filter, jumping or
opening a place clears both the selection and the sweep.

`gv` selects again the rows the selection held when it was last cleared,
by `Esc`, a filter, a jump or a place opened, as Vim's `gv` does: those of
them shown here, matches only in a filter in context. With a selection
standing, the two change places, so `gv` again returns to it. With nothing
cleared yet, or none of its rows shown, it says so.

`m` then `Enter` on a blank query moves the selection `here`: where `o`
would open a row at the cursor, as the first children of its row when that
row has children and is unfolded, else just after it. The rows keep their
screen order and their identity, a selected row under a selected row travels
with it, and it is one undo step; the cursor and the selection stay. It is
offered only in an outline (not a list or a filter) and only when the
cursor's row is neither selected nor under a selected row. Selection does not
survive leaving a place: to reach an exact spot in a project not on screen,
`m` to the project, then `here`.

`:all` replaces the selection with every row the pane shows. Under a filter
in context it takes the matches only, never the dimmed ancestors; rows inside
a fold are not shown and so not selected. An empty pane says there is
nothing to select. It is not a second route to `v` (rule 3): `v` selects one
row, `:all` the pane. Filter, `:all`, then one stamp or key acts on every
match: `/#old`, `:all`, `-#old #new` retags.

For `>`, `<`, `J` and `K`, a selected row with a selected ancestor travels
with that ancestor. The remaining rows must be adjacent children of one
parent; otherwise the move is refused and nothing changes. `>` appends the
block under the sibling above it and unfolds that sibling; `<` places it
just after its parent. The rows `>` or `<` takes with a motion or a count
are a block under the same rule. `J` moves it past the sibling below; `K` moves it
before the sibling above. Order within the block, the selection and the
cursor's row stay the same, so the key can be pressed again. Lists and
filters still refuse these keys.

`Esc` undoes the most recent narrowing: the selection, then the filter, then
the zoom.

### Repeat

`.` makes the last change to rows again, on the selection, else
on the cursor's row, as one undo step. What it remembers is the last of:

- a stamp, remembered as typed and read again against today (`@+3d` counts
  from the day it is repeated);
- a named move, which remembers the destination row and its label: a
  project, Inbox or heading, and appends the rows as its last children,
  saying `moved to <label>`;
- a link, to the same row or to none;
- a substitution, with the same `old` and `new`;
- `x`, `!`, `^`, `t`, `J`, `K`, `p`, `P`, `gp` or `gP`, pressed again as the key
  it is, so `x` on a done row opens it;
- `d`, `>` or `<` with what completed it: `dd` takes rows again, `d}`
  reads its motion again from the cursor and `dic` its object;
- text typed after `o`, `O`, `A`, `I` or `cc`, when adding text where the
  typing began is all the typing did: it is typed again into a new row, or
  into each row at the place the key would have put the caret. A line that
  was split, joined, or edited elsewhere is not remembered.

A key or operator is repeated with the count it was given; a count before
`.` replaces it, and rows selected now are what it lands on. A copy, a
motion, an unreadable stamp, a move to `here`, a key that changed nothing
and `u` leave the remembered act unchanged. It lasts only for this session.
A destination that is no longer live is named on the status line and
nothing changes; moving a row under itself is refused as with `m`. With
nothing remembered, `.` says `nothing to repeat`. It works wherever the
remembered act works, including lists and filters; with sidebar focus it
does nothing. Changes made inside a row have their own `.`, described under
Inside a row.

## Keys

**Grammar.** Motions are `j` `k` `gg` `G` `Ctrl+D` `Ctrl+U` `Ctrl+F`
`Ctrl+B`, the structural motions `}` `{` `)` `(` `H` `]` `[` `zj` `zk` and the find
motions `n` `N`; `h` and `l` are fold keys, not motions. The operators are
`d`, `y`, `>` and `<`. In the outline, digits
`1` to `9` start a count and `0` continues it; `0` alone does nothing.
The status line shows, at its right and as typed, the keys that wait for
more: a count, an operator, a `g`, `z` or `i`, so `2d3` and `3g` read as
they were pressed. It does so in the outline, the sidebar, inside a row and
in help, beside whatever the line already says, and a line too narrow for
both keeps the pending keys. In the outline, a waiting `g`, `z`, operator
or operator with `g` or `i` also says at the line's left, dimmed, what may
follow it (`gg top · gf project · gl follow link · …`, `dd the row · dj } ) H ] n G…
through a motion · dic dis objects`), so the grammar teaches itself; a
count alone says nothing. While rows are selected an operator offers only
what it can take, as `dd the 3 selected rows · no motion or object while
rows are selected`, and `c` says it retypes one row. `Esc`
drops it without clearing a selection, filter or zoom. Counts do not apply
in the sidebar, help, prompts or while typing.

A count repeats `j`, `k`, the paging motions and their arrow and page
aliases, and `}`, `{`, `H`, `]`, `[`, `zj`, `zk`, `n` and `N`, stopping at either end.
`gg`, `G`, `Home` and `End` take it as the shown row to go to, counted
from 1 as `:numbers` draws the cursor's, and stop at the last: `12G` goes to
the twelfth row and `d3G` deletes through the third. `)` and `(` drop it.
`Ctrl+E` and `Ctrl+Y` take it as rows to scroll.
It also repeats `J`, `K`, `u` and `Ctrl+R`: `3J` is one undo step, while
`3u` undoes three steps. `J` and `K` stop when the row can go no further
and keep the moves already made, including in Today; at the end they say
the row is already first or last of its siblings, and that `<<`, `>>` or `m`
move it elsewhere.

`u` and `Ctrl+R` say on the status line what they took back or made
again. They name a single affected row, as in `Undo · Draft release notes
reopened`. For several rows they count what came back, went, moved, or
changed fields, as in `undo: 3 rows back` or `redo: text and tags changed on
2 rows`. A row that came back or went is
counted with the rows under it, as a delete counts them. A counted
undo says how many steps it took, as `undo: 3 steps`. The rows a step brought back,
with the rows under them, or changed are lit for a moment as a copy lights
what it took, so what came back is seen as well as read; a row a step took
away lights nothing.

`:help` lists every key; `Enter` zooms into the cursor's row.

**Structural motions** read the shown rows by depth and change no fold.
`}` and `{` go to the next and previous sibling, passing over the rows under
each; `)` and `(` go to the last and first sibling. `H` goes to the parent,
and a count climbs that many levels, stopping at the pane's top level. `]`
and `[` go to the next and previous shown row ending in a colon, at any
depth. `zj` and `zk` go to the next and previous shown row with rows under
it, folded or open, at any depth, as Vim's go to the next fold. A motion with nowhere to go stays put. In a list or a flat filter
every row is at one level, so `}` and `{` step as `j` and `k`, `)` and `(`
reach the ends and `H` stays. Like every motion they take a count, sweep
with `V` and complete an operator: `d}` deletes this branch and the next,
`y)` copies through the last sibling, `VH` selects up to the parent,
`dzj` deletes through the next row with rows under it.

**Into the match.** `gn` steps into the text of the cursor's row with the
caret on the first place the filter's words stand, and `gN` on the last; a
row that holds none hands over to the next or previous shown match that
does. The places are those a match is drawn with: each looked-for word or
phrase, ignoring case, and each tag the query names, in the line `A` opens.
Inside the row `n` and `N` go on to the next and previous place, keeping
the row and stepping into the next shown match when this one has no more,
so `/old` `Enter` `Esc` `gn` `cw` `new` `Esc` `n` `.` changes a word across
rows without leaving the text. Each row is its own undo step. After an
operator `n` and `N` stay in the row (`dn` deletes up to the next place).
A filter that names no word or tag says so and names `w`; with no filter
kept, both say there is nothing to find.

**Find motions.** `n` and `N` go to the next and previous shown row matching
a filter, stopping at the last and saying so; they do not wrap. While a
filter is on screen that is its matches, so in context they pass over the
dimmed ancestors. Otherwise it is the filter last kept with `Enter` or
dropped from the rows with `Esc`, read again against today and the whole
grammar of `/`, ancestors included: `/milk` `Enter` `Esc` leaves the cursor
on the first match in the full outline, and `n` walks the rest. A filter
dropped while still being typed is not remembered. The query lasts for the
session and is one for every place; with none, `n` says there is nothing to
find. A row inside a fold is not shown and so not found. `/` narrows the
pane and `n` moves within it, so neither is a second route to the other
(rule 3).

An operator waits for a doubled key or a motion, except `>` and `<` on a
selection, which act at once. `dd`, `yy`, `>>` and `<<` act on the cursor's
row, and `dd` and `yy` on the selection when there is one; a count takes shown rows down
from there.
With a motion they take every shown row from the cursor to its destination,
both included, leaving dimmed ancestors out. Counts before the operator
and before the motion multiply: `d3j` and `3dj` both delete four rows.
`d` or `y` with a motion is refused while rows are selected: double the
key instead. `Esc` or any other key cancels the pending operator and does
nothing. `y` alone waits; a completed copy keeps the cursor where it was.
What they write is described under Copy, paste and put.

**Row objects.** An operator also takes a part of the tree named from the
cursor's row: `ic` is the rows under it, and `is` is the row with all its
siblings. Each row goes with everything under it, shown or folded. `dic`
empties a row and `yic` copies what it holds; `<ic` dissolves a group,
leaving its rows after it; `yis` copies a whole level and `>is` is refused
as `>>` on a first row is. They are objects, as `iw` is inside a row, and
not motions: the cursor does not move, a count is dropped, and `V` does not
sweep with them. A row with nothing under it says so. A selection, a list
and a filter refuse them. No `ac` or `as` exists: the row with what is
under it is the doubled key, and the siblings with their parent is `H`
then the doubled key (rule 3).

Before `x`, `!`, `^`, `t`, `gw`, `gm`, `dd`, `yy`, `>>`, `<<`, `m`, `L`, `.`, `zc`, `zo`, or a stamp character
(`#` `@` `$` `*` `-` `~`), a count takes that many shown rows from the cursor
down, or as many as remain, without changing the selection. In a filter
in context it passes over dimmed ancestors, taking matches only, as `:all`
does. The act is one undo step; copy changes no rows. `>` and `<`, counted
or with a motion, follow the Selection rule for a block. `:numbers` shows
the count each row is at. `5v` selects five rows as five
presses of `v` would, stopping at the last row. With rows already selected,
a count before an act on rows (including `v`) is refused and says so.
The word motions that step into a row take the count as theirs, and
`Ctrl+O` and `Ctrl+I` go that many places. Every other key, including `o`,
`O`, `A`, `I`, `cc`, `R`, `C`, `Enter`, `h`, `l`, `f`, `F`, `gf`, `gl`, `gx`, `gL`, `gy`, `gn`, `gN`, `p`, `P`, `gp`, `gP`,
`zt`, `zz`, `zb`, `a`, `/`, `:`, `gv`, `gi` and `Tab`, drops the count and acts as usual, as do `zM` and `zR`.
`zm` and `zr` take the count as levels, and `Ctrl+A` and `Ctrl+X` as days.

**Moving a day.** `Ctrl+A` moves the deadline of the cursor's row, or of
each selected row, a day later and `Ctrl+X` a day earlier, as Vim adds to
a number; a row with no deadline moves its start instead, and a row with
neither is passed over. The count is days, not rows: `7 Ctrl+A` is a week.
It is one undo step, says how far it moved, and `.` moves as far again,
on the selection too. Rows with no day at all say `no day to move`. It is
the stamp `@++Nd` or `@@++Nd` made a key, since putting a day off is the
commonest change a list asks for; the stamp line keeps weeks, months and
years and setting a day outright.

**Paging.** `Ctrl+D` and `Ctrl+U` move down and up by half the pane's usable row height
(excluding header and status), at least one row, stopping at either end;
`Ctrl+F` and `Ctrl+B`, or `PgDn` and `PgUp`, move by the whole of it.
They work in outlines, lists and filters and keep the cursor visible;
in a body they move by drawn line (see Body), and inside a row they carry
the caret into the row they land on. While
typing they retain their existing behavior (`Ctrl+U` cuts before the caret),
but `PgDn` and `PgUp` page a body being typed in;
in help they retain half-page scrolling.

**Placing the row.** `zt` draws the cursor's row at the top of the pane,
`zz` in the middle and `zb` at the bottom, as far as the ends of the rows
allow. The cursor stays on its row, nothing is selected or changed, and
the pane stays there until a motion has to scroll it.

**Scrolling the pane.** `Ctrl+E` scrolls the rows up a row, showing one
more below, and `Ctrl+Y` down a row; a count scrolls that many, as far as
the ends of the rows allow. The cursor stays on its row while the row is on
the pane and otherwise moves to the nearest row still drawn, as in Vim. A
sweep follows the cursor it moves; nothing is selected or changed
otherwise.

A Vim key the outline does not bind (`i`, `s`, `S`, `r`, `X`,
`D`, `Y`, `U`, `q`) changes nothing and names the outline's way to do
what it means, as `i` says `I types at the start, A at the end; w steps
into the text`. So do the keys other programs taught: `?` names `:help`,
`Z` says every change is saved as it is made and that `:q` quits, `'` and
`` ` `` name the trail and the change list that stand in for marks, and
`Space` names `x`, `v` and `t`. `:w`, `:write`, `:wq` and `:x` answer as `Z`
does, while typed and on `Enter`, and do not quit. Each is a pointer, not a
second route (rule 3).

`A` opens the cursor's row for typing at the end of its canonical line; `I`
opens it at the start. `cc` removes its text and keeps its fields as sigils,
with a space before them and the caret at the start. Its state is explicit
so replacement text cannot change it by gaining or losing a trailing colon.
Keeping the line saves the new text in one undo step; leaving it blank keeps
the existing row with no text. All three work in lists and filters. `c` waits only for another `c`; `Esc` or any
other key drops it and does nothing.

`gi` opens typing in the row where typing last ended this session, with the
caret where it stood, as Vim's `gi`: the cursor goes to that row, and `Esc`
keeps it and returns to the outline. A body and a project's name in the
sidebar are not counted. A row since gone, or not shown here, says so and
names `u` or `g;`.

### Inside a row

A word motion typed on a row steps into its text, as if a caret had been
waiting before the line: `w` lands on the first word and `3w` on the third,
`e` on the end of the first word, and `b` on the last word, counted from the
end. `W`, `B` and `E` count anything but a blank as one word, so a sigil such
as `@2026-11-20` is one. The line is the canonical one `A` opens, sigils
included; the caret is a block on a character, and the status line says
`in the row`. A selection refuses the keys; lists and filters do not.

There the keys are the same grammar over characters, and none of them is a
key of the outline. A waiting `d`, `c` or `y` says what may follow it, as
an operator on the outline does (`dw de d$ dt, dn through a motion · diw
di" di( objects`):

- **Motions.** `h` `l` by character and `0` `^` `$` to the ends; `w` `b` `e`
  and `W` `B` `E` by word, and `ge` `gE` back to the end of the word
  before; `%` to the bracket, `(` `[` or `{`, that pairs with the one at or
  after the caret, across a body's lines; `f` `F` to a character and `t` `T` to just before
  it, with `;` again and `,` the other way; `n` `N` to the next and
  previous place the filter's words stand, as described under Into the
  match; `j` `k` by drawn line of a wrapped row, and from its last or first
  line on into the row drawn below or above, keeping this one and the
  column, as `Down` and `Up` do while typing. Each row left is its own undo
  step; a selection stays in its row, and at either end of the pane the
  caret stays put. `Left`, `Right`, `Home` and `End` are aliases. The
  outline's other motions among rows carry the caret the same way, into
  the row they land on, on its first line in the caret's column: the
  paging keys, `gg` and `G` with or without a count, as on the outline.
  `zt` `zz` `zb` draw the row at the top, middle and bottom of the pane,
  and `Ctrl+E` `Ctrl+Y` scroll the pane under it, taking the caret into
  another row only when its own would leave the pane. A selection keeps to
  its row, where `G` reaches the row's last line.
- **Operators.** `d`, `c` and `y` take a motion or a text object: `dw`,
  `c2e`, `d$`, `ct,`, `yiw`. The objects are a word (`iw`, `aw` with the
  blank beside it, `iW`, `aW`), what is between quotes or backticks (`i"`
  `a"`), and what is between brackets (`i(` or `ib`, `i[`, `i{` or `iB`,
  `i<`, and `a` for each with its brackets), and a field: `i@` a deadline
  or start, `i#` a tag or context, `i$` a state, `i~` a colour and `i*` a
  repeat. A field object is the field the caret is on, else the first
  after it, else the last before it, so `ci@` retypes the row's date from
  anywhere in the line; `i` leaves out what starts it (`@`, `@@`, `#`,
  `##`, `$`, `~`, `*`) and `a` takes the whole word with the blank after
  it, else before, as `aw` does. A word that is not read as that field,
  as `a@b` or `\#5`, is text and passed over, and a line with none says so
  and names the stamp line. A body reads no sigils, so it has none.
  `cw` on a word leaves the blank
  after it, as `ce` does. A doubled operator belongs to the outline, so
  here it cancels. `gu`, `gU` and `g~` lower, raise and switch the case of
  what a motion or an object names, as `gUiw`; doubled, as `guu`, `gUU`,
  `g~~` or `gUgU`, they take the whole line, since no outline key is
  theirs. A motion that takes the character it lands on, as `e`, `ge` and
  `%` do, takes the caret's too when it goes back.
- **Acts on characters.** `x` deletes the character and `X` the one before;
  `D` deletes and `C` changes to the end; `s` changes the character; `r`
  replaces it with the next key; `~` switches its case. `Ctrl+A` adds one,
  or the count, to the number at or after the caret, and `Ctrl+X` takes it
  away, as in Vim: `#est=2h` becomes `#est=3h`. A minus is the number's
  sign only where it starts a word, so `2026-11-09` holds three numbers, and
  leading zeros keep their width: `08` becomes `09`, while `10` less one is `9`. A
  line with no number from the caret on says so. Moving a row's dates by
  their meaning is `@++1w` on the stamp line (rule 3). `p` and `P` put
  what `d`, `c`, `y` or `x` last took after or before the caret: that is a
  text register of its own, kept for the session, and `y` also writes the
  system clipboard and draws what it took in reverse for a moment.
- **Typing.** `i` and `a` type at the caret and after it, `I` and `A` at the
  start and the end, and `c`, `C` and `s` type where they cut. `Esc` ends
  the typing and puts the caret back on a character, the last one typed,
  so the next change is made from there: `cw` `new` `Esc` `w` `.` changes
  two words on one visit.
- **Selecting.** `v` starts a selection at the caret, drawn in reverse.
  Motions and counts stretch it to wherever they go, both ends included,
  and `iw`, `a"` and the other text objects make it that object. `d` or
  `x` deletes it, `c` or `s` changes it, `y` copies it, `~` switches
  its case and `u` and `U` lower and raise it; `o` puts the caret at the
  other end, so that end moves, as it does in a sweep; the key that acts ends the selection, as do `v` and `Esc`,
  which stay in the row. The other keys do nothing meanwhile. `.` after
  such a change takes as many characters again from the caret. `V`
  selects whole lines, as in Vim, which in a row is the whole line; `v`
  in it turns it to characters and `V` in a selection of characters
  turns it to lines, while each ends a selection of its own kind.
- **Filtering.** `*` leaves the row, keeping it, and narrows the pane to
  the word under the caret as if it had been typed after `/` and kept with
  `Enter`: a sigil whole (`#work`, `$waiting`, `@2026-11-20`), else the
  word without what touches it. The cursor stays on the row, `n` and `N`
  walk the matches, and the filter line recalls it. It types nothing, so
  it is not a second route to `/` (rule 3). On a blank it says so.
- **Counts** go before a motion, an operator or an act, and multiply as in
  the outline: `3w`, `d2w`, `2dw`, `3x`, `2fa`.
- `u` and `Ctrl+R` undo and redo the changes made in this row since
  stepping in. `.` repeats the last change made inside a row at the caret,
  typed text included, and stays in the row; it is remembered for the
  session and apart from the outline's `.`.

`Esc` drops a pending count or operator, then ends a selection; otherwise
it keeps the row and returns to the outline. Typing ends where it was
opened: `Esc` after `i`, `a`, `c` or `s` pressed here goes back to the
caret, and `Esc` after `A`, `I`, `o` or `cc` pressed on the outline goes
back to the outline. The other keys of typing are the same in both: `Enter`
splits or keeps the row, and `Up` and `Down` go on typing in the next.
Everything done between stepping in and leaving is one undo step, and
nothing is written when nothing changed. `u` inside the row takes back one
change at a time, what was typed included.
A sync pass and another window's changes wait, as they do for typing.

### Typing

While typing: `Enter` inside a line splits it literally at the caret,
sigils included, and keeps typing at the start of the new row. It goes
where `o` would: first child of an open parent, otherwise next sibling.
At either end, `Enter` keeps the row and opens the next only if it was fresh.
`Backspace` at the start joins into the row drawn above, with a space
between their lines and the caret at the seam; a row with children or no
row above is left alone. A blank fresh row still disappears instead.
Each split or join is one undo step after typing ends. In lists and filters,
`Enter` only keeps the row and `Backspace` at the start does nothing.
`Up` and `Down` move one drawn line within the typed row, keeping the
column. From its first line `Up` keeps the row and goes on typing in the row
above; from its last line `Down` does the same in the row below, so a run of
rows is revised without leaving the text. Each row is its own undo step;
a fresh row left blank disappears on the way, and at either end the line
stays as it is. They
work in lists and filters too. `Home`, `End`, `Ctrl+A` and `Ctrl+E` still
mean the start or end of the whole typed row, not the drawn line; `Ctrl+U`
and `Ctrl+K` cut from the caret to them.
`Esc` keeps the row; `Tab` and `Shift+Tab` indent and outdent. There is no
cancel: `u` restores the line. `Alt+Left`, `Alt+Right` and `Alt+Backspace`
work by word, a line break counting as a blank.

### Copy, paste and put

**Copy.** `yy` puts the cursor's row or selection, with whole subtrees, on the
system clipboard and one unnamed register as tab-indented row-grammar lines.
Depth is relative to the copied roots; selected descendants are not written
twice. Deleted rows are omitted; folded and hidden closed descendants are included. The status says
`copied N rows`. The rows it took, those beneath them included, are lit for a
moment (200 ms) in a colour of their own, over the selection and the
cursor, so the copy can be checked against the screen; a copy made sooner
takes the light over. Copy works in lists and filters, using the chosen rows
without adding dimmed ancestors. It keeps the selection and cursor and makes
no undo step. `y` with a motion copies the inclusive shown range, excluding
dimmed ancestors, with the same message. `dd` and `d` with a
motion write the same subtree text before deleting, as one undo step, and
say `deleted N rows`, counting the rows under each as copy does: delete
asks nothing (rule 1), so a folded row says how much went with it. Undo
restores the rows and leaves the register intact. The register lasts for the
session only and is never stored.

Copy and export write each line against its own parent's default. Pasting
under the same kind of parent round-trips the text, state, row-grammar fields,
sibling order and hierarchy. An otherwise empty row is written with its state
sigil (`$open` for an open task, `//` for a note), at its indentation, and
kept through editor insertion until parsing; it counts as a row and keeps
its children. Whitespace-only external lines may still be ignored. There is
no row-count limit; the entire paste is one undo step, including more than
2000 rows.

Two escapes preserve literal text. First, the sigil formatter adds one
backslash to any text token with zero or more backslashes before a recognized
sigil, anywhere in a line. The sigil parser removes exactly one and keeps the
rest literal; unescaped sigils remain metadata, and backslashes before
non-sigils stay unchanged. Second, copy/export prefix one backslash to a
formatted line beginning with `- `, `* `, `+ `, `• `, `[ ] `, `[x] `, `[X] `,
`>` or a backslash, since a line starting `>` is a body line (see Body). After reading indentation, paste removes this protective
backslash only before one of those prefixes or another backslash, then skips
bullet/checkbox normalization, including in a single-line row editor.
Transport encoding follows sigil formatting; transport decoding precedes
sigil parsing. Thus stored `\#tag` has three leading backslashes on the
clipboard, two after transport decoding, and one after parsing. Prompts keep
typed text. Defaults are not preserved when pasting under a different kind
of parent.

**Paste.** One pasted line is typed text, with spaces preserved, except an
unescaped checkbox line (optionally after a list bullet): its normalized text
is inserted at the caret with `$open` for `[ ]` or `$done` for `[x]`, and editing
continues. Several lines become rows: the first joins the row being typed
and the rest follow it. When nothing is being typed, all pasted lines become
rows after the cursor. Indentation of any unit is depth; `-`, `*`,
`+` and `•` bullets are dropped; `[ ]` adds `$open` and `[x]` adds `$done`,
so checkboxes stay tasks wherever pasted. The appended state wins over any
state sigil in the pasted text. The whole paste, with the row it was typed
into, is one undo step. Rows cannot be pasted into a list, a
filter, or over a selection. Pasted into a prompt, lines stay typed text and
join into one. A new row left blank disappears. Newly pasted or put closed
rows stay visible until the place is left, so the cursor can land on the
last row even with `:closed` on.

**Put.** `p` puts the session register after the cursor's row and `P` before
it, as new rows at the cursor's level. Depth, states and fields are read as
with terminal paste; the whole put is one undo step. The cursor lands on the
last row put and the status says `put N rows`. Each put makes fresh rows and
leaves the register unchanged: `yyp` duplicates a row with its subtree,
`ddp` swaps a row with the one below, and `p` twice puts twice. An empty
register says `nothing to put`; in an empty place either key adds children
of that place. Lists, filters and selections refuse put; with sidebar focus
both keys do nothing. Put does not
keep a row's identity; `m`, `J` and `K` do.

A delete replaces the register, so after `yy` and a `dd` on the way `p`
puts the deleted rows. `gp` and `gP` put the last copy instead, what `y`
last took, after or before the cursor's row, under every rule of `p` and
`P`. With nothing copied yet they say so. Until a delete follows a copy
the two registers hold the same rows.

`o` on an open parent adds its first child; otherwise it adds the next
sibling.

### Body

A row's body is the text that does not fit on its line: notes, a draft,
what was agreed. It is read where the row is opened, at the head of the
pane, so it has the pane's whole width and nothing beside it (rule 6).

**Drawn.** Plain text in the text colour, each line wrapped at the pane's
width as a row wraps, blank lines kept, a tab drawn to the next stop of
four. Nothing in it is coloured: no sigil, no address, no formatting. A
dimmed rule sets it apart from the rows below when there are any. In the
outline, lists and filters its row shows `≡` (see On the row).

**Folded.** Above the rows a body is folded to one line, its first line
with text and how many lines follow it, dimmed (`Plan the cutover +12`),
so it never pushes the rows off the screen. Inside the body `zo` keeps it
open above the rows, whole and wrapped, `zc` folds it again and `za` turns
it over; the status line says which, and it shows once the caret leaves.
Which bodies stay open is kept on this machine beside the folds, and is not
logged. An open body taller than the room above the cursor's row gives up
its first lines, so the cursor is always seen.

**Focused.** While the caret is in the body, folded or open, it takes the
whole pane: the rows wait below it, and it scrolls to keep the caret's line
in view.

**Reached.** `k` on the first row of the pane, or in a pane with no rows,
steps into the body, on its last line, and the status line says `in the
body`. An empty body takes no lines; `k` still reaches it, drawn as one
dimmed line, `no body · A writes one`, while the caret is there. The cursor
never lands in a body by itself: a place opens on its rows. `j` from the
body's last line, and `Esc`, return
to the first row. A selection refuses the step and says so. Nothing on screen shows
the way in, so while the cursor is on the first row of a pane whose row
has a body, with nothing pending or selected, the status line says `k
edits its body`. A pane with no body says nothing there: a hint on every
first row would soon go unread. `:help` and the tutorial's zoom step,
whose row has a body, teach the key.

**Edited.** Inside the body the keys are the in-row grammar, over lines as
well as characters, and none of them is a key of the outline:

- **Motions.** Every motion of a row; `j` `k` by drawn line, staying in the
  body; `}` `{` to the next and previous blank line, `)` `(` to the next and
  previous sentence; `gg` and `G` to the first and last line. `Ctrl+D`
  and `Ctrl+U` move half the body's room by drawn line, and `Ctrl+F`,
  `Ctrl+B`, `PgDn` and `PgUp` all of it, scrolling as far so the caret keeps
  its place on the pane, and stopping at either end, still in the body.
  `zt` `zz` `zb` draw the caret's line at the top, middle and bottom, and
  `Ctrl+E` `Ctrl+Y` scroll the lines under the caret, as among the rows.
  `PgDn` and `PgUp` page this way while typing too.
- **Operators.** `d`, `c` and `y` take those motions and the row's objects,
  and `ip` and `ap` for a paragraph, without or with the blank lines after
  it. Doubled, as `dd`, `cc` and `yy`, they take whole lines here, since
  the body has no rows to give them to; `gu`, `gU` and `g~` take lines
  doubled and with `j` `k` as `d` does. With a paging key, as `d Ctrl+D`,
  they take the whole lines from the caret's to the one the key goes to.
- **Acts and typing.** Those of a row, by the caret's line where a row
  goes to its end: `0` `^` `$`, `I` `A`, `D` `C`, `x` and `X` keep to the
  line. `o` and `O` open a line below and above, `J` joins the next line on
  with one blank, and `p` and `P` put lines that `dd` or `yy` took below
  and above the caret's line. What a body gives a row joins into one line. While
  typing, `Enter` is a newline, `Tab` types a tab, and `Up` and `Down` stay
  in the body. The keys of a typed line keep to the caret's: `Home` and
  `Ctrl+A`, `End` and `Ctrl+E` go to its ends, and `Ctrl+U` and `Ctrl+K`
  cut to them. A paste is typed text, every line and blank kept, with no
  bullets or checkboxes read: a body never makes rows.
- **Selected lines.** A selection made with `V` grows by whole lines, and
  `d`, `c`, `y` and `~` take them as `dd`, `cc` and `yy` do, so `p` puts
  them back as lines. `>` and `<` shift the lines a selection stands on,
  made with `v` or `V`, as in Vim's visual mode: `>` puts a tab before each
  line with text, and `<` takes one away, else up to four spaces. A count
  shifts by so many. As with rows (see Selection), the selection stays, so
  each press shifts again; each shift is one step for `u`, and `.` does not
  repeat it. Lines with nothing to shift say so.
- `u`, `Ctrl+R` and `.` work as in a row. Everything done between stepping
  in and leaving is one undo step; nothing is written when nothing changed.

**Found.** The filter reads the body (see Filter), and the row it found
there draws its `≡` as a match. Inside the body, `n` and `N` step through
the places the filter's words stand in it and stay in it; `*` filters
nothing there and says so. `:s/old/new` changes the row's line only.

**Carried.** The body travels with its row: a move, archive, delete, copy
and put take it, and undo brings it back. Copy, `:export` and `docket ls`
with no filter write each line of it under the row, one tab deeper, after `>` and a space,
or `>` alone for a blank line. Paste and `:import` read such lines as the
body of the row line above them, and a `>` line with no row above stays
text. `docket ls` with a filter keeps one line per row and leaves bodies
out, so a script reads what it read before. The body is one field, so when two machines change it, the later
change wins whole.

**Fast.** Only the lines on screen are wrapped and drawn, so a body of
5,000 lines keeps typing in it within rule 5's 16 ms.

## Sigils

A sigil is a whole word, so `R&D`, `a@b` and `wow!` stay prose. One the
grammar cannot read also stays prose (`@alice`, `#123`, `$5`). `\#tag` keeps a readable sigil literal.

| Sigil | Field | Accepts |
| --- | --- | --- |
| `!` | `flag` | The word `!` alone |
| `^` | `pin` | The word `^` alone |
| `#tag` | `tags` | A word starting with a letter; stored lowercase, once. `#name=value` carries a value, kept as typed: a name is held once, so a later value replaces the earlier where it sits |
| `@date` | `due` | `today`, `tomorrow`, a weekday (the next one, never today), `+3d`, `+2w`, `MM-DD` or a month named as the row shows it, `dec4` or `dec-4` (the next such day), `jan5-2027`, `YYYY-MM-DD`, `eow`, the end of this week (Sunday, today on a Sunday), and `eom`, the last day of this month |
| `@@date` | `start` | The same forms as `@date` |
| `*interval` | `repeat` | A count and `d`, `w`, `m` or `y` (`*3d`, `*2w`), or `daily`, `weekly`, `monthly`, `yearly` |
| `//` | `state` | The word `//` leading the line: the row is a note (see Default state) |
| `$state` | `state` | `open`, `doing`, `waiting`, `done`, `canceled`, `parked`, `note`, or an unambiguous prefix (`$w`, `$c`, `$p`; `$d` is not one). `$next`, `$first`, `$ready`, `$today`, `$missed`, `$dodged`, `$keystone`, `$borrowed`, `$near` and `$project` are read by the filter only: they are not states |
| `##context` | `context` | A tag's name, without a value: `##home`, `##phone`. A row has one; a later one replaces it. `##` alone and `##1` stay prose |
| `~colour` | `color` | A colour name: `red`, `orange`, `yellow`, `lime`, `green`, `teal`, `cyan`, `blue`, `indigo`, `purple`, `magenta`, `pink`, `brown`, `gray`; or a hex value, `#rgb` or `#rrggbb`, stored as `#rrggbb`. Read on any row, drawn on projects only. The filter reads `~` as a time instead |
| `%name` | | On the capture line only: the project or heading to file the row in |

`#est` values are numbers with `m`, `h` or `d` (a day is 8 hours); a bare
number means hours. Unreadable or negative values add nothing. The header
sums estimates only for tasks left to do, writing hours and minutes, never
days, rounded to the nearest minute after adding.

### Triggers

A step is begun more often when it says what sets it off: `after lunch::
call Ana` is started by lunch ending, where `call Ana` waits to be
remembered. So a title may lead with its trigger, ended by `::`.

- **Read.** The trigger is the words up to and including the first that
  ends in `::` after other characters, when a word follows it. One colon is
  a title's own, so `Bug: crash on save` and `Re: invoice` have none, and a
  heading still ends in its colon. A `::` standing alone, or ending the
  title, is text.
- **Drawn.** The trigger is in italic, in the row's own colours, and its
  `::` is drawn as one colon: `after lunch: call Ana`. Every row reads it,
  a task and a note alike, in outlines, lists and filters.
- **Kept.** It is part of `text`, not a field: the edit line, `:export`,
  `docket ls` and the pickers show `::` as typed, and the filter finds its
  words as any others. Where a title is quoted, in a cue, a link, the
  header, the window's title or the menu bar, it reads as its row does, with one colon.
- **Not formatting.** `::` marks what a row is waiting for, as a colon marks
  a heading; nothing else in a title is styled (see Not planned). It sets
  no reminder and no time of day: the trigger is for the reader.

Typed in a row, sigils become fields when the edit ends and may sit anywhere
in the line; a repeated `@` or `$` takes the last. `A` opens a row showing its
canonical line: text, `!`, `^`, `@YYYY-MM-DD`, tags, context, state. Deleting a sigil from
that line clears its field. Typed on a row outside an edit, they open the
stamp line.

### While typing sigils

On every line that reads sigils (a row, the capture line,
the stamp line, the filter) a word the line reads as a sigil is drawn in the
accent colour, and a word that starts like one and cannot be read in the
warning colour, so a mistyped `@firday` is seen before `Enter`. A day
being typed at the end of a row, the capture or the stamp line, once it
reads, is named in full on the status line with how far off it is, as
`@+10d is Wed Nov 25 · in 10 days` or `@@eow is Sun Nov 22 · in 7 days`,
so the day `Enter` keeps is seen first, followed by how many deliveries
outside parked work are due that day already, the row being typed left
out, as `· 3 due then`. With no values listed, two weeks are drawn where
the list would hang, from the Monday of the day's week, under a header of
weekdays and the month: the day reversed, today underlined, days gone dim,
and each day to come with deliveries due in the warning colour, or the alert
colour and bold from three, so a full day is seen before the deadline is
kept. While the date words are listed over the rows, the list names them
instead. The filter reads its days
back in words already, so it says nothing more. A
`~colour` is drawn in the colour it names instead, so it is seen before
it is kept. At the end of the line, `Right` extends a sigil with the first
matching value in its completion list. The capture line also names where
the row will land. The row being typed shows the glyph of what its line
makes it so far: `○` under a heading, `·` once its text ends in a colon,
`◔` when `$w` is typed, so what `Enter` keeps is seen first.

Each sigil with values to take lists them one per line as soon as its mark
ends the typed line. The list opens above a prompt, or beside a row being
edited, below the word when there is room. `#` lists the tags in use in
their colours, and `##` the contexts, most used first. Each name or tag
value shows how many rows carry it. `$` lists the states, `@` and `@@` the
date words, and `~` the colour names, each drawn in itself. A `~#` asks for
a hex value. The status line marks a new tag or context and gives the use
count for a finished tag or context on a row, stamp or capture line. On a
filter it reads the finished query back in words. On the stamp line `-#`
and `-##` list what could be taken
off; a removal that takes no value lists nothing. `Tab`, `Down` and `Ctrl+N` write the next value, `Shift+Tab`,
`Up` and `Ctrl+P` the one before, and past either end the word is as it was
typed. The one written is reversed. On a row, capture or stamp line, those
keys walk the list as soon as it appears. On a filter, `Tab`, `Shift+Tab`,
`Ctrl+N` or `Ctrl+P` begins the walk, and until then `Down` and `Up`
recall. Other keys end the walk and keep what is written. A value typed in
full, or a hex value, lists nothing.

### Default state

A row whose line names no state is a note when it is
top-level or its text ends in a colon. Otherwise it is an open task: children
of a project, the Inbox, a heading, a note or a task default to tasks, so `o`
builds a hierarchy of tasks at any depth. A line led by the word `//`, as
`// call Bob`, is a note wherever it stands: the mark is read and dropped as a
sigil is, never stored, and only as the line's first word, so `a//b`, `x // y`
and `//x` stay prose and `\//` keeps a leading one literal; while typed it
is coloured as a sigil only there. `$note` still reads, but a note is
spelled `//`. With `A` or `I`, the line spells the state
only where the row differs from that default, so a note under a task leads
with `//`, and `I` types after the mark; `cc` always spells it to preserve the
state while replacing text, and keeps typing after a note's mark. Stored fields remain
the truth; existing rows keep their states without migration. A row keeps
its state when it moves, including while editing. A fresh row takes the
default of where it ends up when the edit is kept.

### On the row

One glyph column says what the row is: `○` open, `●` doing,
`◔` waiting, `✓` done, `✕` canceled, `◌` parked; a note shows `▾` or `▸` when it has
children and a dimmed `·` otherwise, so its depth is read off the same column. A folded row
counts the rows it hides after its text (`+3`): a task, which keeps its
state glyph, and a note, unless it is a heading that says its progress. A row ending in a colon shows
dimmed `done/total` after its text when it has tasks beneath it, at any depth,
folded or not, led by a bar of five cells, as `━━─── 2/5`: a cell filled in
dim for each fifth done, rounded, the rest faint, never empty once anything
is done and never full while anything is left. Headings are compared down
the pane without reading a number. While a row under a heading is lit as
done, the bar's filled edge is lit in the accent, so the heading is seen
to move. Canceled and parked rows are left out of the total.
A task that borrows a deadline says it after its own, as `· due Thu via
Book movers` (see Borrowed deadlines).
A `doing` row shows its duration in dim text after its fields. It reads
`1h40m` when it went doing today, from one minute up, and
`doing since Nov 18` when it went doing on an earlier
day, so a row left overnight is not read as worked on for 19 hours. With a
readable `#est`, a duration past it takes the warning colour: past what the
estimate comes to at the user's pace, when there is one (see Your pace),
since that is when the work has truly run over. It is read
from `changed` and the clock when drawn, redrawn each minute, and said in
the outline, lists and filters; a row closed or parked says none.
A row with a body shows a dimmed `≡` right after its text, before any count
or progress, in the outline, lists and filters alike; how long the body is
is not said.
The outline's shape is read at a glance: a row ending in a colon is drawn
bold in the accent colour, a top-level row bold, unless it is closed,
parked or not yet started, which dims it as any row. A heading with every
task under it done stays bold and is dimmed, so what is finished does not
ask to be read.
A project with a colour is drawn bold in it, in its row, its sidebar entry,
the header and the project named after a row in a flat view; the colour is
not written out after the text, since the colour says it. Closed, parked
or not yet started, it is dimmed as any row.
Fields follow the text, each in
the sigil that writes it, and then `→` with the row a link points at. Each
`#tag` is drawn in its own colour; a closed or parked row dims its tags
with the rest. A context leads the text in brackets, `[phone] Call Ann`,
so where the work is done is read first, in the colour its name hashes
to as a tag's does; a filter that asks for it marks it as it marks a tag. A pinned row
shows `^` in the accent colour after its text and flag, so the row says
which way `^` will go. A row
picked for Today shows `★` in the accent colour after its text and flag,
wherever it is drawn but in Today: `t` toggles the pick, so the row says
which way the key will go. The deadline reads `@today`, `@tomorrow`, `@fri`,
`@Nov 20`. A deadline or start day outside the current year names the year,
as `@Jan 5 2027` or `@@Jan 5 2027`, even across a nearby year boundary.
`A` still opens the canonical `@2027-01-05` or `@@2027-01-05` for editing.
An overdue deadline takes the alert colour and bold, and one within a week
the warning colour, as the sidebar marks the row's project, so the row
behind a mark is found; a later one is dim. They hold until the row is
done or canceled, which dims the whole row. The flag `!` is bold in the
warning colour: the alert colour is kept for an overdue deadline and what
was not written, so a list of flagged rows raises no alarm. A word starting `http://`,
`https://`, `message://` or `file://` is written as a terminal hyperlink, without the punctuation a
sentence leaves after it; every piece of an address broken across lines
carries the whole of it, so it opens wherever it is clicked.

**Parked** is "not now" for any row: a project leaves the active list, and a
parked row and everything under it is in no computed list however long it
sits. It is the one place for work that is kept and not being done. Today
still shows a parked row that was picked, since a pick is explicit.

### States and dates that move

`x` toggles done and open; `!` toggles the flag. Every other state is typed
or stamped.
Any change of state stamps `changed`.

**Start.** A row whose start day is ahead is dimmed like a parked one and is
never stale. On the day it reads as live again and is in Today. The filter
reads `@@` (has a start day) and `@@later` (one still ahead).

**Repeat.** A repeating row is never done. Closing it, by `x`, a stamp or its
line, moves it on and leaves it open: its deadline goes to the next one after
today, counted from the deadline so the weekday or day of month holds, and
its start day moves with it; with no deadline, its start day goes one
interval on from today. A month step keeps the day, landing on the last day
of a shorter month. The status line says when it is next. The row is changed
in place, never copied, so two machines closing it cannot make two.
Every done row under it, at any depth, reopens with `changed` stamped in
the same undo step. Canceled, parked, waiting, doing and open rows and notes
stay as they are, and no date under it changes. One `u` restores the parent's
dates and every reopened row; `.` repeats the close.
The close also writes `done/` and the day it was made, in the same step:
since the dates move on, that field is what says the work was done. Closed
late, past several missed dates, it is one day done; closed twice in a day,
still one. Moving a date, changing the interval, or a row under it reopening
writes none, and closing a follow-up writes none. Undo takes the day back
with the dates, and redo writes the same day again, whenever it is pressed.

**Follow-up.** A waiting row that repeats, with a start day and no
deadline, is a follow-up: `Chase Ann $waiting *3d @@mon` comes back to Today
on Monday and every three days after while it waits, so a reply that does
not come is chased without a reminder of its own. Its start day is read as
it stands: from the day it names, stepped on by the interval to the first
such day not before today. Today, `@@date` and the drawn `@@` read that
day, so between follow-ups the row names the next one; `A` still opens the
start as typed. Nothing is written as the days pass, so a follow-up missed
is gone from Today until the next, as any start day is. Closing a follow-up
closes it for good, since what it waited for has come: it does not move
on. A waiting row with a deadline is not a follow-up but a repeating row
that waits, and moves on when closed as any repeating row does.

## Outside the app

`docket add LINE` captures without opening the outline. The line is read as
the capture line reads it: sigils become fields and a `%name` word files it
in a project or heading, else it goes to the Inbox. With no words, each line
of standard input is one row. It prints where each row went, and a twin
after it, as `added to Inbox · already in Admin: Renew passport` (see
Twins), and then a pace its words keep (see Rhythm); with
`DOCKET_CAPTURE_RECEIPT` set to `1` it prints each as JSON, the twin as
`like` and the pace as `rhythm`, each left out when there is none. It exits
non-zero with nothing added when a line holds nothing to add. It is one
short-lived window on the database, under the rules of Two windows: an open
window sees the row at its next key, and a sync pass runs before it ends.

`docket ls FILTER` prints the rows a filter matches, read as `/` reads it
across every project and the Inbox, so the outline answers a script, a
status bar or a pipe. Each row is one line: the row in the row grammar, a
task always spelling its state since no outline is there to read a default
from, then a tab and where the row lives (`Alpha › TUI`). The Inbox's rows
come first, and the order is a flat filter's: the outline's, or soonest
deadline first when the filter asks about deadlines, closed rows last. `&.` has no cursor to
read and matches nothing. With no filter it prints the whole outline as
`:export` writes it, tab-indented, which `:import` and paste read back. It
changes nothing, prints nothing when nothing matches, and does not sync.
For example, `docket ls '"per the spec"'` finds a phrase, and
`docket ls '$first -<$'` prints the next action under each heading and project.

Quitting `docket` leaves one line in the shell, once the screen is gone:
what the day finished and what Today still holds, as `docket: 4 done today
· 2 still in Today`. Done counts rows closed as done on this day, wherever
they are; Today counts its picks not yet closed, as the sidebar does. A day
with neither leaves nothing, and a quit that failed leaves only its error.

`docket --version` prints `docket version V (commit: C, built: T)`, the
parentheses left out of a plain `go build`.

These are the commands for use from a shell.

### Docket.app

`macos/` builds Docket.app: its own window, Dock and menu-bar icons, and a
global shortcut that shows or hides it. It runs the ordinary `docket` on a
pty inside an embedded Ghostty terminal and changes nothing in the outline
by itself; [`macos/README.md`](macos/README.md) is its contract, quick
capture, the overdue count, the two notices and opening `docket://row/`
links included. It reaches the
outline only through `docket add`, `docket ls` and two read-only queries of
its own: `--capture-preview` reads a draft with the capture parser, and
`--capture-vocabulary` lists what each sigil takes and the word that files a
row in each place, so the app holds no copy of the grammar.

## Not planned

A reminder for one row, or a time of day on one, attachments, a details panel (a body is read in the
pane, not beside it), import from v1, any
command-line interface beyond `docket add`, `docket ls` and `--version`, macros (`.`,
`:all` and `:s` repeat what a recording would), marks (the trail, the change list, links and each
place's remembered cursor reach the same rows), inline formatting.

## Tests

Behaviour is tested by pressing keys against the model and comparing the
drawn rows, in the test files of `internal/tui`,
each named for what it tests. A new behaviour arrives with a
scenario; a test that reaches into the model's fields is the exception.

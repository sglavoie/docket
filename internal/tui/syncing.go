package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/store"
)

// syncDoneMsg is a pass's work in the folder, finished and ready to apply.
type syncDoneMsg struct{ read *store.SyncRead }

// syncStart begins exchanging operations with the other machines. What is
// to be written is read here; the folder, which may be slow, is worked in
// away from the keys, and syncDone applies what was found there. It waits
// while a line is being typed, since that line is not stored yet.
func (m *Model) syncStart(loud bool) {
	if m.syncDir == "" || m.edit != nil || m.ask != nil {
		return
	}
	m.syncLoud = m.syncLoud || loud
	if m.syncIO != nil {
		m.syncWant = m.syncWant || loud
		return
	}
	job, err := m.backend.SyncBegin(m.syncDir)
	if err != nil {
		m.syncFail(err)
		return
	}
	m.syncIO = func() tea.Msg { return syncDoneMsg{job.Run()} }
}

// syncCmd hands the program a pass that has begun, once.
func (m *Model) syncCmd() tea.Cmd {
	if m.syncIO == nil || m.syncSent {
		return nil
	}
	m.syncSent = true
	return m.syncIO
}

func (m *Model) syncFail(err error) {
	m.syncNote, m.syncFailed = "sync failed", true
	m.msg = "sync failed: " + err.Error()
	m.syncLoud, m.syncAgain = false, false
}

// syncSettle applies a finished pass once nothing is being typed: what it
// brings may redraw the outline, and a typed line exists only here.
func (m *Model) syncSettle() {
	if m.syncHeld == nil || m.edit != nil || m.ask != nil {
		return
	}
	done := *m.syncHeld
	m.syncHeld, m.syncIO, m.syncSent = nil, nil, false
	if m.syncDir == "" {
		m.syncLoud, m.syncWant, m.syncAgain = false, false, false
		return
	}
	report, err := m.backend.SyncEnd(done.read)
	if err != nil {
		m.syncFail(err)
		return
	}
	// This machine's file was gone from the folder: it is written whole.
	if report.Again && !m.syncAgain {
		m.syncAgain = true
		m.syncStart(false)
		return
	}
	loud := m.syncLoud
	m.syncLoud, m.syncAgain = false, false
	m.syncNote, m.syncFailed = "synced "+m.today().Format("15:04"), false
	if report.Waiting > 0 {
		// Changes that name a row which has not arrived yet.
		m.syncNote += fmt.Sprintf(" · %d waiting", report.Waiting)
	}
	switch {
	case report.Changed > 0:
		if m.reload() {
			m.msg = fmt.Sprintf("synced: %d changes from other machines", report.Changed)
		}
	case loud && report.Machines == 1:
		m.msg = "synced with 1 other machine"
	case loud:
		m.msg = fmt.Sprintf("synced with %d other machines", report.Machines)
	}
	// A file that cannot be read past a line holds back everything after
	// it, so it is said for as long as it lasts.
	if len(report.Stuck) > 0 {
		at := report.Stuck[0]
		m.syncNote, m.syncFailed = "sync stuck", true
		m.msg = fmt.Sprintf("sync stuck: line %d of %s cannot be read, and nothing after it is applied", at.Line, at.File)
		if more := len(report.Stuck) - 1; more > 0 {
			m.msg += fmt.Sprintf(" (and %d more)", more)
		}
	}
	if m.syncWant {
		m.syncWant = false
		m.syncStart(true)
	}
}

// syncQuit is the last pass, done whole before the program ends.
func (m *Model) syncQuit() {
	if m.syncDir != "" {
		_, _ = m.backend.Sync(m.syncDir)
	}
}

// backup takes the day's snapshot when the day has turned over while the
// app stayed open.
func (m *Model) backup() {
	day := m.today().Format("2006-01-02")
	if day == m.backedUp {
		return
	}
	m.backedUp = day
	if err := m.backend.DailyBackup(day); err != nil {
		m.msg = "no backup today: " + err.Error()
	}
}

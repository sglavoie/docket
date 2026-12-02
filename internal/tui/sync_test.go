package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTwoMachinesShareAnOutline(t *testing.T) {
	shared := t.TempDir()
	desk := open(t, filepath.Join(t.TempDir(), "desk.db")).wide()
	lap := open(t, filepath.Join(t.TempDir(), "lap.db")).wide()

	desk.press(":", `"sync `+shared+`"`, "enter")
	if desk.m.msg != "synced with 0 other machines" {
		t.Fatalf("msg = %q", desk.m.msg)
	}
	desk.press("o", `"Alpha"`, "enter", "tab", `"Write the spec #doc"`, "enter", `"Ship it @fri"`, "esc")
	desk.tick() // the minute tick carries it out

	lap.press(":", `"sync `+shared+`"`, "enter")
	lap.want(
		"▌ ▾ Alpha",
		"    ○ Write the spec #doc",
		"    ○ Ship it @fri",
	)
	lap.wantSide(
		"Inbox",
		"Today",
		"Waiting",
		"Stale",
		"▌ Projects",
		"Alpha @",
		lap.m.syncNote,
	)
	if !strings.HasPrefix(lap.m.syncNote, "synced ") || !strings.HasPrefix(lap.m.msg, "synced: ") {
		t.Fatalf("note = %q, msg = %q", lap.m.syncNote, lap.m.msg)
	}

	// Each machine changes a different field of the same row, and the lap
	// adds a row; neither has seen the other's change.
	lap.press("j", "x", "o", `"Announce"`, "esc")
	desk.press("k", "A", `" v2"`, "esc")
	lap.tick()
	desk.tick()
	lap.tick()
	for _, h := range []*harness{desk, lap} {
		h.press("g", "g")
		h.want(
			"▌ ▾ Alpha",
			"    ✓ Write the spec v2 #doc",
			"    ○ Announce",
			"    ○ Ship it @fri",
		)
	}
	if lap.m.msg != "" && desk.m.msg != "" {
		t.Fatalf("msgs = %q, %q", lap.m.msg, desk.m.msg)
	}

	// Undo on one machine is a new change, and reaches the other.
	lap.press("j", "u")
	lap.tick()
	desk.tick()
	desk.want(
		"▌ ▾ Alpha",
		"    ✓ Write the spec v2 #doc",
		"    ○ Ship it @fri",
	)

	// Sync waits while a line is being typed, and can be turned off.
	desk.press("o", `"half typed"`)
	lap.press("g", "g", "j", "!")
	lap.tick()
	desk.tick()
	if string(desk.m.edit.buf) != "half typed" {
		t.Fatal("sync interrupted typing")
	}
	desk.press("esc")
	desk.tick()
	desk.want(
		"  ▾ Alpha",
		"▌   ○ half typed",
		"    ✓ Write the spec v2 ! #doc",
		"    ○ Ship it @fri",
	)
	// A saved filter is a row like any other, so it travels too.
	desk.press("/", `"#doc"`, "enter", ":", `"save docs"`, "enter", "esc")
	desk.tick()
	lap.tick()
	lap.press("F", `"/docs"`, "enter")
	lap.want(
		"  ▾ Alpha",
		"▌   ✓ Write the spec v2 ! #doc",
	)

	desk.press(":", `"sync off"`, "enter")
	if desk.m.msg != "sync is off" || desk.m.syncDir != "" || desk.m.syncNote != "" {
		t.Fatalf("msg = %q", desk.m.msg)
	}
}

func TestAFailedSyncIsSaidAndWorkGoesOn(t *testing.T) {
	h := work(t)
	notAFolder := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notAFolder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.press(":", `"sync `+notAFolder+`"`, "enter")
	if !strings.HasPrefix(h.m.msg, "sync failed: ") {
		t.Fatalf("msg = %q", h.m.msg)
	}
	h.press("x")
	h.want(
		"  ▾ Beta",
		"▌   ✓ Fix cache #bug",
		"  ▾ Alpha",
		"    ○ Fix login ! #bug",
		"    ○ Write docs @fri #docs",
		"    ○ Refactor auth #bug",
	)
	h.wantSide(
		"Inbox",
		"Today",
		"Waiting",
		"Stale",
		"▌ Projects",
		"Beta ∅",
		"Alpha @",
		"sync failed",
	)
	if !strings.Contains(h.m.View().Content, darkPalette.alert+"sync failed") {
		t.Fatal("a failed sync is not shown as an alarm")
	}
}

func TestTwoWindowsOnOneDatabaseStayInStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "docket.db")
	one, two := open(t, path), open(t, path)
	n := 0
	two.m.newID = func() string { n++; return fmt.Sprintf("second-window-%03d", n) }

	one.press("o", `"Alpha"`, "enter", "tab", `"From the first window"`, "esc")
	// The second window sees it at its next key, here a harmless one.
	two.press("g", "g")
	two.want(
		"▌ ▾ Alpha",
		"    ○ From the first window",
	)
	two.press("j", "o", `"From the second"`, "esc", "k", "x")
	// The first window, mid-typing, is left alone; its row is not stored
	// yet. When the row is kept it catches up, and nothing is lost.
	one.press("o", `"typed meanwhile"`)
	one.tick()
	if one.m.edit == nil || string(one.m.edit.buf) != "typed meanwhile" {
		t.Fatal("the other window's change interrupted typing")
	}
	one.press("esc")
	want := []string{
		"  ▾ Alpha",
		"    ✓ From the first window",
		"▌   ○ typed meanwhile",
		"    ○ From the second",
	}
	one.want(want...)
	two.press("j")
	two.want(want...)

	// Undo in one window is seen in the other.
	one.press("u")
	two.press("k")
	two.want(
		"  ▾ Alpha",
		"▌   ✓ From the first window",
		"    ○ From the second",
	)
}

func TestAStuckSyncFileIsNamed(t *testing.T) {
	shared := t.TempDir()
	desk := open(t, filepath.Join(t.TempDir(), "desk.db")).wide()
	lap := open(t, filepath.Join(t.TempDir(), "lap.db")).wide()
	desk.press(":", `"sync `+shared+`"`, "enter")
	desk.press("o", `"Alpha"`, "esc")
	desk.tick()
	files, _ := filepath.Glob(filepath.Join(shared, "*.ops"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	f, err := os.OpenFile(files[0], os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, "damaged in transit")
	f.Close()
	desk.press("o", `"Beta"`, "esc")
	desk.tick()

	// One pass waits, since a file may be seen half copied.
	lap.press(":", `"sync `+shared+`"`, "enter")
	if lap.m.syncFailed {
		t.Fatalf("said at once: %q", lap.m.msg)
	}
	lap.tick()
	name := filepath.Base(files[0])
	if !strings.HasPrefix(lap.m.msg, "sync stuck: line ") || !strings.Contains(lap.m.msg, " of "+name+" cannot be read") {
		t.Fatalf("msg = %q", lap.m.msg)
	}
	if !strings.Contains(lap.m.View().Content, darkPalette.alert+"sync stuck") {
		t.Fatal("a stuck sync is not shown as an alarm")
	}
	// What came before the damage is here, and work goes on.
	lap.press("g", "g")
	lap.want("▌ · Alpha")
}

func TestASyncThatEndsWhileTypingWaitsForTheRow(t *testing.T) {
	shared := t.TempDir()
	desk := open(t, filepath.Join(t.TempDir(), "desk.db")).wide()
	lap := open(t, filepath.Join(t.TempDir(), "lap.db")).wide()
	desk.press(":", `"sync `+shared+`"`, "enter", "o", `"Alpha"`, "esc")
	desk.tick()
	lap.press(":", `"sync `+shared+`"`, "enter")
	desk.press("o", `"Beta"`, "esc")
	desk.tick()

	// The pass starts, and a row is begun before the folder answers.
	_, cmd := lap.m.Update(tickMsg{})
	if cmd == nil || lap.m.syncIO == nil {
		t.Fatal("the tick started no pass")
	}
	work := lap.m.syncIO
	lap.m.Update(key("o"))
	for _, r := range "typed meanwhile" {
		lap.m.Update(key(string(r)))
	}
	lap.m.Update(work())
	if lap.m.edit == nil || string(lap.m.edit.buf) != "typed meanwhile" {
		t.Fatal("the pass interrupted typing")
	}
	lap.want(
		"  · Alpha",
		"▌ · typed meanwhile",
	)
	// No second pass starts while the first is waiting.
	lap.m.Update(tickMsg{})
	if lap.m.syncHeld == nil {
		t.Fatal("the finished pass was dropped")
	}
	lap.press("esc")
	lap.want(
		"  · Alpha",
		"  · Beta",
		"▌ · typed meanwhile",
	)
}

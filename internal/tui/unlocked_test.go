package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sglavoie/docket/internal/sigil"
)

func TestCompletionSurfacesUnlockedWorkOutsideToday(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Release\n\tBuild\n\tUnrelated\n\tInstall\n\tLater @@+2d\n\tWaiting $waiting")
	h.press("f", `"Install"`, "enter", "3", "L", `"Build"`, "enter")
	h.press("f", `"Build"`, "enter", "2", "t", "f", `"Today"`, "enter", "gg")
	if strings.Contains(h.side(), "Unlocked") {
		t.Fatalf("Unlocked appeared before completion: %s", h.side())
	}

	h.press("x")
	h.wantStatus("Done · Unlocked › Install · gL follows it")
	if h.on() != "Build" || strings.Contains(h.rows(), "Install") || strings.Contains(h.rows(), "Next") {
		t.Fatalf("completion changed Today or its cursor: %s", h.rows())
	}
	if got := h.side(); !strings.Contains(got, "Waiting 1\nUnlocked 1\nProjects") {
		t.Fatalf("sidebar did not place Unlocked after Waiting: %s", got)
	}
	h.press("g", "L")
	if h.on() != "Install" {
		t.Fatalf("gL landed on %q", h.on())
	}
	h.press("ctrl+o", "tab", "j", "j", "enter")
	if h.header() != "Unlocked  · 1 unlocked" || h.on() != "Install" {
		t.Fatalf("sidebar opened %q on %q", h.header(), h.on())
	}

	h.clock = h.clock.AddDate(0, 0, 2)
	h.tick()
	if !strings.Contains(h.rows(), "Later") || strings.Contains(h.rows(), "Waiting") || h.on() != "Install" {
		t.Fatalf("after the deferred task became ready: %q", h.rows())
	}
}

func TestUnlockedBacklinksCanBeAcknowledgedTogether(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Release\n\tBuild\n\tInstall\n\tVerify\n\tCancelled build\n\tSkip install\nOperations\n\tSign off $done\n\tSend report")
	h.press("f", `"Install"`, "enter", "2", "L", `"Build"`, "enter", "t")
	h.press("f", `"Skip install"`, "enter", "L", `"Cancelled build"`, "enter")
	h.press("f", `"Cancelled build"`, "enter", "$", `"canceled"`, "enter")
	if strings.Contains(h.status(), "unlocked") {
		t.Fatalf("canceling a task spoke a completion cue: %s", h.status())
	}
	h.press("f", `"Send report"`, "enter", "L", `"Sign off"`, "enter")
	h.clock = h.clock.AddDate(0, 0, 1)
	h.press("f", `"Build"`, "enter", "x")
	h.wantStatus("Done · 2 tasks unlocked · gL shows them")

	h.press("F", `"unlocked"`, "enter")
	rows := h.rows()
	if !strings.Contains(rows, "Send report") || strings.Contains(rows, "Skip install") ||
		strings.Index(rows, "Install") > strings.Index(rows, "Send report") {
		t.Fatalf("Unlocked membership or order: %s", rows)
	}
	h.press("ctrl+o", "g", "L")
	if rows := h.rows(); !strings.Contains(rows, "Install") || !strings.Contains(rows, "Verify") || strings.Contains(rows, "Send report") {
		t.Fatalf("backlinks for Build: %s", rows)
	}
	h.press(":", `"all"`, "enter", ":", `"ack"`, "enter")
	h.wantStatus("acknowledged 2 rows")
	if !strings.Contains(h.side(), "Unlocked 1") || len(h.m.picked) != 0 {
		t.Fatalf("acknowledgement affected the wrong cues or left a selection: %s", h.side())
	}

	want := []string{"Send report"}
	var got []string
	for _, line := range List(h.m.tree, h.st, "$unlocked", h.now) {
		grammar, _, _ := strings.Cut(line, "\t")
		got = append(got, sigil.Parse(grammar, false, h.m.today()).Text)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("$unlocked = %v, want %v", got, want)
	}
	h.press("f", `"Today"`, "enter")
	if !strings.Contains(h.rows(), "Install") || !strings.Contains(h.header(), "1 ready") {
		t.Fatalf("acknowledgement changed an open Today pick: %s\n%s", h.header(), h.rows())
	}
}

func TestUnlockedAcknowledgementSurvivesRestartAndScopeIsOneCompletion(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Release\n\tBuild\n\tInstall")
	h.press("f", `"Install"`, "enter", "L", `"Build"`, "enter", "f", `"Build"`, "enter", "x")
	h.press("F", `"unlocked"`, "enter", ":", `"ack"`, "enter")
	h.wantStatus("acknowledged 1 row")
	if !strings.Contains(h.rows(), "No unlocked tasks to acknowledge.") || strings.Contains(h.side(), "Unlocked") {
		t.Fatalf("last acknowledgement left an item or sidebar entry: %s\n%s", h.rows(), h.side())
	}

	h = reopen(t, h)
	h.press("F", `"unlocked"`, "enter")
	if !strings.Contains(h.rows(), "No unlocked tasks to acknowledge.") {
		t.Fatalf("cue reappeared on restart: %s", h.rows())
	}
	h.press("u")
	if h.on() != "Install" || !strings.Contains(h.side(), "Unlocked 1") {
		t.Fatalf("undo did not restore cue: %s\n%s", h.rows(), h.side())
	}
	h.press("ctrl+r")
	if strings.Contains(h.side(), "Unlocked") {
		t.Fatalf("redo did not acknowledge cue: %s", h.side())
	}

	h.press("f", `"Build"`, "enter", "x", "x")
	h.wantStatus("Done · Unlocked › Install · gL follows it")
	h.press("F", `"unlocked"`, "enter", "$", `"doing"`, "enter")
	if strings.Contains(h.side(), "Unlocked") || !strings.Contains(h.rows(), "No unlocked tasks to acknowledge.") {
		t.Fatalf("starting the task left its cue in Unlocked: %s\n%s", h.rows(), h.side())
	}
}

func TestUnlockedAcknowledgementsForDifferentCompletionsSyncIndependently(t *testing.T) {
	shared := t.TempDir()
	desk := open(t, filepath.Join(t.TempDir(), "desk.db")).wide()
	lap := open(t, filepath.Join(t.TempDir(), "lap.db")).wide()
	desk.pasteText("Release\n\tBuild\n\tInstall")
	desk.press("f", `"Install"`, "enter", "L", `"Build"`, "enter", "f", `"Build"`, "enter", "x")
	desk.press(":", `"sync `+shared+`"`, "enter")
	lap.press(":", `"sync `+shared+`"`, "enter", "F", `"unlocked"`, "enter")
	if lap.on() != "Install" {
		t.Fatalf("completion did not sync: %s", lap.rows())
	}

	desk.press("x", "x", "F", `"unlocked"`, "enter", ":", `"ack"`, "enter", ":", `"sync"`, "enter")
	// The laptop acknowledges the older completion with a later write.
	// That acknowledgement must not supersede the desktop's newer one.
	lap.clock = lap.clock.Add(2 * time.Minute)
	lap.press(":", `"ack"`, "enter", ":", `"sync"`, "enter")
	desk.press(":", `"sync"`, "enter")
	for _, h := range []*harness{desk, lap} {
		if strings.Contains(h.side(), "Unlocked") || !strings.Contains(h.rows(), "No unlocked tasks to acknowledge.") {
			t.Fatalf("sync resurfaced an acknowledged cue: %s\n%s", h.rows(), h.side())
		}
	}
}

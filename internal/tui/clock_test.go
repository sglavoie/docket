package tui

import (
	"testing"
	"time"
)

func TestTheScreenFollowsTheClockWithoutAKey(t *testing.T) {
	h := two(t)
	h.clock = h.clock.Add(15 * 24 * time.Hour)
	if _, cmd := h.m.Update(tickMsg{}); cmd == nil {
		t.Fatal("the tick does not rearm")
	}
	h.wantSide(
		"Inbox",
		"Today",
		"Waiting 1",
		"Stale 1",
		"▌ Projects",
		"Beta ∅",
		"Alpha @ 15d",
	)
	h.want(
		"▌ · Beta",
		"  ▾ Alpha",
		"    ○ One @Nov 16",
		"    ◔ Two",
	)
}

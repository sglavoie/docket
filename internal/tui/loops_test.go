package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// proposal is an outline where drafting, approval and the budget wait on
// one another across two projects, and sending waits on the loop from
// outside it.
func proposal(t *testing.T) *harness {
	h := start(t).wide()
	h.pasteText("Proposal\n\tDraft proposal\n\tConfirm budget\n\tSend proposal\nFinance\n\tGet approval")
	h.link("Draft proposal", "Get approval")
	h.link("Get approval", "Confirm budget")
	h.link("Send proposal", "Draft proposal")
	return h
}

const proposalLoop = "Dependency loop · Draft proposal → Get approval → Confirm budget → Draft proposal"

func TestALinkThatClosesALoopSaysTheChain(t *testing.T) {
	h := proposal(t)
	if got := h.status(); strings.Contains(got, "Dependency loop") {
		t.Fatalf("a chain is no loop: %q", got)
	}
	h.press("F", `"/loops"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("/loops over a chain = %q", got)
	}
	h.link("Confirm budget", "Draft proposal")
	if got, want := h.status(), "Dependency loop · Confirm budget → Draft proposal → Get approval → Confirm budget"; got != want {
		t.Fatalf("closing link says %q, want %q", got, want)
	}
	// Each member says it again from itself; the task feeding the loop is
	// blocked but not in it.
	h.press("f", `"Draft proposal"`, "enter")
	if got := h.status(); got != proposalLoop {
		t.Fatalf("on a member = %q", got)
	}
	h.press("f", `"Send proposal"`, "enter")
	if got := h.status(); strings.Contains(got, "Dependency loop") {
		t.Fatalf("on a feeder = %q", got)
	}
	if r := h.m.tree.Row(h.id("Send proposal")); !h.m.blocked(r, sigil.FromFields(r.Fields)) {
		t.Fatal("the feeder is no longer blocked")
	}
	h.press("F", `"/loops"`, "enter")
	if got := h.shown(); got != "Draft proposal, Confirm budget, Get approval" {
		t.Fatalf("/loops = %q", got)
	}
}

func TestATwoTaskLoop(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Pair\n\tOne\n\tTwo")
	h.link("One", "Two")
	h.link("Two", "One")
	if got := h.status(); got != "Dependency loop · Two → One → Two" {
		t.Fatalf("status = %q", got)
	}
	h.press("F", `"/loops"`, "enter")
	if got := h.shown(); got != "One, Two" {
		t.Fatalf("/loops = %q", got)
	}
}

func TestANoteLinkMakesNoLoop(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Pair\n\tOne\n\t// A reference")
	h.link("One", "A reference")
	h.link("A reference", "One")
	if got := h.status(); strings.Contains(got, "Dependency loop") {
		t.Fatalf("status = %q", got)
	}
	if len(h.m.looped) != 0 {
		t.Fatalf("looped = %v", h.m.looped)
	}
}

func TestBreakingALoopAndUndoingItMovesCueAndFilterTogether(t *testing.T) {
	h := proposal(t)
	h.link("Confirm budget", "Draft proposal")
	loops := func(want string) {
		t.Helper()
		h.press("F", `"/loops"`, "enter")
		if got := h.shown(); got != want {
			t.Fatalf("/loops = %q, want %q", got, want)
		}
		h.press("f", `"Get approval"`, "enter")
		if got := h.status(); (want != "") != strings.HasPrefix(got, "Dependency loop") {
			t.Fatalf("cue = %q with /loops %q", got, want)
		}
	}
	loops("Draft proposal, Confirm budget, Get approval")
	h.press("f", `"Get approval"`, "enter", "L", "enter") // blank: none
	loops("")
	h.press("u")
	loops("Draft proposal, Confirm budget, Get approval")
	// Finishing a member breaks the loop as well.
	h.press("f", `"Confirm budget"`, "enter", "x")
	loops("")
}

func TestALoopWarningReadsInANarrowTerminal(t *testing.T) {
	h := proposal(t)
	h.link("Confirm budget", "Draft proposal")
	h.m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	h.press("f", `"Draft proposal"`, "enter")
	if got := h.status(); !strings.HasPrefix(got, "Dependency loop · Draft") {
		t.Fatalf("narrow status = %q", got)
	}
}

// Rule 5: a loop through every task of an outline far larger than one
// person's still lets the cursor move onto it within a frame, and the line
// names a few tasks and counts the rest.
func TestALoopOfTenThousandTasksPaintsWithinAFrame(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	m := crowd(t, 10000)
	var ids []string
	for _, p := range m.tree.Children("") {
		for _, id := range m.tree.Children(p) {
			if sigil.FromFields(m.tree.Row(id).Fields).Text != "Storage:" {
				ids = append(ids, id)
			}
		}
	}
	var ops []outline.Op
	for i, id := range ids {
		ops = append(ops, outline.Op{Kind: outline.Set, Row: id, Field: fieldLink, Value: ids[(i+1)%len(ids)]})
	}
	if !m.do(ops...) {
		t.Fatal("linking failed")
	}
	m.scan()
	if len(m.looped) != len(ids) {
		t.Fatalf("looped = %d, want %d", len(m.looped), len(ids))
	}
	frame(m, "f")
	for _, k := range []string{"P", "r", "o", "j", "e", "c", "t", " ", "p", "0", "0", "enter", "j"} {
		frame(m, k)
	}
	if got := m.loopSays(m.current()); !strings.Contains(got, " → … ") || !strings.Contains(got, " more → ") {
		t.Fatalf("long loop says %q", got)
	}
	least := time.Hour
	for range 20 {
		at := time.Now()
		frame(m, "j")
		frame(m, "k")
		least = min(least, time.Since(at)/2)
	}
	if least > frameBudget() {
		t.Errorf("moving onto a loop member took %v", least)
	}
}

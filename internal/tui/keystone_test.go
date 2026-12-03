package tui

import (
	"strings"
	"testing"
)

// link points the row named from at the row named to, as L does.
func (h *harness) link(from, to string) {
	h.t.Helper()
	h.press("f", `"`+from+`"`, "enter", "L", `"`+to+`"`, "enter")
}

// lease is an outline where signing the lease holds up four tasks, two of
// them only through packing, and one of them in another project.
func lease(t *testing.T) *harness {
	h := start(t).wide()
	h.pasteText("Move\n\tSign the lease\n\tPack the kitchen\n\tBook movers\n\tOrder boxes\n\tChoose paint\nBudget\n\tPay the deposit")
	h.link("Pack the kitchen", "Sign the lease")
	h.link("Book movers", "Pack the kitchen")
	h.link("Order boxes", "Sign the lease")
	h.link("Pay the deposit", "Sign the lease")
	return h
}

func TestAKeystoneIsTheReadyTaskMostWorkWaitsBehind(t *testing.T) {
	h := lease(t)
	h.press("F", `"/keystone"`, "enter")
	// Packing has one task behind it, and is blocked besides.
	if got := h.shown(); got != "Sign the lease" {
		t.Fatalf("/keystone = %q", got)
	}
	if got := h.status(); !strings.Contains(got, "keystone: 4 tasks wait behind it, in Move and Budget") {
		t.Fatalf("status = %q", got)
	}
	h.press("esc", "/", `"$keystone"`)
	if got := h.bottom(); !strings.Contains(got, "a keystone: 3 tasks or more wait behind it") {
		t.Fatalf("read back = %q", got)
	}
	h.press("esc")
	if got := List(h.m.tree, h.st, "$keystone", h.now); len(got) != 1 || got[0] != "Sign the lease $open\tMove" {
		t.Fatalf("docket ls = %q", got)
	}
	// Once it is done, packing is ready but frees one task: no keystone.
	h.press("f", `"Sign the lease"`, "enter", "x")
	h.press("F", `"/keystone"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("/keystone after signing = %q", got)
	}
}

func TestAKeystoneNamesNoProjectWhenAllItsWorkIsHome(t *testing.T) {
	h := lease(t)
	h.press("f", `"Pay the deposit"`, "enter", "d", "d")
	h.press("f", `"Sign the lease"`, "enter")
	if got := h.status(); !strings.HasSuffix(got, "keystone: 3 tasks wait behind it") {
		t.Fatalf("status = %q", got)
	}
}

func TestWorkOutOfPlayWaitsBehindNoKeystone(t *testing.T) {
	h := lease(t)
	behind := func(want int) {
		t.Helper()
		if got := h.m.behind(h.id("Sign the lease")); got != want {
			t.Fatalf("behind = %d, want %d", got, want)
		}
	}
	// A parked task waits on nothing, and a parked project's rows are out
	// of every computed list.
	h.press("f", `"Order boxes"`, "enter", "$", `"p"`, "enter")
	behind(3)
	h.press("f", `"Budget"`, "enter", "$", `"p"`, "enter")
	behind(0) // two left behind it is no keystone
	h.press("u")
	behind(3)
	h.press("u")
	behind(4)
	// Nor does a finished one.
	h.press("f", `"Book movers"`, "enter", "x")
	behind(3)
}

func TestALoopOfLinksHasNoKeystone(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Loop\n\tOne\n\tTwo\n\tThree\n\tFour")
	h.link("Two", "One")
	h.link("Three", "Two")
	h.link("Four", "Three")
	if got := h.m.behind(h.id("One")); got != 3 {
		t.Fatalf("a chain's head = %d", got)
	}
	h.link("One", "Four")
	h.press("F", `"/keystone"`, "enter")
	if got := h.shown(); got != "" {
		t.Fatalf("/keystone over a loop = %q", got)
	}
}

func TestKeystonesListMostWorkBehindFirstAndLeadSuggest(t *testing.T) {
	h := lease(t)
	h.pasteText("Garden\n\tBuy seeds\n\tSow beds\n\tWater rows\n\tThin out")
	h.link("Sow beds", "Buy seeds")
	h.link("Water rows", "Buy seeds")
	h.link("Thin out", "Buy seeds")
	h.press("F", `"/keystone"`, "enter")
	if got := h.shown(); got != "Sign the lease, Buy seeds" {
		t.Fatalf("/keystone = %q", got)
	}
	h.press("F", `"/suggest"`, "enter")
	if got := h.shown(); !strings.HasPrefix(got, "Sign the lease, Buy seeds") {
		t.Fatalf("/suggest = %q", got)
	}
}

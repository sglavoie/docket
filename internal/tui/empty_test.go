package tui

import (
	"strings"
	"testing"
)

// An empty Today names the saved /next as well as t, since what could be
// done is where a day's picks come from; without /next saved it names the
// built-in /suggest.
func TestEmptyTodayNamesNext(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tWrite $open")
	h.press("f", `"Today"`, "enter")
	h.want("  Nothing picked for today. t picks a row; /suggest lists what could be.")
	h.press("f", `"Project"`, "enter", "/", `"$next"`, "enter", ":", `"save next"`, "enter", "esc")
	h.press("f", `"Today"`, "enter")
	h.want("  Nothing picked for today. t picks a row; /next lists what can be done.")
}

// The keys an empty pane names are drawn as :help draws keys, so the t
// that starts a clause is not read as a word of it.
func TestEmptyPaneDrawsItsKeys(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Project\n\tWrite $open")
	h.press("f", `"Today"`, "enter")
	key := h.m.colors().accent + sgrBold
	for _, k := range []string{"t", "/suggest"} {
		if !strings.Contains(h.raw(), key+k+sgrReset) {
			t.Fatalf("%s is not drawn as a key", k)
		}
	}
	if strings.Contains(h.raw(), key+"picks") {
		t.Fatal("a word that is not a key is drawn as one")
	}
}

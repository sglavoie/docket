package tui

import (
	"slices"
	"testing"
)

func admin(t *testing.T) *harness {
	h := start(t).wide()
	h.press("o", `"Admin"`, "enter", "tab", `"Renew the passport"`, "enter", `"Call Ana"`, "esc")
	h.press("g", "g", "O", `"Home"`, "esc")
	h.want("▌ · Home", "  ▾ Admin", "    ○ Renew the passport", "    ○ Call Ana")
	return h
}

func TestWordsOfReadsATitleAsItsWords(t *testing.T) {
	for in, want := range map[string][]string{
		"Renew the passports!": {"passport", "renew"},
		"renew passport":       {"passport", "renew"},
		"Fix CSS class, class": {"class", "css", "fix"},
		"bus":                  {"bus"},
		"the of a":             nil,
	} {
		if got := wordsOf(in); !slices.Equal(got, want) {
			t.Errorf("wordsOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestATaskAlreadyWrittenElsewhereIsSaid(t *testing.T) {
	h := admin(t)
	// Typed on a row: the same words, in another order and number.
	h.press("o", "tab", `"Passports: renew"`, "esc")
	h.wantStatus("already in Admin: Renew the passport · f finds it")
	// Kept again with the title unchanged, it says nothing more.
	h.press("A", "esc")
	h.wantStatus("")
	// One word more is still the same work; two more is other work.
	h.press("o", `"Call Ana back"`, "esc")
	h.wantStatus("already in Admin: Call Ana · f finds it")
	h.press("o", `"Call Ana about the taxes"`, "esc")
	h.wantStatus("")
	// One word is never read as part of another title.
	h.press("o", `"Call"`, "esc")
	h.wantStatus("")
	// Captured, it follows where the line went, and counts the others.
	h.press("a", `"call ana"`, "enter")
	h.wantStatus("Inbox ›    added to Inbox · already in Admin: Call Ana, and 1 more · f finds them")
	h.press("esc")
}

func TestOnlyWorkStillToDoHasATwin(t *testing.T) {
	h := admin(t)
	// A note says nothing, and a twin closed is no twin; a parked one is.
	h.press("o", "tab", `"// Renew passport"`, "esc")
	h.wantStatus("")
	h.press("f", `"Renew the"`, "enter", "$", `"done"`, "enter")
	h.press("o", `"Renew passport"`, "esc")
	h.wantStatus("")
	h.press("$", `"parked"`, "enter", "o", `"renew passport"`, "esc")
	h.wantStatus("already in Admin: Renew passport · f finds it")
	// A step that repeats the task it serves is not its twin: only the
	// other Call Ana is named.
	h.press("$", `"open"`, "enter", "o", "tab", `"Call Ana"`, "enter", "tab", `"Call Ana"`, "esc")
	h.wantStatus("already in Admin: Call Ana · f finds it")
	// Nor is a copy: a pasted row was meant to be one.
	h.press("y", "y", "p")
	h.wantStatus("put 1 row")
}

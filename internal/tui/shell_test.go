package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sglavoie/docket/internal/store"
)

// Quitting leaves one line saying what the day finished and what Today
// still holds, and nothing on a day with neither.
func TestFarewell(t *testing.T) {
	h := start(t).wide()
	if got := h.m.Farewell(); got != "" {
		t.Fatalf("an untouched outline says %q", got)
	}
	h.pasteText("Project\n\tWrite $open\n\tRead $open\n\tCall $open")
	h.press("g", "g", "j", "t", "j", "t", "j", "x")
	if got := h.m.Farewell(); got != "1 done today · 2 still in Today" {
		t.Fatalf("farewell = %q", got)
	}
	h.press("k", "x", "k", "x")
	if got := h.m.Farewell(); got != "3 done today" {
		t.Fatalf("farewell with Today closed = %q", got)
	}
	h.press("d", "d")
	if got := h.m.Farewell(); got != "2 done today" {
		t.Fatalf("a deleted row is still counted: %q", got)
	}
}

func TestListAnswersAFilterFromAShell(t *testing.T) {
	h := work(t)
	h.press("a", `"Buy milk #bug"`, "enter", "esc", "t")
	ops := len(h.m.undo)
	for filter, want := range map[string]string{
		"#bug !":             "Fix login ! #bug $open\tAlpha",
		"#bug":               "Buy milk #bug $open\tInbox|Fix cache #bug $open\tBeta|Fix login ! #bug $open\tAlpha|Refactor auth #bug $open\tAlpha",
		"$today":             "Fix cache #bug $open\tBeta",
		">#docs":             "Alpha\t",
		"@ | ( milk -beta )": "Buy milk #bug $open\tInbox|Write docs @2026-11-20 #docs $open\tAlpha",
		"nothing":            "",
	} {
		if got := strings.Join(newModel(h.m.tree, h.st, nil, h.m.now).list(filter), "|"); got != want {
			t.Errorf("ls %q = %q, want %q", filter, got, want)
		}
	}
	// With no filter it is what :export writes.
	want := "Inbox|\tBuy milk #bug|Beta|\tFix cache #bug|Alpha|\tFix login ! #bug|\tWrite docs @2026-11-20 #docs|\tRefactor auth #bug"
	if got := strings.Join(newModel(h.m.tree, h.st, nil, h.m.now).list(" "), "|"); got != want {
		t.Errorf("ls = %q", got)
	}
	h.press("j")
	if len(h.m.undo) != ops {
		t.Fatal("listing changed the outline")
	}
}

func TestCaptureFromOutsideTheApp(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha\n\tTUI:\n\t\tExisting")
	// The command is another process: its own handle on the same database.
	st, err := store.Open(h.path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tree, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	said, err := Capture(tree, st, []string{"Buy milk @fri #home", "", "Polish %tui !", "Stays %nowhere"}, h.now)
	want := []CaptureReceipt{{Title: "Buy milk", Destination: "Inbox"}, {Title: "Polish", Destination: "Alpha › TUI"}, {Title: "Stays %nowhere", Destination: "Inbox"}}
	if err != nil || !slices.Equal(said, want) {
		t.Fatalf("said %q, err %v", said, err)
	}
	// The open window sees the rows at its next key.
	h.press("g", "g")
	h.want("▌ ▾ Alpha", "    ▾ TUI: ───── 0/2", "      ○ Existing", "      ○ Polish !")
	h.press("f", `"inbox"`, "enter")
	h.want("▌ ○ Buy milk @fri #home", "  ○ Stays %nowhere")

	if said, err := Capture(tree, st, []string{"%tui"}, h.now); err == nil || len(said) != 0 {
		t.Fatalf("a line of nothing was added: %q", said)
	}
	// A task already written elsewhere is named with where it lives.
	said, err = Capture(tree, st, []string{"buy the milk"}, h.now)
	want = []CaptureReceipt{{Title: "buy the milk", Destination: "Inbox", Like: "already in Inbox: Buy milk"}}
	if err != nil || !slices.Equal(said, want) {
		t.Fatalf("said %q, err %v", said, err)
	}
}

// A weekday captured from a shell is read on the caller's day, the same day
// the window draws it on: the next Friday, a week out when today is one.
func TestCaptureOnTheDayItNames(t *testing.T) {
	for _, c := range []struct {
		day  time.Time
		want string
	}{
		{time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC), "▌ ○ Buy milk @Nov 27"},   // a Friday
		{time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC), "▌ ○ Buy milk @tomorrow"}, // a Thursday
	} {
		t.Run(c.day.Weekday().String(), func(t *testing.T) {
			h := start(t).wide()
			h.clock = c.day
			if _, err := Capture(h.m.tree, h.st, []string{"Buy milk @fri"}, h.now); err != nil {
				t.Fatal(err)
			}
			h.press("f", `"inbox"`, "enter")
			h.want(c.want)
		})
	}
}

func TestCapturePreviewUsesTheSameRoutingAndDatesAsAdd(t *testing.T) {
	h := start(t).wide()
	h.clock = time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	h.pasteText("Docket\n\tReleases:\n\t\tExisting")
	tree, err := store.ReadOutline(h.path)
	if err != nil {
		t.Fatal(err)
	}
	line := "Send installer %docket %releases %zzzz @fri @@tom"
	want := CapturePreview{Destination: "Docket › Releases", Unmatched: "%zzzz", Due: "Fri, Dec 4", Start: "Tue, Dec 1"}
	if got := PreviewCapture(tree, line, h.now); got != want {
		t.Fatalf("preview = %+v, want %+v", got, want)
	}
	if got := PreviewCapture(nil, `Read \@fri %zzzz`, h.now); got != (CapturePreview{Destination: "Inbox", Unmatched: "%zzzz"}) {
		t.Fatalf("empty outline and literal date = %+v", got)
	}
	if got := List(tree, h.st, "@Dec4", h.now); len(got) != 0 {
		t.Fatalf("preview added a row: %v", got)
	}
	said, err := Capture(tree, h.st, []string{line}, h.now)
	if err != nil || !slices.Equal(said, []CaptureReceipt{{Title: "Send installer %zzzz", Destination: want.Destination}}) {
		t.Fatalf("capture said %q, err %v", said, err)
	}
	got := List(tree, h.st, "@Dec4", h.now)
	if len(got) != 1 || !strings.Contains(got[0], "Send installer %zzzz") || !strings.HasSuffix(got[0], want.Destination) {
		t.Fatalf("capture with the previewed deadline = %q", got)
	}
}

func TestCaptureVocabularyListsWhatTheSigilsTake(t *testing.T) {
	h := start(t).wide()
	h.pasteText("Alpha ~teal\n" +
		"\tCall the bank #money #home ##phone\n" +
		"\tFix the shed #home @2026-12-01 $doing\n" +
		"\tRead it #home #p=1\n" +
		"\tTUI:\n" +
		"\t\tDraw the list #home ##office")
	v := ReadCaptureVocabulary(h.m.tree, h.now)
	if want := []CaptureValue{{"home", 4}, {"money", 1}, {"p=1", 1}}; !slices.Equal(v.Marks["#"], want) {
		t.Errorf("# = %v, want %v", v.Marks["#"], want)
	}
	if want := []CaptureValue{{"office", 1}, {"phone", 1}}; !slices.Equal(v.Marks["##"], want) {
		t.Errorf("## = %v, want %v", v.Marks["##"], want)
	}
	for mark, name := range map[string]string{"$": "waiting", "@": "eow", "@@": "fri", "~": "teal"} {
		if !slices.Contains(v.Marks[mark], CaptureValue{Name: name}) {
			t.Errorf("%s lacks %s: %v", mark, name, v.Marks[mark])
		}
	}
	if v := ReadCaptureVocabulary(nil, start(t).now); len(v.Marks["#"]) != 0 || len(v.Places) != 1 {
		t.Errorf("no outline = %+v", v)
	}
}

// Each place offered carries a word that docket add files a row there by.
func TestCaptureVocabularyNamesTheWordThatRoutes(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []CapturePlace
	}{
		{"a tied heading has none", "Alpha\n\tTUI:\n\tDocs:\nClient Work\n\tTUI:", []CapturePlace{
			{"Inbox", "inbox", ""},
			{"Alpha", "alpha", "alpha"},
			{"Client Work", "client work", "client"},
			{"Alpha › TUI", "alpha › tui", ""},
			{"Alpha › Docs", "alpha › docs", "docs"},
			{"Client Work › TUI", "client work › tui", ""},
		}},
		{"a nested heading's own word first", "Docket:\n\t// planning notes\n\t\tRelease checklists:\nOther\n\tRelease:", []CapturePlace{
			{"Inbox", "inbox", ""},
			{"Docket:", "docket:", "docket:"},
			{"Other", "other", "other"},
			{"Docket › planning notes › Release checklists", "docket › planning notes › release checklists", "checklists"},
			{"Other › Release", "other › release", ""},
		}},
		{"Go's lowercase", "Docket\n\tİşler:\n\tΣΕΙΡΕΣ:", []CapturePlace{
			{"Inbox", "inbox", ""},
			{"Docket", "docket", "docket"},
			{"Docket › İşler", "docket › işler", "işler"},
			{"Docket › ΣΕΙΡΕΣ", "docket › σειρεσ", "σειρεσ"},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := start(t).wide()
			h.pasteText(c.text)
			v := ReadCaptureVocabulary(h.m.tree, h.now)
			if !reflect.DeepEqual(v.Places, c.want) {
				t.Fatalf("places = %+v\nwant %+v", v.Places, c.want)
			}
			for _, p := range v.Places {
				if p.Word == "" {
					continue
				}
				if got := PreviewCapture(h.m.tree, "x %"+p.Word, h.now).Destination; got != p.Label {
					t.Errorf("%%%s files in %s, want %s", p.Word, got, p.Label)
				}
			}
		})
	}
}

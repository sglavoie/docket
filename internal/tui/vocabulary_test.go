package tui

import (
	"reflect"
	"slices"
	"testing"
)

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

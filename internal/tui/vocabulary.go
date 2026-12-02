package tui

import (
	"slices"
	"strings"

	"github.com/sglavoie/docket/internal/outline"
	"github.com/sglavoie/docket/internal/sigil"
)

// CaptureValue is one value a sigil takes, and how many rows carry it where
// rows are counted.
type CaptureValue struct {
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

// CapturePlace is a place a %name can mean, in the order a tie is settled.
type CapturePlace struct {
	Label string `json:"label"`
	// Key is the label as a name is matched against it.
	Key string `json:"key"`
	// Word files a row in exactly this place; empty when none does.
	Word string `json:"word,omitempty"`
}

// CaptureVocabulary is everything quick capture can complete, so that only
// this package knows what the sigils read.
type CaptureVocabulary struct {
	Marks  map[string][]CaptureValue `json:"marks"`
	Places []CapturePlace            `json:"places"`
}

// ReadCaptureVocabulary reads what the capture line completes to.
func ReadCaptureVocabulary(tree *outline.Tree, now func() int64) CaptureVocabulary {
	if tree == nil {
		tree = outline.NewTree(nil)
	}
	m := &Model{tree: tree, now: now}
	m.scan()
	values := func(names []string, count map[string]int) []CaptureValue {
		out := make([]CaptureValue, len(names))
		for i, name := range names {
			out[i] = CaptureValue{name, count[name]}
		}
		return out
	}
	days := values(dateWords, nil)
	return CaptureVocabulary{
		Marks: map[string][]CaptureValue{
			"#":  values(m.tags, m.tagUse),
			"##": values(m.contexts, m.contextUse),
			"$":  values(sigil.StateNames, nil),
			"@":  days,
			"@@": days,
			"~":  values(sigil.ColorNames, nil),
		},
		Places: capturePlaces(m.targets(askMove)),
	}
}

// capturePlaces finds the word that routes to each place, trying a heading's
// own words before the rest of its path. The Inbox is where a line goes
// without one, and a heading tied with another place has none.
func capturePlaces(targets []entry) []CapturePlace {
	found := map[string][]entry{}
	out := make([]CapturePlace, len(targets))
	for i, to := range targets {
		out[i] = CapturePlace{Label: to.label, Key: strings.ToLower(to.label)}
		if to.kind == kindInbox {
			continue
		}
		parts := strings.Split(out[i].Key, " › ")
		slices.Reverse(parts)
		for _, word := range strings.Fields(strings.Join(parts, " ")) {
			hits, ok := found[word]
			if !ok {
				hits = match(word, 2, targets)
				found[word] = hits
			}
			if len(hits) == 0 || hits[0] != to {
				continue
			}
			if to.kind != kindProject && len(hits) > 1 {
				best, _ := rank(to.label, word)
				if next, _ := rank(hits[1].label, word); next == best {
					continue
				}
			}
			out[i].Word = word
			break
		}
	}
	return out
}

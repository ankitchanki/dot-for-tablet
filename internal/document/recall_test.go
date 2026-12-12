package document

import (
	"bytes"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecallCardNotebookRoundTrip(t *testing.T) {
	d := New()
	d.Pages = append(d.Pages, d.Pages[0].Clone())
	card := RecallCard{Prompt: "राष्ट्रीय उद्यान?", Answer: "उत्तर\n🖊️", Source: LinkToPage(d.Pages[1]), X: 100.6, Y: 425.1}
	var h History
	h.Do(d, RecallEdit{Card: card})
	h.Do(d, &MovePage{From: 1, To: 0})

	// A worker snapshot must remain immutable while the slice is edited.
	snap := d.Snapshot()
	h.Do(d, RecallEdit{Card: card, Delete: true})
	if len(d.RecallCards) != 0 || len(snap.RecallCards) != 1 || snap.RecallCards[0] != card || !d.Dirty {
		t.Fatal("card edit affected old snapshot or did not mark dirty")
	}
	if !h.Undo(d) || len(d.RecallCards) != 1 || !h.Redo(d) || len(d.RecallCards) != 0 {
		t.Fatal("card delete was not undoable")
	}
	var b bytes.Buffer
	if err := SaveDott(&b, snap, nil); err != nil {
		t.Fatal(err)
	}
	opened, err := LoadDott(b.Bytes(), filepath.Join(t.TempDir(), "moved.dott"))
	if err != nil || len(opened.RecallCards) != 1 || opened.RecallCards[0] != card {
		t.Fatalf("round trip did not preserve revision card: %v, %v", opened, err)
	}
	if i := LinkedPage(opened.Pages, opened.RecallCards[0].Source); i != 0 {
		t.Fatalf("reordered source resolved to %d", i)
	}
}

func TestRecallRejectsMalformedStudyData(t *testing.T) {
	for _, data := range []string{
		`[{"prompt":"Q","answer":"A","source":"page:x"}`,    // truncated after valid card
		`[{"prompt":"Q","answer":"A","source":"page:x"}][]`, // trailing data
		`[{"prompt":"Q","answer":"A","source":"https://example.com"}]`,
		"[" + strings.Repeat("{},", MaxRecallCards) + "{}]",
	} {
		if cards := decodeRecallCards(strings.NewReader(data)); len(cards) > 0 {
			t.Fatalf("accepted study data %s", data)
		}
	}
	bad := RecallCard{Prompt: "Q", Answer: "A", Source: "page:id", X: float32(math.Inf(1))}
	if bad.Valid() {
		t.Fatal("infinite source coordinates accepted")
	}
}

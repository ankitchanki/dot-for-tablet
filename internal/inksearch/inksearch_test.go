package inksearch

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"dot/internal/document"
	"gioui.org/f32"
)

func ink(points ...f32.Point) *document.Stroke {
	return &document.Stroke{Tool: document.ToolPen, Color: document.Black, Points: points}
}

func TestVectorSelectionPreservesOrderAndInk(t *testing.T) {
	ctx := context.Background()
	r := document.Rect{Min: f32.Pt(8, 10), Max: f32.Pt(60, 35)}
	a, b := ink(f32.Pt(22, 12), f32.Pt(10, 15)), ink(f32.Pt(28, 12), f32.Pt(24, 13))
	h, shape := ink(f32.Pt(15, 20)), ink(f32.Pt(28, 16))
	h.Tool, shape.Shape = document.ToolHighlighter, "Line"
	p := &document.Page{ID: "p", Width: 100, Height: 100, Layers: []*document.Layer{
		{Items: []document.Item{ink(f32.Pt(2, 2)), a, h, shape, b}},
		{Hidden: true, Items: []document.Item{ink(f32.Pt(5, 16), f32.Pt(67, 22))}},
	}}
	s, err := Select(ctx, p, r)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Strokes) != 2 || s.Strokes[0][0] != f32.Pt(14, 2) || s.Strokes[0][1] != f32.Pt(2, 5) || s.Strokes[1][0] != f32.Pt(20, 2) {
		t.Fatalf("unexpected point order or inclusion: %#v", s.Strokes)
	}
	s.Strokes[0][0] = f32.Pt(0, 0)
	if a.Points[0] != f32.Pt(22, 12) || p.Version != 0 {
		t.Fatal("selection modified native ink")
	}
	if _, err := Select(ctx, p, document.Rect{Min: f32.Pt(11, 11), Max: r.Max}); !errors.Is(err, ErrEdge) {
		t.Fatalf("expected clipped stroke rejection: %v", err)
	}
	p.Layers[1].Hidden = false
	if _, err := Select(ctx, p, r); !errors.Is(err, ErrEdge) {
		t.Fatalf("expected crossing segment rejection with endpoints outside: %v", err)
	}
	p.Layers[1].Items = []document.Item{ink(f32.Pt(11, 16))}
	if _, err := Select(ctx, p, r); !errors.Is(err, ErrLayers) {
		t.Fatalf("expected ambiguous layer order: %v", err)
	}
}

func TestReviewedUnicodeIndexAndInvalidation(t *testing.T) {
	ctx := context.Background()
	r := document.Rect{Min: f32.Pt(10, 10), Max: f32.Pt(25, 25)}
	stroke := ink(f32.Pt(15, 15), f32.Pt(20, 20))
	p := &document.Page{ID: "study-1", Width: 100, Height: 100, Layers: []*document.Layer{{Items: []document.Item{stroke}}}}
	s, err := Select(ctx, p, r)
	if err != nil {
		t.Fatal(err)
	}
	original := s.Fingerprint
	var idx Index
	if err := idx.Put(ctx, p, s, EnglishIndia, " — "); !errors.Is(err, ErrText) {
		t.Fatalf("nonsearchable result accepted: %v", err)
	}
	if err := idx.Put(ctx, p, s, Hindi, "क़िला, मध्य प्रदेश।  ＳＴＵＤＹ–Notes"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"क़िला", "मध्य     प्रदेश", "study notes"} {
		found := idx.Search(q)
		if len(found) != 1 || !found[0].Current(ctx, p) || found[0].Region != r || found[0].fingerprint != original {
			t.Fatalf("%q: %+v", q, found)
		}
	}
	if len(idx.Search("किला")) != 0 || len(idx.Search(strings.Repeat("a", maxQuery+1))) != 0 {
		t.Fatal("removed meaningful diacritic, or accepted oversize query")
	}
	p.Layers[0].Items = append(p.Layers[0].Items, ink(f32.Pt(80, 80)))
	hits := idx.Search("मध्य")
	if !hits[0].Current(ctx, p) {
		t.Fatal("unrelated change outside region invalidated match")
	}
	stroke.Points[0].X++
	if hits[0].Current(ctx, p) || !errors.Is(idx.Put(ctx, p, s, Hindi, "पुराना"), ErrChanged) {
		t.Fatal("stale region accepted")
	}
	idx.Clear()
	if len(idx.Search("study")) != 0 {
		t.Fatal("clear left an index entry")
	}
}

func TestBoundedAndCancellable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := document.Rect{Min: f32.Pt(1, 1), Max: f32.Pt(95, 95)}
	p := &document.Page{Width: 100, Height: 100, Layers: []*document.Layer{{Items: []document.Item{ink(f32.Pt(3, 3))}}}}
	if _, err := Select(ctx, p, r); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	h := make([]f32.Point, maxPoints+1)
	for i := range h {
		h[i] = f32.Pt(4, 4)
	}
	p.Layers[0].Items[0] = ink(h...)
	if _, err := Select(context.Background(), p, r); !errors.Is(err, ErrLarge) {
		t.Fatal(err)
	}
	p.Layers[0].Items[0] = ink(f32.Pt(float32(math.NaN()), 10))
	if _, err := Select(context.Background(), p, r); !errors.Is(err, ErrNoInk) {
		t.Fatal(err)
	}
}

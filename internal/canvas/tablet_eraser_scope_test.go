package canvas

import (
	"dot/internal/document"
	"gioui.org/f32"
	"testing"
)

func TestTabletEraserProtectsNonactiveLayers(t *testing.T) {
	d := document.New()
	p := d.Pages[0]
	ink := func() *document.Stroke {
		return &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 40, Y: 70}, {X: 140, Y: 70}}}
	}
	original := ink()
	highlight := ink()
	highlight.Tool = document.ToolHighlighter
	protect := ink()
	protect.Locked = true
	lower := &document.Layer{Name: "Original ink", Items: []document.Item{original}}
	upper := &document.Layer{Name: "Highlights", Active: true, Items: []document.Item{highlight, protect}}
	paper := document.PaperLayer("Grid")
	paper.Items = []document.Item{ink()}
	p.Layers = []*document.Layer{paper, lower, upper}
	c := &Canvas{Doc: d, gPage: p, EraserRadius: 6, EraserMode: EraseStroke, eraseLayerOnly: true, eraseLayer: upper}
	c.eraseAt(f32.Pt(80, 70))
	if len(lower.Items) != 1 || len(upper.Items) != 1 || upper.Items[0] != protect || len(paper.Items) != 1 {
		t.Fatalf("active-layer erase mutated another layer or locked ink")
	}
	c.erased.Revert(d)
	if len(upper.Items) != 2 {
		t.Fatal("undo failed to restore the active highlight")
	}
	c.erased = nil
	c.eraseLayerOnly = false
	c.eraseAt(f32.Pt(80, 70))
	if len(lower.Items) != 0 || len(upper.Items) != 1 || len(paper.Items) != 1 {
		t.Fatal("explicit all-visible erase should still protect locked ink and paper")
	}
}

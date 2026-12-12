package canvas

import (
	"testing"

	"gioui.org/f32"
)

func TestWritingLayerSwitchHideUndoAndInk(t *testing.T) {
	c, frame := addPageCanvas(t)
	p := c.Doc.Pages[0]
	base := p.TopLayer()
	base.Items = nil
	c.SetTool(Pen)
	if CanToggleLayer(p, base) || c.ToggleWritingLayer(base) {
		t.Fatal("last visible layer should not be hideable")
	}

	if !c.AddWritingLayer() || len(p.Layers) != 2 {
		t.Fatal("add layer")
	}
	top := p.SelectedLayer()
	if top == base {
		t.Fatal("new layer not active")
	}
	a, b := f32.Pt(200, 250), f32.Pt(300, 270)
	frame()
	drag(frame, c.toScreen(p, a), c.toScreen(p, b))
	if len(top.Items) != 1 || len(base.Items) != 0 {
		t.Fatal("pen did not use new layer")
	}
	saved := top.Items[0]

	if !c.SelectWritingLayer(base) || p.SelectedLayer() != base || p.TopLayer() != top {
		t.Fatal("selecting lower layer changed z-order or target")
	}
	drag(frame, c.toScreen(p, a.Add(f32.Pt(0, 40))), c.toScreen(p, b.Add(f32.Pt(0, 40))))
	if len(base.Items) != 1 || len(top.Items) != 1 {
		t.Fatal("pen did not use selected lower layer")
	}

	if !c.ToggleWritingLayer(top) || !top.Hidden || c.SelectWritingLayer(top) || c.ToggleWritingLayer(base) {
		t.Fatal("hidden/last-layer input controls not enforced")
	}
	c.selectLasso(p, []f32.Point{a.Add(f32.Pt(20, 4))})
	if c.sel != nil {
		t.Fatal("lasso picked hidden ink")
	}
	c.SetTool(Eraser)
	drag(frame, c.toScreen(p, a), c.toScreen(p, b))
	if len(top.Items) != 1 || top.Items[0] != saved {
		t.Fatal("eraser touched hidden ink")
	}
	if !c.History.Undo(c.Doc) || top.Hidden {
		t.Fatal("visibility undo")
	}
	if !c.History.Redo(c.Doc) || !top.Hidden {
		t.Fatal("visibility redo")
	}
	if !c.ToggleWritingLayer(top) || top.Hidden || p.SelectedLayer() != base {
		t.Fatal("show changed the writing target")
	}
	if !c.ToggleWritingLayer(base) || p.SelectedLayer() != top {
		t.Fatal("hiding active layer did not fall back")
	}
	if !c.History.Undo(c.Doc) || base.Hidden || p.SelectedLayer() != base {
		t.Fatal("undo did not restore active lower layer")
	}
}

func TestWritingLayerRejectsChangesDuringInk(t *testing.T) {
	c, _ := addPageCanvas(t)
	p := c.Doc.Pages[0]
	initial := p.WritingLayer()
	if !c.AddWritingLayer() {
		t.Fatal("add failed")
	}
	c.gesture = gInk
	if c.AddWritingLayer() || c.ToggleWritingLayer(initial) || c.SelectWritingLayer(initial) {
		t.Fatal("changed layer state mid-stroke")
	}
	if len(p.Layers) != 2 {
		t.Fatal("layers changed")
	}
}

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestPageLayerControlsSwitchAndHide(t *testing.T) {
	a := presetApp(t)
	p := a.doc.Pages[0]
	base := p.WritingLayer()
	a.setupList.Axis = layout.Vertical
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(348, 750))}
		a.setupPanel(gtx)
	}
	frame()
	a.pageLayers.add.Click()
	frame()
	frame() // newly added row appears at the next layout
	l := p.SelectedLayer()
	if len(p.Layers) != 2 || l == base || a.pageLayers.layers[l] == nil {
		t.Fatal("new layer row wasn't created or selected")
	}
	a.pageLayers.layers[base].selectLayer.Click()
	frame()
	if p.SelectedLayer() != base {
		t.Fatal("layer row didn't change writing target")
	}
	a.pageLayers.layers[l].visibility.Click()
	frame()
	if !l.Hidden || p.SelectedLayer() != base {
		t.Fatal("eye didn't hide layer or changed writing target")
	}
	a.pageLayers.layers[l].visibility.Click()
	frame()
	if l.Hidden {
		t.Fatal("eye did not restore visibility")
	}
}

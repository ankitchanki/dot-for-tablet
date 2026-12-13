package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/ink"
	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestCanvasPointerCancelDiscardsInkAndShape(t *testing.T) {
	for _, test := range []struct {
		name    string
		tool    Tool
		gesture gesture
	}{
		{"pen", Pen, gInk},
		{"highlighter", Highlighter, gInk},
		{"shape", Shape, gShape},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, frame := addPageCanvas(t)
			c.SetTool(test.tool)
			c.ShapeKind = ink.Rect
			page := c.Doc.Pages[0]
			a, b := c.toScreen(page, f32.Pt(195, 240)), c.toScreen(page, f32.Pt(290, 310))
			before := len(page.TopLayer().Items)
			send := func(k pointer.Kind, pt f32.Point, ts time.Duration) {
				buttons := pointer.ButtonPrimary
				if k == pointer.Release {
					buttons = 0
				}
				frame(pointer.Event{Kind: k, Source: pointer.Mouse, PointerID: 6, Buttons: buttons, PenContact: true, Position: pt, Time: ts})
			}
			send(pointer.Press, a, time.Second)
			send(pointer.Move, b, time.Second+20*time.Millisecond)
			if c.gesture != test.gesture || c.live == nil {
				t.Fatalf("gesture did not start: %v", c.gesture)
			}
			frame(pointer.Event{Kind: pointer.Cancel})
			if got := len(page.TopLayer().Items); got != before || c.History.CanUndo() || c.Doc.Dirty || c.live != nil || c.gesture != gNone {
				t.Fatalf("cancel committed or left live gesture: items=%d state=%v", got, c.gesture)
			}
			send(pointer.Press, a, 2*time.Second)
			send(pointer.Move, b, 2*time.Second+20*time.Millisecond)
			send(pointer.Release, b, 2*time.Second+40*time.Millisecond)
			if got := len(page.TopLayer().Items); got != before+1 || !c.History.CanUndo() {
				t.Fatalf("next release should commit once; got %d items", got)
			}
		})
	}
}

func TestCanvasPointerCancelRestoresErasures(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.SetTool(Eraser)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	s := &document.Stroke{Tool: document.ToolPen, Width: 1, Points: []f32.Point{f32.Pt(180, 240), f32.Pt(235, 240)}}
	layer.Items = []document.Item{s}
	page.Touch()
	frame()
	p := c.toScreen(page, f32.Pt(195, 240))
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 6, Buttons: pointer.ButtonPrimary, Position: p, Time: time.Second})
	if c.gesture != gErase || len(layer.Items) != 0 || len(c.erased) != 1 {
		t.Fatalf("live erase did not remove the test stroke: gesture=%v live=%d", c.gesture, len(c.erased))
	}
	frame(pointer.Event{Kind: pointer.Cancel})
	if len(layer.Items) != 1 || layer.Items[0] != s || c.History.CanUndo() || c.Doc.Dirty || len(c.erased) != 0 {
		t.Fatal("cancel failed to roll back live erase without modifying history")
	}
}

func TestCanvasPointerCancelPreservesSelectionAndDropsConnector(t *testing.T) {
	for _, connector := range []bool{false, true} {
		c, frame := addPageCanvas(t)
		page := c.Doc.Pages[0]
		layer := page.TopLayer()
		box := boxAt(f32.Pt(170, 220), f32.Pt(270, 300))
		layer.Items = []document.Item{box}
		page.Touch()
		c.SetTool(Select)
		c.sel = newSelection(page, []selItem{{layer, box}})
		frame()
		at := c.toScreen(page, f32.Pt(220, 260))
		want := gMove
		if connector {
			handles, ok := c.sproutHandles()
			if !ok {
				t.Fatal("expected an active connector handle")
			}
			at, want = handles[1], gConnect
		}
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 6, Buttons: pointer.ButtonPrimary, Position: at, Time: time.Second})
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 6, Buttons: pointer.ButtonPrimary, Position: at.Add(f32.Pt(25, 80)), Time: time.Second + 20*time.Millisecond})
		if c.gesture != want {
			t.Fatalf("expected live gesture %d, got %d", want, c.gesture)
		}
		frame(pointer.Event{Kind: pointer.Cancel})
		if c.gesture != gNone || c.conn != nil || c.live != nil || c.sel == nil || c.sel.lifted || c.skip[box] ||
			c.sel.move != (f32.Point{}) || len(layer.Items) != 1 || layer.Items[0] != box || c.History.CanUndo() || c.Doc.Dirty {
			t.Fatalf("cancel changed the notebook or left a hidden/preview item (connector=%v)", connector)
		}
	}
}

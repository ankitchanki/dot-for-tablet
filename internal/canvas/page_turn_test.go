//go:build tabletpreview || (android && dottablet)

package canvas

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/document"
)

func pageTurnSetup(t *testing.T) *touchTest {
	tt := newTouchTest(t)
	c := tt.c
	c.Doc.Pages = nil
	for i := 0; i < 4; i++ {
		c.Doc.Pages = append(c.Doc.Pages, &document.Page{Width: 500, Height: 700,
			Background: document.Background{Type: "pdf", PDFPath: "same.pdf", PDFPage: i}})
	}
	c.view = tt.gtx.Constraints.Max
	c.Zoom, c.scale = 1, 2
	c.fingers = nil
	return tt
}

func TestTabletPDFPageTurnDirectionAndTiming(t *testing.T) {
	tt := pageTurnSetup(t)
	c := tt.c
	start := time.Unix(1, 0)
	c.StepPage(1, start, false)
	target := c.panTarget
	if c.pageTurn.start.IsZero() || !c.pageTurn.forward || target <= 0 {
		t.Fatalf("next turn not directed forward: %+v, target=%v", c.pageTurn, target)
	}
	c.now = start.Add(pdfPageTurnDuration / 2)
	c.animate(tt.gtx)
	if c.pan.Y <= 0 || c.pan.Y >= target || c.Zoom != 1 {
		t.Fatalf("missing intermediate turn or changed zoom: pan=%v target=%v zoom=%v", c.pan.Y, target, c.Zoom)
	}
	c.now = start.Add(pdfPageTurnDuration)
	c.animate(tt.gtx)
	if c.pan.Y != target || c.scrolling || !c.pageTurn.start.IsZero() {
		t.Fatal("next finished at wrong offset or still invalidating")
	}
	c.current = 1
	c.StepPage(-1, c.now, false)
	if c.pageTurn.start.IsZero() || c.pageTurn.forward || c.panTarget >= target {
		t.Fatal("previous turn is not directed backwards")
	}
	c.now = c.now.Add(pdfPageTurnDuration / 2)
	c.animate(tt.gtx)
	if c.pan.Y <= c.panTarget || c.pan.Y >= target {
		t.Fatal("previous did not animate back toward its target")
	}
}

func TestTabletPDFPageTurnReducedMotionAndFingerInterruption(t *testing.T) {
	tt := pageTurnSetup(t)
	c := tt.c
	start := time.Unix(2, 0)
	c.StepPage(1, start, true)
	if c.current != 1 || c.pan.Y != c.panTarget || c.scrolling || !c.pageTurn.start.IsZero() {
		t.Fatal("reduced motion animated or did not land immediately")
	}
	c.StepPage(1, start, false)

	// Route a real pointer press through Canvas.handleEvents as Gio does.
	var router input.Router
	event := pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(100, 300), Time: time.Second}
	eventOps := new(op.Ops)
	// Layout registers the input region, but use synthetic solid backgrounds
	// during input routing so this test need not load nonexistent fixtures.
	for _, p := range c.Doc.Pages {
		p.Background.Type = "solid"
	}
	tt.gtx.Ops, tt.gtx.Source, tt.gtx.Now = eventOps, router.Source(), start.Add(40*time.Millisecond)
	c.Layout(tt.gtx)
	router.Frame(eventOps)
	router.Queue(event)
	eventOps.Reset()
	tt.gtx.Now = start.Add(60 * time.Millisecond)
	c.Layout(tt.gtx)
	if c.scrolling || !c.pageTurn.start.IsZero() || c.gesture != gPan {
		t.Fatalf("touch didn't interrupt the turn into a direct pan: turn=%+v gesture=%v", c.pageTurn, c.gesture)
	}
	before := c.pan.Y
	router.Frame(eventOps)
	event.Kind, event.Position, event.Time = pointer.Move, f32.Pt(100, 40), time.Second+100*time.Millisecond
	router.Queue(event)
	eventOps.Reset()
	tt.gtx.Now = tt.gtx.Now.Add(100 * time.Millisecond)
	c.Layout(tt.gtx)
	if c.pan.Y <= before+200 || !c.pageTurn.start.IsZero() {
		t.Fatalf("long swipe got quantized to a page turn: before=%v after=%v", before, c.pan.Y)
	}
}

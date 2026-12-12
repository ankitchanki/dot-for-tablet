//go:build tabletpreview

package ui

import (
	"gioui.org/gpu/headless"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
)

func TestTabletRecallFromSelectionAndBackToSource(t *testing.T) {
	d := document.New()
	d.Pages = append(d.Pages, d.Pages[0].Clone())
	p := d.Pages[0]
	// The same native item imported-PDF highlighting produces. We don't
	// rely on PDFium for a card's handwritten question or answer.
	l := p.TopLayer()
	l.Items = append(l.Items, &document.Stroke{
		Tool: document.ToolHighlighter, Color: document.Black, Width: 12,
		Points: []f32.Point{f32.Pt(230, 550), f32.Pt(380, 550)},
	})
	p.Touch()
	a := newKeyApp(t, d).App
	a.results = make(chan func(), 16)
	a.path = filepath.Join(t.TempDir(), "revision.dott")
	a.winTitle = a.baseName() + " — dot!"
	a.cv.Tool = canvas.Select

	var router input.Router
	var ops op.Ops
	now := time.Now()
	frame := func() {
		a.drainResults()
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		g := layout.Context{Now: now, Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 1000))}
		a.layoutWindow(g)
		router.Frame(&ops)
	}
	capture := func(name string) {
		t.Helper()
		out := os.Getenv("RECALL_QA")
		if out == "" {
			return
		}
		w, err := headless.NewWindow(1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Release()
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		im := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
		if err := w.Screenshot(im); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
	}

	pointerTap := func(x, y float32) {
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			btn := pointer.Buttons(0)
			if kind == pointer.Press {
				btn = pointer.ButtonPrimary
			}
			router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: btn, PointerID: 1, Position: f32.Pt(x, y), Time: time.Duration(now.UnixNano())})
			frame()
		}
		frame()
	}
	frame()
	a.cv.CentreOn(p, f32.Pt(305, 550))
	frame()
	pointerTap(500, 500)
	if !a.hasRecallSource() {
		t.Fatalf("click did not select the highlight (selection=%v)", a.cv.HasSelection())
	}
	var find func([]input.SemanticNode, string) image.Rectangle
	find = func(nodes []input.SemanticNode, label string) image.Rectangle {
		for _, n := range nodes {
			if n.Desc.Label == label {
				return n.Desc.Bounds
			}
			if r := find(n.Children, label); !r.Empty() {
				return r
			}
		}
		return image.Rectangle{}
	}
	r := find(router.AppendSemantics(nil), "Make a revision card")
	if r.Empty() {
		t.Fatal("revision card selection action isn't visually registered")
	}
	pointerTap(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	if a.recall.mode != recallCreate || len(d.RecallCards) != 0 {
		t.Fatalf("selection must open editor without generating a card: %v %v %v %v", r, a.recall.mode, a.hasRecallSource(), len(d.RecallCards))
	}
	a.recall.save.Click()
	frame()
	if a.recall.mode != recallCreate || len(d.RecallCards) != 0 || a.recall.problem == "" {
		t.Fatal("blank card was saved")
	}
	a.recall.prompt.SetText("Which body protects the park?")
	a.recall.answer.SetText("The relevant protected-area authority.")
	frame()
	capture("recall-create")
	a.recall.save.Click()
	frame()
	if a.recall.mode != recallOff || len(d.RecallCards) != 1 || d.RecallCards[0].X != 305 || d.RecallCards[0].Y != 550 {
		t.Fatalf("unexpected card: %+v", d.RecallCards)
	}
	a.cv.ScrollToPage(1)
	for range 48 {
		frame()
	}
	if a.cv.Current() != 1 {
		t.Fatal("expected a different page before source jump")
	}
	a.showMenu = true
	frame()
	a.recall.open.Click()
	frame()
	if a.recall.mode != recallReview || a.recall.revealed {
		t.Fatal("card answer must start hidden")
	}
	capture("recall-hidden")
	a.recall.reveal.Click()
	frame()
	if !a.recall.revealed {
		t.Fatal("answer was not revealed")
	}
	capture("recall-revealed")
	if a.backDestination() != backRecall {
		t.Fatal("Android Back would exit the app from the card")
	}
	before := a.cv.Zoom
	a.recall.source.Click()
	frame()
	frame()
	if a.recall.mode != recallOff || a.cv.Current() != 0 || a.cv.Zoom != before {
		t.Fatal("source did not close review and jump to original page")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(a.saving) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		frame()
	}
	reopened, err := document.OpenFile(a.path)
	if err != nil || len(reopened.RecallCards) != 1 || reopened.RecallCards[0] != d.RecallCards[0] {
		t.Fatalf("local save did not include card: %v, %v", reopened, err)
	}
}

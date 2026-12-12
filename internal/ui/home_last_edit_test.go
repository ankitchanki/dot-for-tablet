//go:build tabletpreview

package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	inp "dot/internal/input"
)

func TestTabletHomeLastEdits(t *testing.T) {
	for _, mode := range []string{"delete final item", "active text"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			a := &App{doc: document.New(), path: filepath.Join(t.TempDir(), "single.dott"), results: make(chan func(), 8)}
			a.cfg.SaveDir = t.TempDir()
			a.th = material.NewTheme()
			a.th.Shaper = canvas.Shaper()
			a.cv = canvas.New(a.doc, &document.History{}, inp.NewProvider(), a.th)
			layer := a.doc.Pages[0].TopLayer()
			want := 0
			if mode == "delete final item" {
				layer.Items = []document.Item{document.NewText(f32.Pt(30, 30), 16, document.Black, "old")}
				a.saveNow(a.path)
				a.cv.History.Do(a.doc, &document.Splice{Page: a.doc.Pages[0], Layer: layer, Old: layer.Items[0]})
			} else {
				a.saveNow(a.path)
				a.cv.SetTool(canvas.Text)
				var r input.Router
				frame := func() {
					var ops op.Ops
					a.cv.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1000, 1600)), Source: r.Source()})
					r.Frame(&ops)
				}
				frame()
				at := f32.Pt(500, 800)
				r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
				frame()
				if !a.cv.Editing() {
					t.Fatal("text editor did not start")
				}
				a.cv.Editor().SetText("last edit")
				want = 1
			}
			a.goHome()
			for !a.home || a.homeUI.sig == 0 {
				select {
				case done := <-a.results:
					done()
				case <-time.After(5 * time.Second):
					t.Fatalf("did not reach Home: %q", a.toast)
				}
			}
			d, err := document.OpenFile(a.path)
			if err != nil {
				t.Fatal(err)
			}
			got := d.Pages[0].TopLayer().Items
			if len(got) != want || a.doc.Dirty || a.cv.Editing() {
				t.Fatalf("saved items=%d want=%d dirty=%t editor open=%t", len(got), want, a.doc.Dirty, a.cv.Editing())
			}
			if want == 1 && got[0].(*document.RawElement).Text() != "last edit" {
				t.Fatal("wrong text")
			}
		})
	}
}

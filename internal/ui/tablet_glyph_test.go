//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/document"
)

// A toolbar and the larger optional PenDock share this asset, while the
// eye button looks it up again every frame. Neither needs a new raster.
func TestTabletGlyphReuse(t *testing.T) {
	var ops op.Ops
	g := C{Ops: &ops}
	frame := func() {
		ops.Reset()
		gPen(g, 50, cText)
		gPen(g, 61, cAccent)
		iconGlyph(icons.ActionVisibility)(g, 50, cText)
	}
	for range 3 {
		frame()
	}
	if n := testing.AllocsPerRun(30, frame); n > 1 {
		t.Errorf("three warm icons allocated %.0f times per frame", n)
	}
}

// Measure the Go side of a tablet redraw, not Android GPU time or FPS.
func BenchmarkTabletNotebookChrome(b *testing.B) {
	for _, name := range []string{"Default", "PenDock", "PenDockAndCorners", "LockedRight"} {
		b.Run(name, func(b *testing.B) {
			a := newKeyApp(b, document.New()).App
			a.cfg.PenDock = name == "PenDock" || name == "PenDockAndCorners"
			a.cfg.KeepButtons = name == "PenDockAndCorners"
			if name == "LockedRight" {
				a.cfg.TabletLayout.Edge = "right"
				a.cfg.TabletLayout.Locked = true
			}
			var ops op.Ops
			var r input.Router
			now := time.Now()
			frame := func() {
				ops.Reset()
				now = now.Add(time.Second / 120)
				g := C{Ops: &ops, Metric: unit.Metric{PxPerDp: 2.5, PxPerSp: 2.5}, Now: now, Source: r.Source(), Constraints: layout.Exact(image.Pt(2400, 1440))}
				drainBlocker(g)
				a.handleClicks(g)
				a.canvasArea(g)
				r.Frame(&ops)
				r.WakeupTime()
			}
			for range 32 {
				frame()
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				frame()
			}
		})
	}
}

//go:build tabletpreview

package canvas

import (
	"image"
	"image/color"
	"runtime"
	"testing"
	"weak"

	"dot/internal/document"
	xdraw "golang.org/x/image/draw"
)

// A flick ended one frame after page 1 left the viewport. There may not
// be another frame until the pending worker returns, so waiting 30 frames
// cannot possibly skip the old request. The other pane still needs page 2.
func TestTabletQueuedPDFAfterFling(t *testing.T) {
	c, right := new(Canvas), new(Canvas)
	defer runtime.KeepAlive(c)
	defer runtime.KeepAlive(right)
	old, other, current := pdfKey{"scan", 1}, pdfKey{"scan", 2}, pdfKey{"scan", 3}
	e := &pdfEntry{pending: 288, lastUsed: sharedFrame.Load()}
	pdfs.Lock()
	defer pdfs.Unlock()
	defer delete(pdfs.shown, weak.Make(c))
	defer delete(pdfs.shown, weak.Make(right))
	pdfs.shown[weak.Make(c)] = map[pdfKey]bool{current: true}
	pdfs.shown[weak.Make(right)] = map[pdfKey]bool{other: true}
	if queuedPDFNeeded(old, e, 288) || queuedPDFNeeded(current, e, 144) {
		t.Fatal("queued off-screen or superseded render survived a flick")
	}
	if !queuedPDFNeeded(current, e, 288) || !queuedPDFNeeded(other, e, 288) {
		t.Fatal("dropped a visible or split-pane render")
	}
}

// Every thin stroke in a scan contributes even at a 4:1 downscale,
// including odd-size PDFium page edges and non-zero source bounds.
func TestTabletPDFPreviewScanLines(t *testing.T) {
	src := image.NewRGBA(image.Rect(3, 7, 12, 15))
	for y := 7; y < 15; y++ {
		src.SetRGBA(3, y, color.RGBA{A: 255})
		src.SetRGBA(11, y, color.RGBA{A: 255, R: 255})
	}
	dst := image.NewRGBA(image.Rect(0, 0, 2, 2))
	shrinkPreview(dst, src)
	for y := range 2 {
		if left, right := dst.RGBAAt(0, y), dst.RGBAAt(1, y); left.A != 64 || right.R != 51 || right.A != 51 {
			t.Fatalf("lost edge line: %v %v", left, right)
		}
	}
}

func BenchmarkTabletPDFStandIn(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 2380, 3368))
	for i := range src.Pix {
		src.Pix[i] = byte(i)
	}
	for _, old := range []bool{true, false} {
		name := "tablet"
		if old {
			name = "full-kernel"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				dst := image.NewRGBA(image.Rect(0, 0, 595, 842))
				if old {
					xdraw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
				} else {
					shrinkPreview(dst, src)
				}
			}
		})
	}
}

func TestTabletPDFCompletionOnlyInvalidatesVisiblePages(t *testing.T) {
	isolatedPDFViews(t)
	c := warmCanvas("scan", 500)
	defer c.DropCaches()
	c.scrolling = true
	first, last := c.Doc.Pages[0], c.Doc.Pages[499]
	for _, j := range []int{0, 499} {
		e := rendered(32, 32, 144, c.shared)
		e.gen = 1
		pdfs.m[pdfKey{"scan", j}] = e
	}
	if !c.syncPDFs([]*document.Page{first}) || first.Version != 1 || last.Version != 0 {
		t.Fatalf("first screen should repaint without touching page 500: got %d / %d", first.Version, last.Version)
	}
	if !c.syncPDFs([]*document.Page{last}) || last.Version != 1 || len(c.pdfSeen) != 1 {
		t.Fatalf("page 500 should refresh when first seen: got version %d and %d tracked keys", last.Version, len(c.pdfSeen))
	}
	if c.syncPDFs([]*document.Page{last}) {
		t.Fatal("unchanged page caused a second repaint")
	}
}

func BenchmarkTabletPDFCompletion(b *testing.B) {
	c := warmCanvas("long-scan-bench", 5000)
	defer c.DropCaches()
	c.scrolling = true
	page := c.Doc.Pages[37]
	key := pdfKey{"long-scan-bench", 37}
	e := rendered(32, 32, 144, c.shared)
	pdfs.Lock()
	pdfs.m[key] = e
	pdfs.Unlock()
	defer func() { pdfs.Lock(); delete(pdfs.m, key); pdfs.Unlock() }()
	visible := []*document.Page{page}
	b.ReportAllocs()
	for b.Loop() {
		e.gen++
		c.syncPDFs(visible)
	}
}

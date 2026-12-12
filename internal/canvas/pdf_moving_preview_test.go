//go:build tabletpreview

package canvas

import (
	"image"
	"os"
	"testing"
	"time"
	"weak"

	"dot/internal/pdf"
)

func TestTabletMissingMovingPagePreviewsThenSharpens(t *testing.T) {
	path := os.Getenv("PDF_WARM_FILE")
	if path == "" {
		t.Skip("set PDF_WARM_FILE to a test PDF")
	}
	page := pdfKey{path, 13} // beyond the opening window
	c := &Canvas{scrolling: true}
	done := make(chan struct{}, 2)
	c.Wake = func() { done <- struct{}{} }
	req := func() {
		pdfs.Lock()
		pdfs.shown[weak.Make(c)] = map[pdfKey]bool{page: true}
		c.wantPDF(page, 2)
		pdfs.Unlock()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("render did not finish")
		}
	}
	t.Cleanup(func() {
		pdfs.Lock()
		delete(pdfs.shown, weak.Make(c))
		delete(pdfs.m, page)
		pdfs.Unlock()
	})
	req()
	pdfs.Lock()
	e := *pdfs.m[page]
	pdfs.Unlock()
	if !e.low || e.pix == nil || e.dpi != 0 || max(e.pix.Rect.Dx(), e.pix.Rect.Dy()) > pdf.PreviewEdge {
		t.Fatalf("not a bounded moving preview: %+v", e)
	}
	c.scrolling = false
	req()
	pdfs.Lock()
	e = *pdfs.m[page]
	pdfs.Unlock()
	if e.low || e.pix == nil || e.dpi != 144 || max(e.pix.Rect.Dx(), e.pix.Rect.Dy()) <= pdf.PreviewEdge {
		t.Fatalf("settled page did not sharpen: %+v", e)
	}
}

func BenchmarkTabletMovingPDFRaster(b *testing.B) {
	path := os.Getenv("PDF_WARM_FILE")
	if path == "" {
		b.Skip("set PDF_WARM_FILE")
	}
	if _, err := pdf.PageSizes(path); err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		raster func() (*image.RGBA, error)
	}{
		{"sharp144", func() (*image.RGBA, error) { return pdf.Render(path, 13, 144) }},
		{"moving512", func() (*image.RGBA, error) { return pdf.PreviewVisible(path, 13) }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var n int
			for b.Loop() {
				img, err := tc.raster()
				if err != nil {
					b.Fatal(err)
				}
				n = len(img.Pix)
			}
			b.ReportMetric(float64(n), "pixel-B")
		})
	}
}

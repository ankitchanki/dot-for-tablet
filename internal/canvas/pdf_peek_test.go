//go:build tabletpreview

package canvas

import (
	"os"
	"testing"
	"time"
	"weak"

	"dot/internal/pdf"
)

func TestTabletPagePeekRendersOnlyCurrentHover(t *testing.T) {
	path := os.Getenv("PDF_WARM_FILE")
	if path == "" {
		t.Skip("set PDF_WARM_FILE to a multipage PDF")
	}
	isolatedPDFViews(t)
	sizes, err := pdf.PageSizes(path)
	if err != nil || len(sizes) < 3 {
		t.Fatalf("fixture needs at least three pages: %v", err)
	}
	c := warmCanvas(path, len(sizes))
	defer c.DropCaches()
	c.shared = sharedFrame.Load()
	wake := make(chan struct{}, 2)
	c.Wake = func() { wake <- struct{}{} }
	// A fast pointer moving across rows must not rasterise the page it
	// already left while another PDF operation held the render lane.
	pdfRender.Lock()
	c.RequestPagePreview(c.Doc.Pages[1])
	c.RequestPagePreview(c.Doc.Pages[2])
	pdfRender.Unlock()
	select {
	case <-wake:
	case <-time.After(15 * time.Second):
		t.Fatal("hover preview did not complete")
	}
	c.RequestPagePreview(nil)
	pdfs.Lock()
	defer pdfs.Unlock()
	key := pdfKey{path, 2}
	e := pdfs.m[key]
	if e == nil || e.pix == nil || !e.low {
		t.Fatalf("didn't cache bounded preview: %+v", e)
	}
	if e.pix.Bounds().Dx() > pdf.PreviewEdge || e.pix.Bounds().Dy() > pdf.PreviewEdge {
		t.Fatalf("oversize preview: %v", e.pix.Bounds())
	}
	if stale := pdfs.m[pdfKey{path, 1}]; stale != nil && stale.pix != nil {
		t.Fatal("queued preview rasterised page after hover left it")
	}
	if _, ok := pdfs.peek[weak.Make(c)]; ok {
		t.Fatal("closed popup kept a hover request alive")
	}
}

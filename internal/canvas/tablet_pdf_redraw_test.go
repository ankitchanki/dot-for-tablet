//go:build tabletpreview

package canvas

import (
	"dot/internal/document"
	"gioui.org/io/input"
	"testing"
	"time"
	"weak"
)

// The PDF worker wakes an otherwise idle canvas once. Its first frame
// still plays the cached blank background; the next must show the image.
func TestTabletPDFCompletionRepaintsOnce(t *testing.T) {
	tt := newTouchTest(t)
	c, gtx := tt.c, tt.gtx
	key := pdfKey{"test-render.pdf", 0}
	p := c.Doc.Pages[0]
	p.Background = document.Background{Type: "pdf", PDFPath: key.path}
	withPDFs(t, map[pdfKey]*pdfEntry{key: {pending: 288}})
	t.Cleanup(func() { pdfs.Lock(); delete(pdfs.shown, weak.Make(c)); pdfs.Unlock() })
	var r input.Router
	gtx.Source = r.Source()
	gtx.Now = time.Now()
	frame := func() bool {
		gtx.Ops.Reset()
		gtx.Now = gtx.Now.Add(16 * time.Millisecond)
		c.Layout(gtx)
		r.Frame(gtx.Ops)
		at, ok := r.WakeupTime()
		return ok && at.IsZero()
	}
	frame()
	if frame() {
		t.Fatal("waiting for PDF should not spin")
	}
	pdfs.Lock()
	e := rendered(4, 4, 288, c.shared)
	e.gen = 1
	pdfs.m[key] = e
	pdfs.Unlock()
	if !frame() {
		t.Fatal("completion did not request a frame to repaint stale PDF")
	}
	if frame() {
		t.Fatal("repaint scheduled another frame")
	}
	if pc := c.caches[p]; pc == nil || pc.bgVer != p.Version {
		t.Fatal("PDF background still stale")
	}
}

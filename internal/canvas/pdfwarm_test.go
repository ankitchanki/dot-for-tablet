//go:build tabletpreview

package canvas

import (
	"os"
	"testing"
	"time"
	"weak"

	"dot/internal/document"
	"dot/internal/pdf"
)

func warmCanvas(path string, n int) *Canvas {
	c := &Canvas{Doc: document.New(), scale: 2}
	c.Doc.Pages = nil
	for i := range n {
		c.Doc.Pages = append(c.Doc.Pages, &document.Page{Width: 595, Height: 842, Background: document.Background{Type: "pdf", PDFPath: path, PDFPage: i}})
	}
	return c
}

// Isolate shared split-view state from other tests, including weak references
// that may not have been collected yet.
func isolatedPDFViews(t *testing.T) {
	t.Helper()
	withPDFs(t, map[pdfKey]*pdfEntry{})
	pdfs.Lock()
	shown := pdfs.shown
	pdfs.shown = map[weak.Pointer[Canvas]]map[pdfKey]bool{}
	pdfs.Unlock()
	t.Cleanup(func() { pdfs.Lock(); pdfs.shown = shown; pdfs.Unlock() })
}

func TestTabletPDFWarmupEligibility(t *testing.T) {
	isolatedPDFViews(t)
	c := warmCanvas("scan", 40)
	defer c.DropCaches()
	k := pdfKey{"scan", 7}
	p := c.Doc.Pages[7]
	pdfs.Lock()
	defer pdfs.Unlock()
	shown := map[pdfKey]bool{k: true}
	pdfs.shown[weak.Make(c)] = shown
	pdfs.m[k] = &pdfEntry{pending: 144}
	c.planPDFWarmup([]*document.Page{p}, shown)
	w := c.pdfWarm
	if w == nil || len(w.keys) != pdfOpenPages || w.keys[0] != k || w.keys[11].page != 18 || w.running || w.ready() {
		t.Fatalf("bad opening range or jumped ahead of first paint: %+v", w)
	}
	pdfs.m[k] = rendered(4, 4, 144, 1)
	if !w.ready() {
		t.Fatal("didn't resume after first paint")
	}
	c.scrolling = true
	c.planPDFWarmup([]*document.Page{p}, shown)
	if w.ready() || w.running {
		t.Fatal("started speculative work during flick")
	}
	c.scrolling = false
	w.busy = false
	right := warmCanvas("other", 5)
	other := pdfKey{"other", 0}
	pdfs.shown[weak.Make(right)] = map[pdfKey]bool{other: true}
	pdfs.m[other] = &pdfEntry{pending: 216}
	if w.ready() {
		t.Fatal("ignored visible split pane render")
	}
	delete(pdfs.shown, weak.Make(right))
	if !w.ready() {
		t.Fatal("didn't resume after other pane closed")
	}
	pdfs.shown[weak.Make(c)] = map[pdfKey]bool{{"scan", 30}: true}
	if w.ready() {
		t.Fatal("opening work followed reader to page 31")
	}
	pdfs.shown[weak.Make(c)] = shown
	c.pdfWarm = nil
	if w.ready() {
		t.Fatal("cancelled warmup restarted after leaving document")
	}
}

func TestTabletPDFWarmupBudgetAndMotion(t *testing.T) {
	isolatedPDFViews(t)
	c := warmCanvas("scan", 13)
	k := pdfKey{"scan", 3}
	pdfs.Lock()
	defer pdfs.Unlock()
	e := rendered(512, 512, 0, 100)
	e.low = true
	pdfs.m[k] = e
	pdfLowBudget = 2 << 20
	if !previewRoom() || needPreview(k) {
		t.Fatal("duplicate preview or wrong room")
	}
	pdfLowBudget--
	if previewRoom() {
		t.Fatal("exceeded preview budget")
	}
	c.scrolling = true
	c.wantPDF(k, 4)
	c.scrolling, c.gesture = false, gPan
	c.wantPDF(k, 4)
	c.gesture, c.zooming = gNone, true
	c.wantPDF(k, 4)
	if e.pending != 0 || !e.low {
		t.Fatal("queued pointless sharp render while moving")
	}
}

func TestTabletPDFWarmupRealFile(t *testing.T) {
	path := os.Getenv("PDF_WARM_FILE")
	if path == "" {
		t.Skip("set PDF_WARM_FILE to a PDF with at least 12 pages")
	}
	isolatedPDFViews(t)
	sizes, err := pdf.PageSizes(path)
	if err != nil || len(sizes) < 12 {
		t.Fatalf("fixture pages=%d err=%v", len(sizes), err)
	}
	c := warmCanvas(path, len(sizes))
	defer c.DropCaches()
	c.shared = sharedFrame.Load()
	wake := make(chan struct{}, 32)
	c.Wake = func() { wake <- struct{}{} }
	start := time.Now()
	c.syncPDFs(c.Doc.Pages[:1])
	select {
	case <-wake:
	case <-time.After(20 * time.Second):
		t.Fatal("first page did not wake")
	}
	first := time.Since(start)
	c.syncPDFs(c.Doc.Pages[:1])
	for {
		pdfs.Lock()
		done := !c.pdfWarm.running
		pdfs.Unlock()
		if done {
			break
		}
		if time.Since(start) > 20*time.Second {
			t.Fatal("warmup timeout")
		}
		time.Sleep(5 * time.Millisecond)
	}
	pdfs.Lock()
	n, bytes := 0, 0
	for k, e := range pdfs.m {
		if k.page == 0 {
			if e.low || e.dpi != 144 || e.pix == nil {
				t.Errorf("visible page not sharp")
			}
			continue
		}
		if k.page >= pdfOpenPages || !e.low || e.pix == nil || e.pending != 0 || e.pix.Bounds().Dx() > 512 || e.pix.Bounds().Dy() > 512 {
			t.Errorf("unexpected preview: %v", k)
			continue
		}
		n++
		bytes += len(e.pix.Pix)
	}
	pdfs.Unlock()
	if n != 11 || bytes > 11<<20 || len(wake) != 0 {
		t.Fatalf("previews=%d bytes=%d extra redraws=%d", n, bytes, len(wake))
	}
	t.Logf("first sharp page %v, through page 12 %v, preview RGBA %d B", first, time.Since(start), bytes)
	c.scrolling = true
	for _, page := range c.Doc.Pages[1:12] {
		c.syncPDFs([]*document.Page{page})
	}
	pdfs.Lock()
	for _, e := range pdfs.m {
		if e.pending != 0 {
			t.Error("queued extra work during flick")
		}
	}
	pdfs.Unlock()
	c.scrolling = false
	c.syncPDFs(c.Doc.Pages[11:12])
	select {
	case <-wake:
	case <-time.After(10 * time.Second):
		t.Fatal("settle did not upgrade page 12")
	}
	pdfs.Lock()
	e := pdfs.m[pdfKey{path, 11}]
	if e.low || e.dpi != 144 || e.pix == nil || e.pending != 0 {
		t.Error("upgrade did not finish")
	}
	pdfs.Unlock()
	c.DropCaches()
	if c.pdfWarm != nil {
		t.Fatal("did not cancel after going Home")
	}
}

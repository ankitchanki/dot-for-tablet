package canvas

import (
	"time"
	"weak"

	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/pdf"
)

// Only the opening window (including the real visible pages), not a new
// window for every scroll. Opening at a bookmark starts there instead.
// Maximum speculative memory is 12 MiB, inside the existing 32 MiB low
// cache. No separate PDFium engine and no GPU upload until actually drawn.
const pdfOpenPages = 12

type pdfWarmup struct {
	owner         weak.Pointer[Canvas]
	keys          []pdfKey // immutable snapshot; workers never touch the document
	next          int
	busy, running bool
}

// Called only on the UI goroutine. Split panes publish their busy state
// under pdfs so the worker never races a touch event on the other side.
func (c *Canvas) pdfMoving() bool {
	return c.scrolling || c.zooming || c.gesture == gPan ||
		(c.fingers != nil && len(c.fingers.order) > 1)
}

// Caller holds pdfs. Wait until the first visible pages have rendered,
// then give the UI a chance to present them before any speculative work.
func (c *Canvas) planPDFWarmup(visible []*document.Page, shown map[pdfKey]bool) {
	if len(shown) == 0 || c.Doc == nil {
		c.pdfWarm = nil
		return
	}
	if c.pdfWarm == nil {
		w := &pdfWarmup{owner: weak.Make(c)}
		c.pdfWarm = w
		for _, p := range visible {
			b := p.Background
			if b.Type != "pdf" || b.PDFPath == "" {
				continue
			}
			i := c.pageIndex(p)
			if i < 0 {
				return
			}
			for _, q := range c.Doc.Pages[i:min(i+pdfOpenPages, len(c.Doc.Pages))] {
				bg := q.Background
				if bg.Type == "pdf" && bg.PDFPath == b.PDFPath {
					w.keys = append(w.keys, pdfKey{bg.PDFPath, bg.PDFPage})
				}
			}
			break
		}
	}
	w := c.pdfWarm
	w.busy = c.pdfMoving() || c.gesture != gNone || c.editing != nil
	if w.running || w.busy || w.next >= len(w.keys) || !w.ready() {
		return
	}
	w.running = true
	time.AfterFunc(40*time.Millisecond, w.run)
}

// Caller holds pdfs. Never start a new speculative page when another
// pane needs the renderer, or the reader has left the opening window.
func (w *pdfWarmup) ready() bool {
	c := w.owner.Value()
	if c == nil || c.pdfWarm != w || w.busy {
		return false
	}
	relevant := false
	for _, k := range w.keys {
		if pdfs.shown[w.owner][k] {
			relevant = true
			break
		}
	}
	if !relevant {
		return false
	}
	for owner, keys := range pdfs.shown {
		pane := owner.Value()
		if pane == nil {
			continue
		}
		if pane.pdfWarm != nil && pane.pdfWarm.busy {
			return false
		}
		for k := range keys {
			if e := pdfs.m[k]; e == nil || e.pending != 0 || e.failed {
				return false
			}
		}
	}
	return true
}

// Caller holds pdfs. Reserve no extra allowance and never evict existing
// stand-ins just to fill the opening window.
func previewRoom() bool {
	budget := pdfLowBudget - pdf.PreviewEdge*pdf.PreviewEdge*4
	for _, e := range pdfs.m {
		if e.low && e.pix != nil {
			budget -= len(e.pix.Pix)
		}
	}
	return budget >= 0
}

func needPreview(key pdfKey) bool {
	e := pdfs.m[key]
	return e == nil || (e.pix == nil && e.pending == 0 && !e.failed)
}

// Run one page at a time and release the render lane between pages.
// In-flight PDFium calls cannot be interrupted safely; a stale result is
// discarded. No frame is requested to draw an off-screen preview.
func (w *pdfWarmup) run() {
	pdfRender.Lock()
	defer pdfRender.Unlock()
	pdfs.Lock()
	defer pdfs.Unlock()
	w.running = false
	if !w.ready() {
		return
	}
	if !previewRoom() {
		// Don't keep scheduling timers against a full cache.
		w.next = len(w.keys)
		return
	}
	for w.next < len(w.keys) && !needPreview(w.keys[w.next]) {
		w.next++
	}
	if w.next >= len(w.keys) {
		return
	}
	key := w.keys[w.next]
	w.next++
	w.running = true
	pdfs.Unlock()
	img, err := pdf.Preview(key.path, key.page)
	if img != nil {
		inkOnClear(img)
	}
	pdfs.Lock()
	w.running = false
	if !w.ready() {
		return
	}
	if !previewRoom() {
		// Don't keep scheduling timers against a full cache.
		w.next = len(w.keys)
		return
	}
	if err == nil && img != nil && needPreview(key) {
		pdfs.m[key] = &pdfEntry{img: paint.NewImageOp(img), pix: img, low: true, gen: 1, lastUsed: sharedFrame.Load()}
	}
	if w.next < len(w.keys) {
		w.running = true
		time.AfterFunc(16*time.Millisecond, w.run)
	}
}

package canvas

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"

	"dot/internal/document"
	"dot/internal/idletrim"
	"dot/internal/pdf"
)

// PDF page backgrounds are rasterised by PDFium off the UI goroutine.
// The resolution follows the zoom in steps, so text stays crisp when you
// zoom in, and only recently visible pages stay sharp in memory; older
// ones keep a small stand-in so they show at once when you come back.

type pdfKey struct {
	path string
	page int
}

type pdfEntry struct {
	img           paint.ImageOp
	pix           *image.RGBA // img's pixels, for shrinking it
	low           bool        // img is a stand-in or preview
	shrinking     bool        // a stand-in is being made from img
	dpi           int         // resolution of img; 0 = none or bounded preview
	pending       int         // resolution being rendered; 0 = idle
	failed        bool
	previewFailed bool
	gen           int // bumps on every finished render
	lastUsed      uint64
}

// pdfs is shared by all windows; each canvas compares generations to know
// which of its pages to refresh.
var pdfs = struct {
	sync.Mutex
	m map[pdfKey]*pdfEntry
	// shown is the pages each canvas last drew. A window draws only when
	// something in it changes, so its pages stay on screen long after they
	// were last used; writing in another window must not push them out.
	// (Weak, so a closed window's canvas can go.)
	shown map[weak.Pointer[Canvas]]map[pdfKey]bool
	peek  map[weak.Pointer[Canvas]]pdfKey
}{m: map[pdfKey]*pdfEntry{}, shown: map[weak.Pointer[Canvas]]map[pdfKey]bool{}, peek: map[weak.Pointer[Canvas]]pdfKey{}}

var dpiSteps = []int{72, 108, 144, 216, 288}

// pdfBudget caps the memory held by rendered pages. A page at 288 dpi is
// about 30 MB, so a page count alone let a zoomed-in notebook hold
// hundreds of MB (plus a GPU copy of each). Pages on screen are always
// kept; the least recently seen ones go first.
var pdfBudget = 64 << 20 // a var so tests can shrink it

// Pages pushed out of pdfBudget keep a copy at pdfLowDPI (about 2 MB for
// an A4 page): soft, but there at once when you scroll back, while the
// sharp render catches up. These stand-ins have their own budget, about
// 15 pages: the ones you're likely to flip back to.
const pdfLowDPI = 72

// Pending-only marker; never stored as a rendered DPI or used by export.
const pdfMovingPreview = 1

var pdfLowBudget = 32 << 20 // a var so tests can shrink it

// pdfStale is how many frames after leaving the screen a page counts as
// scrolled past: its pending render is skipped, and it may be evicted.
const pdfStale = 30

// pdfRender runs one page render at a time, so the newest visible page
// isn't stuck behind renders of pages already scrolled past.
var pdfRender sync.Mutex

// wantPDF asks for page key at a resolution suiting px-per-pt scale.
// The caller holds pdfs until the new visible set has been published.
func (c *Canvas) wantPDF(key pdfKey, scale float32) {
	want := dpiSteps[len(dpiSteps)-1]
	for _, d := range dpiSteps {
		if float32(d) >= scale*72*0.9 {
			want = d
			break
		}
	}
	e := pdfs.m[key]
	if e == nil {
		e = &pdfEntry{}
		pdfs.m[key] = e
	}
	e.lastUsed = c.shared
	// Reuse a ready image while the viewport moves. On a cache miss,
	// request a bounded image, not a sharp texture for a transient page.
	// A settled viewport and export still request the exact sharp DPI.
	if tabletScroll && c.pdfMoving() {
		if e.pix != nil || e.pending != 0 || e.previewFailed {
			return
		}
		want = pdfMovingPreview
	}
	start := !e.failed && e.dpi < want && e.pending < want
	if start {
		e.pending = want
	}
	if start {
		go renderPDF(key, want, c.Wake, false)
	}
}

// RequestPagePreview asks for just the hovered PDF's bounded raster, reusing
// the normal render lane and cache. This does not move the page on screen.
func (c *Canvas) RequestPagePreview(p *document.Page) {
	pdfs.Lock()
	defer pdfs.Unlock()
	owner := weak.Make(c)
	if p == nil || p.Background.Type != "pdf" || p.Background.PDFPath == "" {
		delete(pdfs.peek, owner)
		return
	}
	b := p.Background
	key := pdfKey{b.PDFPath, b.PDFPage}
	if pdfs.peek[owner] != key {
		for k := range pdfs.peek {
			if k.Value() == nil {
				delete(pdfs.peek, k)
			}
		}
		pdfs.peek[owner] = key
	}
	e := pdfs.m[key]
	if e == nil {
		e = &pdfEntry{}
		pdfs.m[key] = e
	}
	e.lastUsed = c.shared
	if e.pix == nil && e.pending == 0 && !e.failed && !e.previewFailed {
		e.pending = pdfMovingPreview
		go renderPDF(key, pdfMovingPreview, c.Wake, false)
	}
}

// A fling can queue several expensive renders, then stop before the frame
// counter expires them. On tablets keep only the latest requested
// resolution of pages still visible in at least one pane. Caller holds pdfs.
func queuedPDFNeeded(key pdfKey, e *pdfEntry, dpi int) bool {
	if e == nil {
		return false
	}
	if !tabletScroll {
		return framesSince(sharedFrame.Load(), e.lastUsed) <= pdfStale
	}
	if e.pending != dpi {
		return false
	}
	for c, shown := range pdfs.shown {
		if shown[key] && c.Value() != nil {
			return true
		}
	}
	if dpi == pdfMovingPreview {
		for c, peek := range pdfs.peek {
			if peek == key && c.Value() != nil {
				return true
			}
		}
	}
	return false
}

// renderPDF renders key at dpi. Unless force is set, it gives up if the
// page has left the screen while the render waited its turn.
func renderPDF(key pdfKey, dpi int, wake func(), force bool) {
	pdfRender.Lock()
	defer pdfRender.Unlock()
	if !force {
		pdfs.Lock()
		e := pdfs.m[key]
		stale := !queuedPDFNeeded(key, e, dpi)
		if stale && e != nil && e.pending == dpi {
			e.pending = 0 // asked for again when it's back on screen
		}
		pdfs.Unlock()
		if stale {
			return
		}
	}
	var img *image.RGBA
	var err error
	lightweight := tabletScroll && !force && dpi == pdfMovingPreview
	if lightweight {
		img, err = pdf.PreviewVisible(key.path, key.page)
	} else {
		img, err = pdf.Render(key.path, key.page, dpi)
	}
	if err == nil {
		inkOnClear(img)
	}
	pdfs.Lock()
	if e := pdfs.m[key]; e != nil {
		if err != nil {
			if lightweight {
				e.previewFailed = true
			} else {
				e.failed = true
			}
		} else if lightweight {
			// Never overwrite a sharper image that arrived meanwhile.
			if e.pix == nil {
				e.img, e.pix, e.dpi = paint.NewImageOp(img), img, 0
				e.low, e.shrinking = true, false
			}
		} else if dpi >= e.dpi || e.low {
			e.img, e.pix, e.dpi = paint.NewImageOp(img), img, dpi
			e.low, e.shrinking = false, false
		}
		if e.pending == dpi {
			e.pending = 0
		}
		e.gen++
	}
	pdfs.Unlock()
	if wake != nil {
		wake()
	}
}

// RenderPDFNow renders synchronously (for PNG export).
func RenderPDFNow(path string, page, dpi int) {
	key := pdfKey{path, page}
	pdfs.Lock()
	e := pdfs.m[key]
	if e == nil {
		e = &pdfEntry{}
		pdfs.m[key] = e
	}
	have := e.dpi
	pdfs.Unlock()
	if have < dpi {
		renderPDF(key, dpi, nil, true)
	}
}

// syncPDFs runs each frame: it requests renders for visible PDF pages,
// refreshes pages whose render finished, and evicts old ones.
// It reports whether any visible page was invalidated after painting.
func (c *Canvas) syncPDFs(visible []*document.Page) (repaint bool) {
	shown := map[pdfKey]bool{}
	pdfs.Lock()
	for _, p := range visible {
		if b := p.Background; b.Type == "pdf" && b.PDFPath != "" {
			key := pdfKey{b.PDFPath, b.PDFPage}
			c.wantPDF(key, c.scale)
			shown[key] = true
		}
	}
	if c.pdfSeen == nil {
		c.pdfSeen = map[pdfKey]int{}
	}
	if len(shown) > 0 {
		pdfs.shown[weak.Make(c)] = shown
	} else {
		delete(pdfs.shown, weak.Make(c))
	}
	if tabletScroll {
		c.planPDFWarmup(visible, shown)
	}
	finished := map[pdfKey]bool{}
	if tabletScroll {
		// Look up only the viewport's generations. An off-screen
		// completion is picked up when its page becomes visible.
		// Neither long PDFs nor unrelated cached documents should
		// add UI work while a finger is moving.
		for k := range c.pdfSeen {
			if !shown[k] {
				delete(c.pdfSeen, k)
			}
		}
		for k := range shown {
			if e := pdfs.m[k]; e != nil && e.gen != c.pdfSeen[k] {
				c.pdfSeen[k] = e.gen
				finished[k] = true
			}
		}
	} else {
		for k, e := range pdfs.m {
			if e.gen != c.pdfSeen[k] {
				c.pdfSeen[k] = e.gen
				finished[k] = true
			}
		}
	}
	jobs, dropped := evictPDFs(c.shared)
	pdfs.Unlock()
	if len(jobs) > 0 {
		go shrinkPDFs(jobs, c.Wake)
	} else if dropped {
		releaseMemory()
	}
	if len(finished) == 0 {
		return
	}
	pages := c.Doc.Pages
	if tabletScroll {
		pages = visible
	}
	for _, p := range pages {
		if b := p.Background; b.Type == "pdf" && finished[pdfKey{b.PDFPath, b.PDFPage}] {
			p.Touch() // re-record with the new image
			repaint = repaint || shown[pdfKey{b.PDFPath, b.PDFPage}]
		}
	}
	return repaint
}

// drawPDFBackground paints the page's PDF (white until it's rendered).
func drawPDFBackground(ops *op.Ops, p *document.Page) {
	b := p.Background
	pdfs.Lock()
	e := pdfs.m[pdfKey{b.PDFPath, b.PDFPage}]
	var img paint.ImageOp
	var failed bool
	if e != nil {
		img, failed = e.img, e.failed
	}
	pdfs.Unlock()
	if failed {
		msg := &document.RawElement{Name: "text"}
		msg.SetAttr("size", "11")
		msg.SetAttr("x", "24")
		msg.SetAttr("y", "24")
		msg.SetAttr("color", document.ColorString(color.NRGBA{0xc0, 0x30, 0x30, 0xff}))
		msg.SetText("PDF not found: " + filepath.Base(b.PDFPath))
		DrawText(ops, msg)
		return
	}
	sz := img.Size()
	if sz.X == 0 {
		return // still rendering
	}
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(p.Width/float32(sz.X), p.Height/float32(sz.Y)))).Push(ops).Pop()
	img.Filter = paint.FilterLinear
	img.Add(ops)
	paint.PaintOp{}.Add(ops)
}

// shrinkJob makes the stand-in for a page pushed out of pdfBudget.
type shrinkJob struct {
	key pdfKey
	src *image.RGBA
	dpi int
	gen int // the entry's gen when queued: a newer render wins
}

// evictPDFs keeps sharp pages within pdfBudget, least recently seen first,
// never touching ones on screen or being rendered. Each pushed-out page
// is queued to shrink to a stand-in, and stand-ins beyond pdfLowBudget are
// dropped. pdfs must be locked. dropped reports whether any memory went.
func evictPDFs(now uint64) (jobs []shrinkJob, dropped bool) {
	bytes := func(e *pdfEntry) int { sz := e.img.Size(); return sz.X * sz.Y * 4 }
	onScreen := map[pdfKey]bool{}
	for c, keys := range pdfs.shown {
		if c.Value() == nil {
			delete(pdfs.shown, c)
			continue
		}
		for k := range keys {
			onScreen[k] = true
		}
	}
	stale := func(k pdfKey, e *pdfEntry) bool {
		return !onScreen[k] && e.pending == 0 && !e.shrinking && framesSince(now, e.lastUsed) > pdfStale
	}
	// Sharp pages: shrink the oldest until they fit.
	total := 0
	for _, e := range pdfs.m {
		if !e.low && !e.shrinking {
			total += bytes(e)
		}
	}
	for total > pdfBudget {
		var old *pdfEntry
		var oldK pdfKey
		for k, e := range pdfs.m {
			if !e.low && e.img.Size().X > 0 && stale(k, e) && (old == nil || e.lastUsed < old.lastUsed) {
				oldK, old = k, e
			}
		}
		if old == nil {
			break
		}
		total -= bytes(old)
		if old.dpi <= pdfLowDPI || old.pix == nil {
			old.low = true // already small enough to be its own stand-in
			continue
		}
		old.shrinking = true
		jobs = append(jobs, shrinkJob{oldK, old.pix, old.dpi, old.gen})
	}
	// Stand-ins: drop the oldest beyond their budget.
	low := 0
	for _, e := range pdfs.m {
		if e.low {
			low += bytes(e)
		}
	}
	for low > pdfLowBudget {
		var old *pdfEntry
		var oldK pdfKey
		for k, e := range pdfs.m {
			if e.low && stale(k, e) && (old == nil || e.lastUsed < old.lastUsed) {
				oldK, old = k, e
			}
		}
		if old == nil {
			break
		}
		low -= bytes(old)
		delete(pdfs.m, oldK)
		dropped = true
	}
	// Entries that never rendered (failed, or skipped as stale) hold no
	// pixels; drop the old ones so the map doesn't grow with every page.
	for k, e := range pdfs.m {
		if e.img.Size().X == 0 && !e.failed && stale(k, e) {
			delete(pdfs.m, k)
		}
	}
	return jobs, dropped
}

// shrinkPDFs turns pushed-out pages into stand-ins, off the UI goroutine,
// then lets the sharp pictures go.
func shrinkPDFs(jobs []shrinkJob, wake func()) {
	for _, j := range jobs {
		b := j.src.Bounds()
		k := float64(pdfLowDPI) / float64(j.dpi)
		dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*k+0.5)), max(1, int(float64(b.Dy())*k+0.5))))
		if tabletScroll {
			shrinkPreview(dst, j.src)
		} else {
			xdraw.BiLinear.Scale(dst, dst.Bounds(), j.src, b, xdraw.Src, nil)
		}
		pdfs.Lock()
		if e := pdfs.m[j.key]; e != nil && e.shrinking && e.gen == j.gen {
			e.img, e.pix, e.dpi = paint.NewImageOp(dst), dst, pdfLowDPI
			e.low, e.shrinking = true, false
			e.gen++ // canvases re-record the page with the stand-in
		}
		pdfs.Unlock()
	}
	releaseMemory()
	if wake != nil {
		wake()
	}
}

// shrinkPreview averages the source pixels covered by each 72-dpi
// stand-in pixel. Unlike a point sampler it cannot skip a thin scan line.
// The full bilinear kernel allocates a 64 MB floating-point scratch image
// for each A4 page at 288 dpi; this needs only the destination. This runs
// only when shrinking an off-screen image, never for a sharp render.
func shrinkPreview(dst, src *image.RGBA) {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := dst.Rect.Dx(), dst.Rect.Dy()
	y0 := 0
	for y := 0; y < dh; y++ {
		y1 := int(int64(y+1) * int64(sh) / int64(dh))
		x0 := 0
		for x := 0; x < dw; x++ {
			x1 := int(int64(x+1) * int64(sw) / int64(dw))
			var r, g, b, a int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i := 0; i+3 < len(row); i += 4 {
					r += int(row[i])
					g += int(row[i+1])
					b += int(row[i+2])
					a += int(row[i+3])
				}
			}
			n := (x1 - x0) * (y1 - y0)
			pixel := dst.Pix[y*dst.Stride+x*4:][:4]
			pixel[0], pixel[1], pixel[2], pixel[3] = byte((r+n/2)/n), byte((g+n/2)/n), byte((b+n/2)/n), byte((a+n/2)/n)
			x0 = x1
		}
		y0 = y1
	}
}

// pdfEvicted reports whether p has a PDF background whose sharp picture
// is no longer cached (gone, or down to its stand-in).
func pdfEvicted(p *document.Page) bool {
	b := p.Background
	if b.Type != "pdf" || b.PDFPath == "" {
		return false
	}
	pdfs.Lock()
	defer pdfs.Unlock()
	e := pdfs.m[pdfKey{b.PDFPath, b.PDFPage}]
	return e == nil || e.img.Size().X == 0 || e.low
}

// releaseMemory hands freed page pictures back to the system once they
// stop coming (or every releaseMax, if they don't). Without it Go keeps the
// freed memory around, and macOS counts it against dot!. It is a full
// garbage collection, so not while scrolling through a PDF.
func releaseMemory() {
	if tabletScroll {
		// The desktop deadline below can fall in the middle of a long
		// flick. Tablets have an app-wide idle watcher and low-memory hook.
		idletrim.Request()
		return
	}
	lastFreed.Store(time.Now().UnixNano())
	if !releasing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		for start := time.Now(); time.Since(start) < releaseMax; {
			time.Sleep(time.Second)
			if time.Since(time.Unix(0, lastFreed.Load())) >= releaseAfter {
				break
			}
		}
		debug.FreeOSMemory()
		releasing.Store(false)
	}()
}

const (
	releaseAfter = 3 * time.Second
	releaseMax   = 15 * time.Second
)

var (
	releasing atomic.Bool
	lastFreed atomic.Int64 // when memory was last let go of, Unix ns
)

// inkOnClear turns a rendered PDF page (opaque, on white) into its ink on
// a clear background: each pixel keeps only how much darker than white it
// is. Over white paper it looks exactly as before; over a highlight the
// printing stays dark, like a highlighter on paper (a multiply blend),
// instead of being washed over. One pass when the page is rendered.
//
// The GPU mixes colours in linear light (the image is sRGB), so the
// split is worked out there: in linear terms the pixel is c = c' + (1-a),
// so a = 1 - min(c) and c' = c - min(c), and c' is stored sRGB-encoded.
// Done on the sRGB numbers instead, greys and the soft edges of letters
// come out paler.
func inkOnClear(img *image.RGBA) {
	srgbTables()
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		r, g, b := px[i], px[i+1], px[i+2]
		if r == g && g == b {
			// Text pages and gray scans are mostly neutral (including
			// the white paper). Preserve exact color without three
			// conversions or any division in the per-pixel loop.
			tone := srgbNeutral[r]
			px[i], px[i+1], px[i+2], px[i+3] = tone[0], tone[0], tone[0], tone[1]
			continue
		}
		m := min(r, g, b) // decoding is monotonic; choose in byte space
		row := &srgbPrintable[m]
		px[i], px[i+1], px[i+2], px[i+3] = row[r], row[g], row[b], srgbNeutral[m][1]
	}
}

func sub0(a, b uint32) uint32 {
	if a < b {
		return 0
	}
	return a - b
}

// linOne is linear 1.0 in srgbTables' fixed point.
const linOne = 1 << 16

var srgbOnce sync.Once
var srgbLin [256]uint32           // sRGB byte -> linear, 0..linOne
var srgbEnc [linOne + 1]uint8     // linear -> sRGB byte
var srgbNeutral [256][2]uint8     // neutral tone and opacity
var srgbPrintable [256][256]uint8 // minimum input, then channel

func srgbTables() (*[256]uint32, *[linOne + 1]uint8) {
	srgbOnce.Do(func() {
		for i := range srgbLin {
			c := float64(i) / 255
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			srgbLin[i] = uint32(math.Round(c * linOne))
		}
		for i := range srgbEnc {
			c := float64(i) / linOne
			if c <= 0.0031308 {
				c *= 12.92
			} else {
				c = 1.055*math.Pow(c, 1/2.4) - 0.055
			}
			srgbEnc[i] = uint8(math.Round(c * 255))
		}
		for i, m := range srgbLin {
			// Round alpha up, letting through no more white than the
			// source had. Identical to the original fixed-point transform.
			a := ((linOne-m)*255 + linOne - 1) / linOne
			w := linOne - a*linOne/255
			for j, v := range srgbLin {
				srgbPrintable[i][j] = srgbEnc[sub0(v, w)]
			}
			srgbNeutral[i] = [2]uint8{srgbPrintable[i][i], uint8(a)}
		}
	})
	return &srgbLin, &srgbEnc
}

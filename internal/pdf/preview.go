package pdf

import (
	"image"
	"image/draw"
	"time"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// PreviewEdge is a pixel limit, not a DPI: even an unusually large sheet
// may use at most 1 MiB of RGBA pixels in the speculative cache.
const PreviewEdge = 512

// Preview copies a bounded, aspect-preserving image out of PDFium.
// Never use a preview for export. Skip rather than queue behind a busy
// engine: interactive rendering, page search and exports take priority.
func Preview(path string, page int) (_ *image.RGBA, err error) {
	if !eng.TryLock() {
		return nil, nil
	}
	defer eng.Unlock()
	if done := profilePDF("pdf.preview"); done != nil {
		defer func() { done(err) }()
	}
	// Warm only a document opened by a real request, never resurrect
	// a closed engine or reread a file on behalf of a cancelled job.
	doc, ok := eng.docs[path]
	if !ok || eng.inst == nil {
		return nil, nil
	}
	return rasterPreview(doc, page)
}

// PreviewVisible bounds a missing image during a fling. Unlike idle warmup
// it may open the document and waits for the one visible-render lane.
func PreviewVisible(path string, page int) (_ *image.RGBA, err error) {
	if done := profilePDF("pdf.preview.visible"); done != nil {
		defer func() { done(err) }()
	}
	eng.Lock()
	defer eng.Unlock()
	_, doc, err := open(path)
	if err != nil {
		return nil, err
	}
	return rasterPreview(doc, page)
}

func rasterPreview(doc references.FPDF_DOCUMENT, page int) (*image.RGBA, error) {
	eng.used = time.Now()
	res, err := eng.inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: page}},
		Width: PreviewEdge, Height: PreviewEdge,
	})
	if err != nil {
		return nil, err
	}
	defer res.CleanupFunc()
	src := res.Result.RenderedImage
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}

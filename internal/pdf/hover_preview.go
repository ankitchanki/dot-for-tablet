package pdf

import (
	"context"
	"errors"
	"image"
	"image/draw"

	"github.com/klippa-app/go-pdfium/requests"
)

// RenderPreview rasterizes just one page at a hard pixel bound, independent
// of the PDF's page units. No page-size scan or page texture cache is used.
func RenderPreview(ctx context.Context, path string, page, width, height int) (*image.RGBA, error) {
	if width < 1 || height < 1 || width > 1400 || height > 1400 || page < 0 {
		return nil, errors.New("invalid PDF preview dimensions")
	}
	eng.Lock()
	defer eng.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inst, err := instance()
	if err != nil {
		return nil, err
	}
	source, file, err := openSource(path, true)
	if err != nil {
		return nil, err
	}
	if file != nil {
		defer file.Close()
	}
	d, err := inst.OpenDocument(source)
	if err != nil {
		return nil, err
	}
	doc := d.Document
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc})
	p := requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: page}}
	res, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{Page: p, Width: width, Height: height})
	if err != nil {
		return nil, err
	}
	defer res.CleanupFunc()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	src := res.Result.RenderedImage
	if src == nil || src.Bounds().Empty() || src.Bounds().Dx() > width || src.Bounds().Dy() > height {
		return nil, errors.New("unexpected PDF preview dimensions")
	}
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}

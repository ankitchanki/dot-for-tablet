package pdf

import (
	"context"
	"errors"
	"image"
	"image/draw"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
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
	return renderInPixels(ctx, inst, doc, page, width, height, nil)
}

// RenderExport rasterizes one page into a bounded, private image. It may
// reuse the open PDF document but never populates the canvas texture cache.
func RenderExport(ctx context.Context, path string, page, width, height int, dst *image.RGBA) (*image.RGBA, error) {
	if width < 1 || height < 1 || width > 4096 || height > 4096 || width*height > 5_000_000 || page < 0 {
		return nil, errors.New("invalid PDF export dimensions")
	}
	eng.Lock()
	defer eng.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inst, doc, err := open(path)
	if err != nil {
		return nil, err
	}
	return renderInPixels(ctx, inst, doc, page, width, height, dst)
}

func renderInPixels(ctx context.Context, inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, page, width, height int, out *image.RGBA) (*image.RGBA, error) {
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
		return nil, errors.New("unexpected PDF raster dimensions")
	}
	bounds := src.Bounds().Sub(src.Bounds().Min)
	if out == nil || out.Bounds() != bounds {
		out = image.NewRGBA(bounds)
	}
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}

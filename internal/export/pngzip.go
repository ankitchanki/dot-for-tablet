package export

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/pdf"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/text"
)

const (
	pngZipScale     = 2
	pngZipMaxEdge   = 4096
	pngZipMaxPixels = 5_000_000
	pngZipMaxPages  = 2000
)

// PNGZip writes one PNG per page in document order, keeping original page
// numbers when an empty unlimited page is omitted. The caller owns w.
func PNGZip(ctx context.Context, w io.Writer, pages []*document.Page, name string) (int, error) {
	r := pngArchiveRenderer{}
	defer r.releaseSurface()
	return writePNGZip(ctx, w, pages, name, func(w io.Writer, p *document.Page) error {
		return r.render(ctx, w, p)
	})
}

func writePNGZip(ctx context.Context, w io.Writer, pages []*document.Page, name string, render func(io.Writer, *document.Page) error) (int, error) {
	if len(pages) > pngZipMaxPages {
		return 0, fmt.Errorf("PNG ZIP supports up to %d pages; use PDF for larger notebooks", pngZipMaxPages)
	}
	name = pngArchiveName(name)
	zw := zip.NewWriter(w)
	digits, count := max(2, len(strconv.Itoa(len(pages)))), 0
	for i, p := range pages {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if p == nil {
			return 0, fmt.Errorf("page %d is missing", i+1)
		}
		if p.Infinite {
			if _, visible := p.ContentBounds(); !visible {
				continue
			}
			p = p.Cropped(36)
		}
		header := &zip.FileHeader{Name: fmt.Sprintf("%s page %0*d.png", name, digits, i+1), Method: zip.Store}
		dst, err := zw.CreateHeader(header)
		if err == nil {
			err = render(dst, p)
		}
		if err != nil {
			return 0, fmt.Errorf("page %d: %w", i+1, err)
		}
		count++
	}
	if count == 0 {
		return 0, errors.New("there are no pages to export")
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	return count, nil
}

func pngArchiveName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if b.Len() >= 100 {
			break
		}
		if r < 32 || strings.ContainsRune("/\\:*?\"<>|", r) {
			r = '_'
		}
		b.WriteRune(r)
	}
	name = strings.Trim(b.String(), " .")
	if name == "" {
		return "Untitled"
	}
	return name
}

func pngArchiveSize(w, h float32) (image.Point, float32, error) {
	wf, hf := float64(w), float64(h)
	if !(wf > 0 && hf > 0) || math.IsInf(wf, 0) || math.IsInf(hf, 0) {
		return image.Point{}, 0, errors.New("invalid page size")
	}
	// Floor the dimensions so the actual pixel area never exceeds the cap.
	factor := min(pngZipScale, pngZipMaxEdge/max(wf, hf), math.Sqrt(pngZipMaxPixels/(wf*hf)))
	size := image.Pt(max(1, int(wf*factor)), max(1, int(hf*factor)))
	return size, float32(factor), nil
}

// Keep the same GPU surface, framebuffer readback and PNG encoder buffers
// across equal-size pages rather than creating a context/allocations per page.
type pngArchiveRenderer struct {
	win    *headless.Window
	img    *image.RGBA
	raster *image.RGBA
	shaper *text.Shaper
	pool   pngArchiveBufferPool
}

type pngArchiveBufferPool struct{ b *png.EncoderBuffer }

func (p *pngArchiveBufferPool) Get() *png.EncoderBuffer {
	b := p.b
	p.b = nil
	return b
}

func (p *pngArchiveBufferPool) Put(b *png.EncoderBuffer) { p.b = b }

func (r *pngArchiveRenderer) releaseSurface() {
	if r.win != nil {
		r.win.Release()
		r.win = nil
	}
	r.img = nil
}

func (r *pngArchiveRenderer) render(ctx context.Context, w io.Writer, p *document.Page) error {
	size, scale, err := pngArchiveSize(p.Width, p.Height)
	if err != nil {
		return err
	}
	var raster *image.RGBA
	b := p.Background
	if b.Type == "pdf" {
		if b.PDFPath == "" {
			return errors.New("the original PDF is missing")
		}
		r.raster, err = pdf.RenderExport(ctx, b.PDFPath, b.PDFPage, size.X, size.Y, r.raster)
		raster = r.raster
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.win == nil || r.win.Size() != size {
		r.releaseSurface()
		r.win, err = headless.NewWindow(size.X, size.Y)
		if err != nil {
			return err
		}
		r.img = image.NewRGBA(image.Rectangle{Max: size})
	}
	if r.shaper == nil {
		r.shaper = canvas.NewShaper()
	}
	var ops op.Ops
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale))).Push(&ops)
	canvas.DrawPagePreviewLOD(&ops, p, r.shaper, 0, raster)
	t.Pop()
	if err := r.win.Frame(&ops); err != nil {
		return err
	}
	if err := r.win.Screenshot(r.img); err != nil {
		return err
	}
	return (&png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: &r.pool}).Encode(w, r.img)
}

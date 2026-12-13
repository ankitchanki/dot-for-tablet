package export

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
)

func TestPNGZipKeepsOrderAndOriginalPageNumbers(t *testing.T) {
	p := document.New().Pages[0]
	p.Width, p.Height = 32, 48
	paper2 := p.Snapshot()
	emptyUnlimited := p.Snapshot()
	emptyUnlimited.Infinite = true
	var b bytes.Buffer
	n, err := writePNGZip(context.Background(), &b, []*document.Page{p, emptyUnlimited, paper2}, "../my/notebook", func(w io.Writer, _ *document.Page) error {
		img := image.NewRGBA(image.Rect(0, 0, 12, 10))
		return png.Encode(w, img)
	})
	if err != nil || n != 2 {
		t.Fatalf("archive = %d, %v", n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Store {
			t.Fatalf("PNG is already compressed: %v", f.Method)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(r)
		r.Close()
		if err != nil || im.Bounds().Size() != image.Pt(12, 10) {
			t.Fatalf("invalid PNG: %v", err)
		}
	}
	if want := []string{"_my_notebook page 01.png", "_my_notebook page 03.png"}; !slices.Equal(names, want) {
		t.Fatalf("entries = %q, want %q", names, want)
	}
}

func TestPNGZipRealPageRendering(t *testing.T) {
	requirePNGZipGPU(t)
	p := document.New().Pages[0]
	p.Width, p.Height = 42, 59
	p.Background.Color = color.NRGBA{R: 80, G: 135, B: 199, A: 255}
	var b bytes.Buffer
	n, err := PNGZip(context.Background(), &b, []*document.Page{p, p.Snapshot()}, "Notes")
	if err != nil || n != 2 {
		t.Fatalf("archive = %d, %v", n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("ZIP entries = %d", len(zr.File))
	}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(r)
		r.Close()
		if err != nil || im.Bounds().Size() != image.Pt(84, 118) {
			t.Fatalf("invalid PNG: %v", err)
		}
		if got := color.NRGBAModel.Convert(im.At(62, 85)); got != p.Background.Color {
			t.Fatalf("page color = %v, want %v", got, p.Background.Color)
		}
	}
}

func TestPNGZipLimitsAndCancellation(t *testing.T) {
	for _, dims := range [][2]float32{{595, 842}, {12000, 10000}, {500000, 0.1}} {
		s, scale, err := pngArchiveSize(dims[0], dims[1])
		if err != nil || s.X < 1 || s.Y < 1 || s.X > pngZipMaxEdge || s.Y > pngZipMaxEdge || s.X*s.Y > pngZipMaxPixels || scale > pngZipScale {
			t.Fatalf("unsafe raster size %v, %g, %v", s, scale, err)
		}
	}
	if _, _, err := pngArchiveSize(float32(math.NaN()), 1); err == nil {
		t.Fatal("NaN size accepted")
	}
	if _, err := PNGZip(context.Background(), io.Discard, make([]*document.Page, pngZipMaxPages+1), "n"); err == nil {
		t.Fatal("too many pages accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PNGZip(ctx, io.Discard, document.New().Pages, "n"); err != context.Canceled {
		t.Fatalf("cancelled export = %v", err)
	}
}

func TestPNGZipRealPDFAndInk(t *testing.T) {
	requirePNGZipGPU(t)
	original := sample()
	p := original.Pages[0]
	blank := p.Snapshot()
	blank.Layers = []*document.Layer{{}}
	original.Pages = append(original.Pages, blank)
	file := filepath.Join(t.TempDir(), "original.pdf")
	var source bytes.Buffer
	if err := PDF(&source, original); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, source.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	imported := document.New().Pages[0]
	imported.Width, imported.Height = p.Width, p.Height
	imported.Background.Type, imported.Background.PDFPath = "pdf", file
	imported.TopLayer().Items = append(imported.TopLayer().Items, &document.Stroke{
		Tool: document.ToolPen, Width: 4, Color: color.NRGBA{R: 255, A: 255},
		Points: []f32.Point{f32.Pt(80, 300), f32.Pt(300, 300)},
	})
	var b bytes.Buffer
	second := imported.Snapshot()
	second.Background.PDFPage = 1
	second.Layers = []*document.Layer{{}}
	if n, err := PNGZip(context.Background(), &b, []*document.Page{imported, second}, "Imported"); err != nil || n != 2 {
		t.Fatalf("PDF PNG archive = %d, %v", n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	in, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(in)
	in.Close()
	if err != nil {
		t.Fatal(err)
	}
	var black, red int
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a > 60000 && r < 18000 && g < 18000 && b < 18000 {
				black++
			}
			if a > 60000 && r > 50000 && g < 12000 && b < 12000 {
				red++
			}
		}
	}
	if black < 100 || red < 100 {
		t.Fatalf("export lost source content (dark=%d) or red ink (red=%d)", black, red)
	}
	in, err = zr.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	blankImage, err := png.Decode(in)
	in.Close()
	if err != nil {
		t.Fatal(err)
	}
	if blankImage.Bounds() != img.Bounds() {
		t.Fatal("same-size PDF pages should produce same-size PNGs")
	}
	var stale int
	for y := 0; y < blankImage.Bounds().Dy(); y++ {
		for x := 0; x < blankImage.Bounds().Dx(); x++ {
			r, g, b, a := blankImage.At(x, y).RGBA()
			if a > 60000 && g < 18000 && b < 18000 && (r < 18000 || r > 50000) {
				stale++
			}
		}
	}
	if stale != 0 {
		t.Fatalf("reused renderer left %d dark or red pixels on next blank PDF page", stale)
	}
}

func requirePNGZipGPU(t *testing.T) {
	t.Helper()
	window, err := headless.NewWindow(16, 16)
	if err != nil {
		t.Skipf("no offscreen GPU: %v", err)
	}
	window.Release()
}

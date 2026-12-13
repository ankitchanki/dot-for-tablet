//go:build tabletpreview

package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"dot/internal/document"
	"dot/internal/pdf"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestHoverPaperA4FootprintAndNativeAspect(t *testing.T) {
	box := image.Pt(320, 430)
	area := fittedHoverPaper(box, f32.Point{X: 210, Y: 297})
	if area.Y != 430 || math.Abs(float64(area.X)/float64(area.Y)-210.0/297) > 0.004 {
		t.Fatalf("portrait A4 fit: %v", area)
	}
	for _, native := range []f32.Point{{X: 800, Y: 430}, {X: 400, Y: 400}, {X: 200, Y: 620}} {
		got := fittedHoverPaper(box, native)
		if got.X > area.X || got.Y > area.Y || math.Abs(float64(got.X)/float64(got.Y)-float64(native.X/native.Y)) > .015 {
			t.Fatalf("%v → %v outside A4 footprint or aspect changed", native, got)
		}
	}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	f, p := hoverSizedCard(gtx, image.Rect(0, 0, 320, 430), f32.Pt(800, 430), 5, 20, 0)
	if f.Dx()-p.Dx() != 10 || f.Dy()-p.Dy() != 30 || f.Empty() {
		t.Fatalf("landscape preview left a letterbox: frame=%v paper=%v", f, p)
	}
}

func TestHoverA4PDFPaperStaysWhiteAndLegibleInDarkMode(t *testing.T) {
	a := newSharedApp(t)
	window := image.Pt(1020, 690)
	w, err := headless.NewWindow(window.X, window.Y)
	if err != nil {
		t.Skipf("no offscreen renderer: %v", err)
	}
	defer w.Release()
	previous := lightTheme
	defer applyTheme(previous, a.th)
	applyTheme(false, a.th)
	path := writeHoverA4Fixture(t)
	raster, err := pdf.RenderPreview(context.Background(), path, 0, 480, 650)
	if err != nil {
		t.Fatal(err)
	}
	imageOp, rs := paint.NewImageOp(raster), raster.Bounds().Size()
	a.doc = document.NewPDFDocument(path, [][2]float32{{595.28, 841.89}})
	page := a.doc.Pages[0]
	a.pagesPopup.panel = image.Rect(815, 90, 998, 428)
	a.pagesPopup.sharp = readerSharpPeek{page: page, version: page.Version, size: rs, image: imageOp, target: sharpHoverSize(image.Pt(284, 402)), started: true}
	a.homeUI.penPreview.at = image.Pt(125, 430)
	a.homeUI.penPreview.sharpImage, a.homeUI.penPreview.sharpSize = imageOp, rs
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(window), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	paint.Fill(&ops, rgb(0x16161a))
	lib := image.Rect(162, 65, 506, 579)
	a.drawHomePenPreview(gtx, &noteInfo{name: "MPPSC Study Sample", path: path, pages: 1}, lib)
	layer := image.Rect(505, 90, 807, 526)
	// Keep the synchronous synthetic raster as the hover's completed job.
	frame, paper := hoverSizedCard(gtx, layer, f32.Pt(595.28, 841.89), 5, 20, 0)
	a.pagesPopup.sharp.target = sharpHoverSize(paper.Size())
	actual := a.drawPagePeek(gtx, layer, 0, true)
	if actual.Size() != frame.Size() || actual.Empty() {
		t.Fatalf("reader card does not hug paper: %v,%v", actual, frame)
	}
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(image.Rectangle{Max: window})
	if err := w.Screenshot(out); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []image.Rectangle{image.Rect(171, 95, 471, 510), actual.Inset(6).Add(image.Pt(0, 15))} {
		white, dark := 0, 0
		for y := sample.Min.Y; y < sample.Max.Y; y++ {
			for x := sample.Min.X; x < sample.Max.X; x++ {
				c := out.RGBAAt(x, y)
				if c.R > 247 && c.G > 247 && c.B > 247 {
					white++
				}
				if c.R < 155 && c.G < 155 && c.B < 155 {
					dark++
				}
			}
		}
		if white < sample.Dx()*sample.Dy()/2 || dark < 80 {
			t.Fatalf("not enough white paper and printed text in %v (%d white, %d dark)", sample, white, dark)
		}
	}
	if output := os.Getenv("HOVER_A4_SNAPSHOT"); output != "" {
		f, err := os.Create(output)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
}

func writeHoverA4Fixture(t *testing.T) string {
	t.Helper()
	var p bytes.Buffer
	p.WriteString("%PDF-1.4\n")
	text := "BT /F1 26 Tf 54 760 Td (MPPSC Study Sample) Tj ET\n"
	for i, line := range []string{"General Studies - Sample extract", "The Satpura range extends across central India.", "The Narmada flows west between major ranges.", "Entrance assessment: key facts and territories.", "Study note: refer to the official syllabus."} {
		text += fmt.Sprintf("BT /F1 16 Tf 54 %d Td (%s) Tj ET\n", 710-34*i, line)
	}
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595.28 841.89] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(text), text)}
	var starts []int
	for i, obj := range objs {
		starts = append(starts, p.Len())
		fmt.Fprintf(&p, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := p.Len()
	fmt.Fprintf(&p, "xref\n0 %d\n0000000000 65535 f \n", len(starts)+1)
	for _, pos := range starts {
		fmt.Fprintf(&p, "%010d 00000 n \n", pos)
	}
	fmt.Fprintf(&p, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(starts)+1, xref)
	name := filepath.Join(t.TempDir(), "hover.pdf")
	if err := os.WriteFile(name, p.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

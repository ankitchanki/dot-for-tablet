package pdf

import (
	"image/color"
	"math"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// Sticky is a proper PDF Text annotation, not flattened note text. Box is
// a rectangle in notebook points, with the top-left as its origin.
type Sticky struct {
	Box   [4]float32
	Body  string
	Color color.NRGBA
}

func stampSticky(inst pdfium.Pdfium, page requests.Page, width, height float32, n Sticky) error {
	// Let the source page account for its crop box and intrinsic rotation.
	// Quarter-point quantisation is well below the marker's footprint.
	const scale = 4
	toPage := func(x, y float32) (float32, float32, error) {
		p, e := inst.FPDF_DeviceToPage(&requests.FPDF_DeviceToPage{
			Page: page, SizeX: max(1, int(math.Round(float64(width)*scale))), SizeY: max(1, int(math.Round(float64(height)*scale))),
			DeviceX: int(math.Round(float64(x) * scale)), DeviceY: int(math.Round(float64(y) * scale)),
		})
		if e != nil {
			return 0, 0, e
		}
		return float32(p.PageX), float32(p.PageY), nil
	}
	x0, y0, e := toPage(n.Box[0], n.Box[1])
	if e != nil {
		return e
	}
	x1, y1, e := toPage(n.Box[2], n.Box[3])
	if e != nil {
		return e
	}
	annot, e := inst.FPDFPage_CreateAnnot(&requests.FPDFPage_CreateAnnot{Page: page, Subtype: enums.FPDF_ANNOT_SUBTYPE_TEXT})
	if e != nil {
		return e
	}
	ref := annot.Annotation
	defer inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: ref})
	rect := structs.FPDF_FS_RECTF{Left: min(x0, x1), Top: max(y0, y1), Right: max(x0, x1), Bottom: min(y0, y1)}
	if _, e := inst.FPDFAnnot_SetRect(&requests.FPDFAnnot_SetRect{Annotation: ref, Rect: rect}); e != nil {
		return e
	}
	if _, e := inst.FPDFAnnot_SetStringValue(&requests.FPDFAnnot_SetStringValue{Annotation: ref, Key: "Contents", Value: n.Body}); e != nil {
		return e
	}
	c := n.Color
	_, e = inst.FPDFAnnot_SetColor(&requests.FPDFAnnot_SetColor{Annotation: ref, ColorType: enums.FPDFANNOT_COLORTYPE_Color, R: uint(c.R), G: uint(c.G), B: uint(c.B), A: uint(c.A)})
	return e
}

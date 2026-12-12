package pdf

import (
	"bytes"
	"image/color"
	"os"
	"testing"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

func TestMergePDFStickyUnicodeAnnotation(t *testing.T) {
	path := tinyPDF(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const text = "मध्य प्रदेश — année & 🌧️"
	note := Sticky{Box: [4]float32{50, 30, 70, 50}, Body: text, Color: color.NRGBA{240, 100, 70, 255}}
	var out bytes.Buffer
	if err := Merge(&out, raw, []Source{{Path: path}}, []Overlay{{Stickies: []Sticky{note}}}); err != nil {
		t.Fatal(err)
	}
	eng.Lock()
	defer eng.Unlock()
	inst, err := instance()
	if err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	doc, err := inst.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	page, err := inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc.Document, Index: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: page.Page})
	ref := requests.Page{ByReference: &page.Page}
	count, err := inst.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: ref})
	if err != nil || count.Count != 1 {
		t.Fatalf("expected exactly one sticky annotation: %+v %v", count, err)
	}
	annot, err := inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: ref, Index: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: annot.Annotation})
	kind, err := inst.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: annot.Annotation})
	if err != nil || kind.Subtype != enums.FPDF_ANNOT_SUBTYPE_TEXT {
		t.Fatalf("expected standard PDF Text annotation: %+v %v", kind, err)
	}
	got, err := inst.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: annot.Annotation, Key: "Contents"})
	if err != nil || got.Value != text {
		t.Fatalf("Unicode body lost: %+v %v", got, err)
	}
	col, err := inst.FPDFAnnot_GetColor(&requests.FPDFAnnot_GetColor{Annotation: annot.Annotation, ColorType: enums.FPDFANNOT_COLORTYPE_Color})
	if err != nil || col.R != uint(note.Color.R) || col.G != uint(note.Color.G) || col.B != uint(note.Color.B) {
		t.Fatalf("sticky annotation color was not retained: %+v %v", col, err)
	}
	rect, err := inst.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: annot.Annotation})
	if err != nil || rect.Rect.Left != 50 || rect.Rect.Top != 170 || rect.Rect.Right != 70 || rect.Rect.Bottom != 150 {
		t.Fatalf("unexpected page rectangle: %+v %v", rect, err)
	}
}

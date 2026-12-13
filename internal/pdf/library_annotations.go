package pdf

import (
	"context"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// LibraryAnnotationStatus detects stored markup objects, not baked pixels or
// flattened vector content. A file is never certified plain from a partial scan.
func LibraryAnnotationStatus(ctx context.Context, path string, limit int) (marked, complete bool, pages int) {
	if limit <= 0 || ctx.Err() != nil {
		return
	}
	eng.Lock()
	defer eng.Unlock()
	inst, err := instance()
	if err != nil {
		return
	}
	request, file, err := openSource(path, true)
	if err != nil {
		return
	}
	if file != nil {
		defer file.Close()
	}
	doc, err := inst.OpenDocument(request)
	if err != nil {
		return
	}
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	count, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil || count.PageCount <= 0 {
		return
	}
	complete = count.PageCount <= limit
	for i := 0; i < min(count.PageCount, limit); i++ {
		if ctx.Err() != nil {
			return false, false, pages
		}
		has, checked := libraryPageAnnotations(inst, doc.Document, i)
		pages++
		complete = complete && checked
		if has {
			return true, true, pages
		}
	}
	return
}

func libraryPageAnnotations(inst pdfium.Pdfium, ref references.FPDF_DOCUMENT, i int) (marked, complete bool) {
	p, err := inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: ref, Index: i})
	if err != nil {
		return false, false
	}
	defer inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: p.Page})
	page := requests.Page{ByReference: &p.Page}
	count, err := inst.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil || count.Count < 0 {
		return false, false
	}
	complete = count.Count <= 200
	for n := 0; n < min(count.Count, 200); n++ {
		a, err := inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: n})
		if err != nil {
			complete = false
			continue
		}
		kind, err := inst.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: a.Annotation})
		inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: a.Annotation})
		if err != nil {
			complete = false
			continue
		}
		switch kind.Subtype {
		case enums.FPDF_ANNOT_SUBTYPE_TEXT, enums.FPDF_ANNOT_SUBTYPE_FREETEXT, enums.FPDF_ANNOT_SUBTYPE_LINE,
			enums.FPDF_ANNOT_SUBTYPE_SQUARE, enums.FPDF_ANNOT_SUBTYPE_CIRCLE, enums.FPDF_ANNOT_SUBTYPE_POLYGON,
			enums.FPDF_ANNOT_SUBTYPE_POLYLINE, enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT, enums.FPDF_ANNOT_SUBTYPE_UNDERLINE,
			enums.FPDF_ANNOT_SUBTYPE_SQUIGGLY, enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT, enums.FPDF_ANNOT_SUBTYPE_STAMP,
			enums.FPDF_ANNOT_SUBTYPE_CARET, enums.FPDF_ANNOT_SUBTYPE_INK, enums.FPDF_ANNOT_SUBTYPE_REDACT:
			return true, true
		case enums.FPDF_ANNOT_SUBTYPE_UNKNOWN:
			complete = false
		}
	}
	return false, complete
}

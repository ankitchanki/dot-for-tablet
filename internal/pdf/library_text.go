package pdf

import (
	"context"
	"strings"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// VisitLibraryText reads bounded early pages without a resident render
// cache entry. It does not invoke OCR.
func VisitLibraryText(ctx context.Context, path string, limit int, visit func(page int, text string) bool) (pages int, limited bool, err error) {
	if limit <= 0 || ctx.Err() != nil {
		return 0, true, ctx.Err()
	}
	eng.Lock()
	defer eng.Unlock()
	inst, err := instance()
	if err != nil {
		return 0, false, err
	}
	src, file, err := openSource(path, true)
	if err != nil {
		return 0, false, err
	}
	if file != nil {
		defer file.Close()
	}
	d, err := inst.OpenDocument(src)
	if err != nil {
		return 0, false, err
	}
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.Document})
	n, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil {
		return 0, false, err
	}
	limited = n.PageCount > limit
	for i := 0; i < min(n.PageCount, limit); i++ {
		if ctx.Err() != nil {
			return pages, true, ctx.Err()
		}
		text, cut := readLibraryPage(inst, d.Document, i)
		limited = limited || cut
		pages++
		if !visit(i, text) {
			break
		}
	}
	return pages, limited, nil
}

func readLibraryPage(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, i int) (string, bool) {
	p, err := inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc, Index: i})
	if err != nil {
		return "", true
	}
	defer inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: p.Page})
	t, err := inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByReference: &p.Page}})
	if err != nil {
		return "", true
	}
	defer inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage})
	n, err := inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: t.TextPage})
	if err != nil {
		return "", true
	}
	if n.Count < 1 {
		return "", false
	}
	const maxPageChars = 24000
	r, err := inst.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: t.TextPage, StartIndex: 0, Count: min(n.Count, maxPageChars)})
	if err != nil {
		return "", true
	}
	return strings.TrimRight(r.Text, "\x00"), n.Count > maxPageChars
}

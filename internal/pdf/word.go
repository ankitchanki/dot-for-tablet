package pdf

import (
	"math"
	"unicode"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// WordAt returns the selectable word hit in displayed, top-left page
// coordinates. It does not infer text from photos, blank space, or scans.
func WordAt(path string, page int, x, y float32) (string, Box, error) {
	eng.Lock()
	defer eng.Unlock()
	var word string
	var box Box
	err := withText(path, page, func(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, p references.FPDF_PAGE, text references.FPDF_TEXTPAGE) error {
		s, err := inst.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{Document: doc, Index: page})
		if err != nil {
			return err
		}
		const precision = 16
		w, h := int(math.Round(float64(s.Size.Width)*precision)), int(math.Round(float64(s.Size.Height)*precision))
		device := requests.Page{ByReference: &p}
		pos, err := inst.FPDF_DeviceToPage(&requests.FPDF_DeviceToPage{Page: device, SizeX: w, SizeY: h, DeviceX: int(math.Round(float64(x) * precision)), DeviceY: int(math.Round(float64(y) * precision))})
		if err != nil {
			return err
		}
		hit, err := inst.FPDFText_GetCharIndexAtPos(&requests.FPDFText_GetCharIndexAtPos{TextPage: text, X: pos.PageX, Y: pos.PageY})
		if err != nil || hit.CharIndex < 0 {
			return err
		}
		n, err := inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: text})
		if err != nil || hit.CharIndex >= n.Count {
			return err
		}
		char := func(index int) rune {
			u, err := inst.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: text, Index: index})
			if err != nil {
				return 0
			}
			return rune(u.Unicode)
		}
		part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
		mid := char(hit.CharIndex)
		if !part(mid) {
			return nil
		}
		// Bound a pathological PDF with a long non-breaking sequence.
		const limit = 128
		left, right := make([]rune, 0, 12), make([]rune, 0, 12)
		for i := hit.CharIndex - 1; i >= 0 && len(left) < limit; i-- {
			r := char(i)
			if !part(r) {
				break
			}
			left = append(left, r)
		}
		for i := hit.CharIndex + 1; i < n.Count && len(right) < limit; i++ {
			r := char(i)
			if !part(r) {
				break
			}
			right = append(right, r)
		}
		if len(left)+len(right)+1 > limit {
			return nil
		}
		runes := make([]rune, 0, len(left)+len(right)+1)
		for i := len(left) - 1; i >= 0; i-- {
			runes = append(runes, left[i])
		}
		runes = append(append(runes, mid), right...)
		r, err := inst.FPDFText_CountRects(&requests.FPDFText_CountRects{TextPage: text, StartIndex: hit.CharIndex - len(left), Count: len(runes)})
		if err != nil || r.Count != 1 {
			return err
		}
		b, err := inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: text, Index: 0})
		if err != nil {
			return err
		}
		tl, err := inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{Page: device, SizeX: w, SizeY: h, PageX: b.Left, PageY: b.Top})
		if err != nil {
			return err
		}
		br, err := inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{Page: device, SizeX: w, SizeY: h, PageX: b.Right, PageY: b.Bottom})
		if err != nil {
			return err
		}
		box = Box{float32(min(tl.DeviceX, br.DeviceX)) / precision, float32(min(tl.DeviceY, br.DeviceY)) / precision, float32(max(tl.DeviceX, br.DeviceX)) / precision, float32(max(tl.DeviceY, br.DeviceY)) / precision}
		word = string(runes)
		return nil
	})
	return word, box, err
}

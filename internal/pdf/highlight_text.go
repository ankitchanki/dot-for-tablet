package pdf

import (
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// HighlightLineAt reads the PDF text layer inside a single marked band
// specified in fractions of the displayed page. Empty means no reliable
// single line in that region: it does not run OCR or interpret handwriting.
func HighlightLineAt(path string, page int, region Box) (string, error) {
	for _, n := range region {
		if n < 0 || n > 1 || math.IsNaN(float64(n)) {
			return "", nil
		}
	}
	if region[0] >= region[2] || region[1] >= region[3] {
		return "", nil
	}
	eng.Lock()
	defer eng.Unlock()
	var result string
	err := withText(path, page, func(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, p references.FPDF_PAGE, text references.FPDF_TEXTPAGE) error {
		s, err := inst.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{Document: doc, Index: page})
		if err != nil {
			return err
		}
		const k = 16
		w, h := int(math.Round(float64(s.Size.Width)*k)), int(math.Round(float64(s.Size.Height)*k))
		if w <= 0 || h <= 0 {
			return nil
		}
		point := func(x, y float32) *requests.FPDF_DeviceToPage {
			device := requests.Page{ByReference: &p}
			return &requests.FPDF_DeviceToPage{
				Page: device, SizeX: w, SizeY: h,
				DeviceX: int(math.Round(float64(x) * float64(w))),
				DeviceY: int(math.Round(float64(y) * float64(h))),
			}
		}
		left := point(region[0], region[1])
		right := point(region[2], region[3])
		tl, err := inst.FPDF_DeviceToPage(left)
		if err != nil {
			return err
		}
		br, err := inst.FPDF_DeviceToPage(right)
		if err != nil {
			return err
		}
		b, err := inst.FPDFText_GetBoundedText(&requests.FPDFText_GetBoundedText{
			TextPage: text, Left: min(tl.PageX, br.PageX), Right: max(tl.PageX, br.PageX),
			Top: max(tl.PageY, br.PageY), Bottom: min(tl.PageY, br.PageY),
		})
		if err != nil {
			return err
		}
		result = normalizedHighlightLine(b.Text)
		return nil
	})
	return result, err
}

func normalizedHighlightLine(s string) string {
	var line string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' }) {
		part = strings.Trim(strings.TrimSpace(part), "\x00")
		if part == "" {
			continue
		}
		if line != "" || len(part) > 1500 {
			return ""
		}
		line = strings.Join(strings.Fields(part), " ")
	}
	return line
}

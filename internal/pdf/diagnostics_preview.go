//go:build tabletdebug && (android || tabletpreview)

package pdf

import (
	"errors"
	"io/fs"
	"time"

	"dot/internal/diagnostics"

	pdferr "github.com/klippa-app/go-pdfium/errors"
)

func profilePDF(event string) func(error) {
	if !diagnostics.Active() {
		return nil
	}
	start := time.Now()
	return func(err error) {
		kind := event
		if event == "pdf.open" && err != nil {
			kind = openFailureKind(err)
		}
		diagnostics.Event(kind, start, err != nil)
	}
}

// Only emit fixed categories. Errors can wrap a source path or provider text.
func openFailureKind(err error) string {
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "pdf.open.missing"
	case errors.Is(err, fs.ErrPermission):
		return "pdf.open.denied"
	case errors.Is(err, errEmptyPDF):
		return "pdf.open.empty"
	case errors.Is(err, pdferr.ErrPassword):
		return "pdf.open.password"
	case errors.Is(err, pdferr.ErrSecurity):
		return "pdf.open.encryption"
	case errors.Is(err, pdferr.ErrFormat):
		return "pdf.open.format"
	case errors.Is(err, pdferr.ErrFile), errors.As(err, &pathErr):
		return "pdf.open.read"
	default:
		return "pdf.open.other"
	}
}

package pdf

import "io"

// Use go-pdfium's default console output.
func engineOut() io.Writer { return nil }

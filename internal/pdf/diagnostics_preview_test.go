//go:build tabletdebug && (android || tabletpreview)

package pdf

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dot/internal/diagnostics"

	pdferr "github.com/klippa-app/go-pdfium/errors"
)

func TestPDFOpenCategoriesArePrivate(t *testing.T) {
	diagnostics.Clear()
	t.Cleanup(diagnostics.Clear)
	if profilePDF("pdf.open") != nil {
		t.Fatal("recording should be off by default")
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fs.ErrNotExist, "missing"},
		{fs.ErrPermission, "denied"},
		{errEmptyPDF, "empty"},
		{pdferr.ErrPassword, "password"},
		{pdferr.ErrSecurity, "encryption"},
		{pdferr.ErrFormat, "format"},
		{pdferr.ErrFile, "read"},
		{&fs.PathError{Path: "private.pdf", Err: errors.New("private")}, "read"},
		{errors.New("private"), "other"},
	} {
		diagnostics.Start()
		profilePDF("pdf.open")(fmt.Errorf("private.pdf: %w", tc.err))
		diagnostics.Stop()
		report := string(diagnostics.Report())
		if !strings.Contains(report, ",pdf.open."+tc.want+",") || !strings.Contains(report, ",true\n") || strings.Contains(report, "private") {
			t.Errorf("bad or unsafe report for %s", tc.want)
		}
	}
}

func TestPDFOpenReport(t *testing.T) {
	t.Cleanup(diagnostics.Clear)
	path := filepath.Join(t.TempDir(), "private.pdf")
	for _, tc := range []struct{ content, want string }{
		{"", "missing"},
		{"", "empty"},
		{"invalid data", "format"},
	} {
		if tc.want != "missing" {
			if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		diagnostics.Start()
		_, err := PageSizes(path)
		diagnostics.Stop()
		report := string(diagnostics.Report())
		if err == nil || !strings.Contains(report, ",pdf.open."+tc.want+",") || !strings.Contains(report, ",pdf.sizes,") || strings.Contains(report, "private") {
			t.Errorf("expected %s: %v\n%s", tc.want, err, report)
		}
	}
}

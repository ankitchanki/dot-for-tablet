//go:build tabletpreview

package canvas

import (
	"dot/internal/idletrim"
	"testing"
)

func TestTabletDefersPDFTrim(t *testing.T) {
	idletrim.Take(idletrim.Quiet)
	releaseMemory()
	if releasing.Load() || !idletrim.Take(idletrim.Quiet) {
		t.Fatal("PDF trim was not deferred to the window idle watcher")
	}
}

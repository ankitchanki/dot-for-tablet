//go:build !tabletdebug || (!android && !tabletpreview)

package ui

import (
	"dot/internal/diagnostics"
	"testing"
)

func TestNoReleaseDiagnostics(t *testing.T) {
	if len(new(App).diagnosticRows(nil)) != 0 || diagnostics.Active() {
		t.Fatal("release build exposes diagnostics")
	}
}

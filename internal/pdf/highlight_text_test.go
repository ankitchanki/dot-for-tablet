package pdf

import (
	"os"
	"strings"
	"testing"
)

func TestHighlightLineOnlySingleVerifiedLine(t *testing.T) {
	if got := normalizedHighlightLine("  one   verified line  "); got != "one verified line" {
		t.Fatal(got)
	}
	for _, ambiguous := range []string{"other line\r\nsecond line", "\x00", "    ", strings.Repeat("a", 1501)} {
		if got := normalizedHighlightLine(ambiguous); got != "" {
			t.Fatalf("unreliable line returned: %q", got)
		}
	}
	if scan := os.Getenv("PDF_HIGHLIGHT_SCAN"); scan != "" {
		got, err := HighlightLineAt(scan, 0, Box{.1, .1, .9, .2})
		if err != nil || got != "" {
			t.Fatalf("raster returned transcribed text: %q %v", got, err)
		}
	}
}

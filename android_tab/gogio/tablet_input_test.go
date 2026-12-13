package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTabletActivityObservesHardwareInputOnlyWhileStarted(t *testing.T) {
	src := filepath.Join("..", "..", "third_party", "gioui.org", "app", "GioActivity.java")
	for _, tc := range []struct {
		name        string
		diagnostics bool
	}{
		{"normal", false}, {"diagnostic", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := []string{src}
			if err := tabletActivity(t.TempDir(), files, tc.diagnostics); err != nil {
				t.Fatal(err)
			}
			out, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range []string{
				"new app.dot.TabletInputDevices()",
				"tabletInputDevices.start(this);",
				"tabletInputDevices.stop();",
			} {
				if strings.Count(string(out), entry) != 1 {
					t.Errorf("expected one %q hook in generated source", entry)
				}
			}
			start := strings.Index(string(out), "tabletInputDevices.start(this);")
			stop := strings.Index(string(out), "tabletInputDevices.stop();")
			if start <= strings.Index(string(out), "void onStart()") || start >= strings.Index(string(out), "void onStop()") ||
				stop <= strings.Index(string(out), "void onStop()") || stop >= strings.Index(string(out), "void onPause()") {
				t.Fatal("hardware input observer fell outside start/stop lifecycle")
			}
		})
	}
}

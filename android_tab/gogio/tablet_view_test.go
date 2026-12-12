package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTabletGioViewKeepsStatusContrastAndInsetDispatch(t *testing.T) {
	src := filepath.Join("..", "..", "third_party", "gioui.org", "app", "GioView.java")
	input, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	files := []string{src}
	if err := tabletGioView(t.TempDir(), files); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range []string{
		"View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN",
		"window.setStatusBarColor(android.graphics.Color.TRANSPARENT)",
		"window.setStatusBarContrastEnforced(false)",
		"onWindowInsets(nhandle, insets.top, insets.right, insets.bottom, insets.left)",
		"APPEARANCE_LIGHT_STATUS_BARS",
	} {
		if !strings.Contains(string(out), feature) {
			t.Errorf("missing %s", feature)
		}
	}
	if strings.Contains(string(input), "View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN") {
		t.Fatal("build patched the shared source")
	}
	if strings.Count(string(out), "SYSTEM_UI_FLAG_FULLSCREEN") != strings.Count(string(input), "SYSTEM_UI_FLAG_FULLSCREEN") {
		t.Fatal("status icons were hidden instead of matched to the UI")
	}
}

func TestTabletGioViewRefusesUnknownLayout(t *testing.T) {
	p := filepath.Join(t.TempDir(), "GioView.java")
	if err := os.WriteFile(p, []byte("changed toolkit source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tabletGioView(t.TempDir(), []string{p}); err == nil {
		t.Fatal("packaged an unknown toolkit layout")
	}
}

//go:build tabletpreview

package ui

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const styledHTMLFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<style>body {color:#192844} .data { background: #ffe6b4; border: 2px solid #345; width: 250px }
.data th {background:#44114a;color:white} #bar { fill: #008855 }</style>
</head><body><h1>Study notes · भूगोल</h1><a href="#more">Direct section</a>
<table class="data"><thead><tr><th>Year</th><th>Rain</th></tr></thead>
<tbody><tr><td>2025</td><td>920</td></tr></tbody></table>
<svg viewBox="0 0 120 50" width="240" height="100"><title>Rain chart</title>
<defs><linearGradient id="shade"><stop offset="0%" stop-color="#8855aa"/></linearGradient>
<rect id="point" x="50" y="10" width="20" height="30"/></defs>
<rect id="bar" x="10" y="5" width="20" height="35"/><use href="#point" fill="url(#shade)"/></svg>
<noscript><img alt="Static graph" src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAADAAAAAWCAIAAAAJlYj7AAAAYUlEQVR42mP8//8/w2ACTAyDDIw6iBBgIVtnZ9hqXFLlq0JHo2ykpyHGzjBcGv6XrxqNslEHUaccIgb821aAMyS8JoxG2aiDRh00IIAR3oSV0nQdWKc8u74bxUGjUYYdAACABRUntgqfOgAAAABJRU5ErkJggg=="></noscript>
<details id="more"><summary>Mechanism</summary><p style="color:#296782">Rain falls.</p></details></body></html>`

func captureStyledHTML(t *testing.T, path *string) {
	t.Helper()
	prior := localHTMLPresenter
	localHTMLPresenter = func(name string) error { *path = name; return nil }
	t.Cleanup(func() { localHTMLPresenter = prior })
}

func TestTabletStyledHTMLKeepsCSSGraphTables(t *testing.T) {
	got, err := prepareStyledHTML(strings.NewReader(styledHTMLFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<!DOCTYPE html>", "Content-Security-Policy", "#ffe6b4", "#44114a",
		"भूगोल", "href=\"#more\"", "<table", "<th>Rain</th>", "<td>920</td>", "<svg viewBox",
		"<linearGradient", "id=\"bar\"", "href=\"#point\"", "data:image/png;base64,", "<details", "color:#296782"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("style or content lost: %s in %s", want, got)
		}
	}
	// Mere presence of a data URI does not prove the chart renders:
	// decode and inspect the actual preserved payload.
	match := regexp.MustCompile(`data:image/png;base64,([A-Za-z0-9+/=]+)`).FindSubmatch(got)
	if len(match) != 2 {
		t.Fatal("missing embedded chart payload")
	}
	decoded, err := base64.StdEncoding.DecodeString(string(match[1]))
	if err != nil {
		t.Fatal("invalid embedded chart encoding", err)
	}
	img, err := png.Decode(bytes.NewReader(decoded))
	if err != nil || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 22 {
		t.Fatal("invalid embedded chart", err)
	}
	if r, g, b, _ := img.At(8, 9).RGBA(); r>>8 != 0 || g>>8 != 0x88 || b>>8 != 0x55 {
		t.Fatalf("embedded chart bar changed: %x %x %x", r, g, b)
	}
	if path := os.Getenv("HTML_QA_OUTPUT"); path != "" {
		if err := os.WriteFile(path, got, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTabletStyledHTMLDropsActiveContent(t *testing.T) {
	fixture := `<meta http-equiv=refresh content="0;url=https://other.test/"><base href="file:///etc/">
	<link rel=stylesheet href="https://other.test/style.css">
	<p onclick="scriptBug()" style="color:red">Keep text</p><script>scriptBug()</script>
	<img srcset="file:///etc/hosts" src="file:///etc/hosts" onerror="scriptBug()">
	<a href="javascript:scriptBug()" ping="https://unwanted.test/">Link text</a>
	<iframe srcdoc="danger">not safe</iframe><svg><foreignObject>foreign</foreignObject>
	<image href="data:image/svg+xml;base64,bad"/><rect fill="black" width="12" height="12"/></svg>
	<form action="https://third.test/"><input autofocus></form>`
	got, err := prepareStyledHTML(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"http-equiv=\"refresh\"", "<base", "<link", "scriptBug", "javascript:", "srcset", "<iframe", "foreignObject", "file://", "<form", "https://", "image/svg+xml"} {
		if strings.Contains(string(got), no) {
			t.Errorf("active content left: %s in %s", no, got)
		}
	}
	if !strings.Contains(string(got), "Keep text") || !strings.Contains(string(got), "fill=\"black\"") {
		t.Fatal("safe notes or static chart was removed")
	}
	for _, invalid := range []string{"", "<script>only active</script>", "%PDF-fake", "\x00", "\xff", strings.Repeat("x", maxStyledHTMLBytes+1)} {
		if _, err := prepareStyledHTML(strings.NewReader(invalid)); err == nil {
			t.Errorf("accepted invalid/non-document HTML (%d bytes)", len(invalid))
		}
	}
}

func TestTabletStyledHTMLFilesPickerAndRecents(t *testing.T) {
	a := newSharedApp(t)
	original := a.doc
	var viewed string
	captureStyledHTML(t, &viewed)
	dir := a.cfg.Dir()
	base := filepath.Join(dir, "Notes.dott")
	if err := os.WriteFile(base, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		cb := a.importTextNote(strings.NewReader(styledHTMLFixture), "../Notes.HTML", dir, ".dott")
		if cb == nil {
			t.Fatal("HTML picker ignored")
		}
		cb()
		if a.doc != original || !a.home || a.path != "" || viewed != filepath.Join(dir, "Notes.html") {
			t.Fatalf("HTML replaced the current notebook: %s; %s", viewed, a.toast)
		}
	}
	if raw, _ := os.ReadFile(base); string(raw) != "untouched" {
		t.Fatal("notebook was overwritten")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 || !isHomeFile(viewed) || noteKind(&noteInfo{path: viewed}) != "HTML" ||
		len(a.cfg.Recent) == 0 || a.cfg.Recent[0] != viewed {
		t.Fatalf("HTML not integrated in Home/Recent or duplicate saved: %v, %v", entries, err)
	}
	path := viewed
	viewed = ""
	a.openAsync(path, nil)
	if viewed != path {
		t.Fatal("HTML Recent did not use formatted view")
	}
}

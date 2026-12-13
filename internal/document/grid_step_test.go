package document

import (
	"bytes"
	"encoding/xml"
	"path/filepath"
	"testing"
)

func TestCustomGridStepRulingAndNotebookRoundtrip(t *testing.T) {
	p := NewPage(100, 100, StyleGraph, White)
	if n := len(p.Ruling().Lines); n != 14 {
		t.Fatalf("default lines: %d", n)
	}
	p.Background.GridStep = 25
	r := p.Ruling()
	if len(r.Lines) != 6 || r.Lines[0][0].X != 25 || r.Lines[1][0].X != 50 {
		t.Fatalf("incorrect custom grid: %+v", r.Lines)
	}
	p.Background.Style = StyleDotted
	if n := len(p.Ruling().Dots); n != 9 {
		t.Fatalf("custom dots: %d", n)
	}
	d := &Document{Pages: []*Page{p}}
	var b bytes.Buffer
	if err := Save(&b, d); err != nil {
		t.Fatal(err)
	}
	round, err := Load(&b)
	if err != nil || round.Pages[0].Background.GridStep != 25 {
		t.Fatalf("XOPP round trip: %+v %v", round, err)
	}
	b.Reset()
	if err := SaveDott(&b, d, nil); err != nil {
		t.Fatal(err)
	}
	round, err = LoadDott(b.Bytes(), filepath.Join(t.TempDir(), "test.dott"))
	if err != nil || round.Pages[0].Background.GridStep != 25 {
		t.Fatalf("DOTT round trip: %+v %v", round, err)
	}
	for _, bad := range []string{"NaN", "+Inf", "-4", "0.0001", "1000000000000"} {
		bg := parseBackground([]xml.Attr{{Name: xml.Name{Local: "dotGridStep"}, Value: bad}})
		if bg.GridStep != 0 || bg.EffectiveGridStep() != GridSpacing {
			t.Fatalf("invalid step %s accepted: %+v", bad, bg)
		}
	}
}

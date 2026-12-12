package document

import (
	"bytes"
	"gioui.org/f32"
	"path/filepath"
	"testing"
)

func TestLayerVisibilityAndActiveTargetSurviveDottReopen(t *testing.T) {
	d := New()
	p := d.Pages[0]
	paper := PaperLayer("Legal")
	base := &Layer{Name: "Classes", Active: true}
	notes := &Layer{Name: "Drafts", Hidden: true, Items: []Item{NewText(f32.Pt(1, 1), 12, Black, "Hidden but saved")}}
	top := &Layer{Name: "Drawings"}
	p.Layers = []*Layer{paper, base, notes, top}
	if p.SelectedLayer() != base || p.TopLayer() != top {
		t.Fatal("incorrect initial target")
	}
	var buf bytes.Buffer
	if err := SaveDott(&buf, d.Snapshot(), nil); err != nil {
		t.Fatal(err)
	}
	got, err := LoadDott(buf.Bytes(), filepath.Join(t.TempDir(), "layers.dott"))
	if err != nil {
		t.Fatal(err)
	}
	q := got.Pages[0]
	if len(q.Layers) != 4 || q.SelectedLayer() != q.Layers[1] || !q.Layers[2].Hidden || len(q.Layers[2].Items) != 1 || q.TopLayer() != q.Layers[3] {
		t.Fatalf("state lost on .dott reopen: %+v", q)
	}
	if clone := q.Clone(); clone.SelectedLayer() != clone.Layers[1] || !clone.Layers[2].Hidden {
		t.Fatal("page clone lost layer state")
	}
}

func TestWritingLayerFallsBackAndDoesNotWriteOnPaperOrHidden(t *testing.T) {
	p := &Page{Layers: []*Layer{PaperLayer("Graph"), {Hidden: true, Active: true}}}
	if p.SelectedLayer() != nil {
		t.Fatal("hidden layer selected")
	}
	if l := p.WritingLayer(); l.IsPaper() || l.Hidden || l != p.TopLayer() || len(p.Layers) != 3 {
		t.Fatal("no visible fallback")
	}
}

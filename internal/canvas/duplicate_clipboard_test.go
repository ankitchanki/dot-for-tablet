package canvas

import (
	"testing"

	"gioui.org/f32"
)

func TestDuplicateLeavesCopiedItemsInClipboard(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.WritingLayer()
	a, b := boxAt(f32.Pt(100, 100), f32.Pt(150, 140)), boxAt(f32.Pt(180, 240), f32.Pt(275, 310))
	layer.Items = append(layer.Items, a, b)
	before := len(layer.Items)
	c.sel = newSelection(page, []selItem{{layer, a}})
	c.Copy()
	original := c.clipboard[0]
	c.sel = newSelection(page, []selItem{{layer, b}})
	c.DuplicateSelection()
	if len(layer.Items) != before+1 || len(c.clipboard) != 1 || c.clipboard[0] != original {
		t.Fatalf("duplicate must add a copy without rewriting the clipboard: items=%d, clipboard=%v", len(layer.Items), c.clipboard)
	}
	c.Paste()
	if len(layer.Items) != before+2 || layer.Items[before+1] == b {
		t.Fatalf("expected a new paste of the first item; got %d items", len(layer.Items))
	}
}

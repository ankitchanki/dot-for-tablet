package canvas

import (
	"image/color"
	"testing"

	"dot/internal/document"
)

func TestPenTextCreatesOneEditableUndoableItem(t *testing.T) {
	c := testPageStack(1)
	c.History = &document.History{}
	c.Tool = Pen
	c.SetTextStyle("Serif", true, false, 18, color.NRGBA{B: 90, A: 255})
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	original := len(layer.Items)
	insert := c.PenTextTarget()
	if insert(" \n ") || len(layer.Items) != original || c.History.CanUndo() {
		t.Fatal("empty or canceled composer changed the document")
	}
	const content = "Pencil note\nनमस्ते"
	if !insert(content) || len(layer.Items) != original+1 || c.Tool != Pen {
		t.Fatal("text was not added as one item, or changed the active tool")
	}
	item, ok := layer.Items[original].(*document.RawElement)
	if !ok || item.Name != "text" || item.Text() != content || item.Float("size") != 18 ||
		item.Attr("font") != FontAttr("Serif", true, false) {
		t.Fatalf("unexpected native text: %#v", item)
	}
	if !c.History.Undo(c.Doc) || len(layer.Items) != original || c.History.CanUndo() {
		t.Fatal("one undo did not remove exactly the inserted item")
	}
	if !c.History.Redo(c.Doc) || len(layer.Items) != original+1 {
		t.Fatal("redo did not restore the text")
	}
}

func TestPenTextDoesNotInsertIntoSwitchedPageOrNotebook(t *testing.T) {
	c := testPageStack(2)
	c.History = &document.History{}
	insert := c.PenTextTarget()
	c.current = 1
	if insert("wrong page") || c.History.CanUndo() {
		t.Fatal("composer leaked into a different page")
	}
	c.current = 0
	c.SetDocument(document.New())
	if insert("wrong notebook") || c.History.CanUndo() {
		t.Fatal("composer leaked into a different notebook")
	}
}

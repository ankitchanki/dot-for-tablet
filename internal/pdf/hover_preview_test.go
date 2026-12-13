package pdf

import (
	"context"
	"errors"
	"testing"
)

func TestRenderPreviewBoundedSharpText(t *testing.T) {
	src := textPDF(t)
	for _, bound := range [][2]int{{300, 420}, {730, 1030}} {
		out, err := RenderPreview(context.Background(), src, 0, bound[0], bound[1])
		if err != nil {
			t.Fatal(err)
		}
		s := out.Bounds().Size()
		if s.X > bound[0] || s.Y > bound[1] || s.X < bound[0]/2 || s.Y < bound[1]/2 {
			t.Fatalf("rendered %v at %v", s, bound)
		}
		var dark int
		for y := 0; y < s.Y; y++ {
			for x := 0; x < s.X; x++ {
				if c := out.RGBAAt(x, y); c.R < 100 && c.A > 200 {
					dark++
				}
			}
		}
		if dark == 0 {
			t.Fatal("PDF preview lost printed text")
		}
	}
	eng.Lock()
	_, open := eng.docs[src]
	eng.Unlock()
	if open {
		t.Fatal("hover PDF leaked its document into the viewer's cache")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RenderPreview(ctx, src, 0, 600, 840); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled preview: %v", err)
	}
	if _, err := RenderPreview(context.Background(), src, 0, 10000, 18000); err == nil {
		t.Fatal("accepted oversized preview")
	}
}

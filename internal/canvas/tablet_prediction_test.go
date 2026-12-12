package canvas

import (
	"math"
	"reflect"
	"testing"

	"dot/internal/document"
	"gioui.org/f32"
)

func TestPredictionTailIsTemporary(t *testing.T) {
	stroke := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 1, Y: 2}, {X: 3, Y: 4}}, Widths: []float32{1, 2}}
	origPoints := append([]f32.Point(nil), stroke.Points...)
	origWidths := append([]float32(nil), stroke.Widths...)
	p, ok := predictedInkTail(stroke, f32.Pt(8, -4), 2, 24, 2)
	if !ok || p != [2]f32.Point{{X: 3, Y: 4}, {X: 7, Y: 2}} {
		t.Fatalf("wrong preview tail: %v %v", p, ok)
	}
	p[0] = f32.Pt(500, 500)
	if !reflect.DeepEqual(origPoints, stroke.Points) || !reflect.DeepEqual(origWidths, stroke.Widths) {
		t.Fatal("preview altered real points or pressure widths")
	}
	for _, off := range []f32.Point{{}, {X: 25}, {Y: float32(math.NaN())}, {X: float32(math.Inf(1))}} {
		if _, ok := predictedInkTail(stroke, off, 1, 24, 2); ok {
			t.Fatalf("unbounded/empty prediction: %v", off)
		}
	}
	stroke.Tool = document.ToolHighlighter
	if _, ok := predictedInkTail(stroke, f32.Pt(2, 2), 1, 24, 2); ok {
		t.Fatal("highlighters must never be predicted")
	}
}

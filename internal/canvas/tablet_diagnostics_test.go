//go:build tabletdebug && (android || tabletpreview)

package canvas

import "testing"

func TestDiagnosticMotionSeparatesHeldAndMoving(t *testing.T) {
	c := &Canvas{gesture: gPan}
	previous, moved, _, _, held, _ := c.DiagnosticMotion(DiagnosticViewport{})
	if moved || !held {
		t.Fatal("initial held touch marked as moving")
	}
	_, moved, _, _, held, _ = c.DiagnosticMotion(previous)
	if moved || !held {
		t.Fatal("stationary held touch marked as moving")
	}
	c.pan.Y = 8
	current, moved, _, _, held, _ := c.DiagnosticMotion(previous)
	if !moved || !held {
		t.Fatal("displacement missing")
	}
	c.gesture = gNone
	c.scrolling = true
	_, moved, _, animate, held, _ := c.DiagnosticMotion(current)
	if moved || !animate || held {
		t.Fatal("motion and active animation must remain distinct")
	}
}

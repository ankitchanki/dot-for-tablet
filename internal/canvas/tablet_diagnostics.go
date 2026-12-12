//go:build tabletdebug && (android || tabletpreview)

package canvas

import "gioui.org/f32"

// DiagnosticViewport is an in-memory previous viewport, never a report field.
// It contains no pointer positions, handwriting samples or document data.
type DiagnosticViewport struct {
	valid bool
	pan   f32.Point
	scale float32
}

// DiagnosticMotion separates actual viewport displacement from the
// presence of a touch gesture or an animation. A held finger is not a
// moving frame. Never emit the retained viewport values themselves.
func (c *Canvas) DiagnosticMotion(previous DiagnosticViewport) (current DiagnosticViewport, moving, inking, animating, held, zoomed bool) {
	current = DiagnosticViewport{valid: true, pan: c.pan, scale: c.scale}
	zoomed = previous.valid && previous.scale != current.scale
	moving = zoomed || previous.valid && previous.pan != current.pan
	held = c.gesture == gPan || (c.fingers != nil && len(c.fingers.order) > 1)
	animating = c.scrolling || c.zooming
	inking = c.gesture == gInk || c.gesture == gErase || c.gesture == gShape
	return
}

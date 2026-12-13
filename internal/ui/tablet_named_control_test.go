//go:build tabletpreview

package ui

import (
	"gioui.org/io/input"
	"image"
)

func tabletNamedControl(r *input.Router, name string) image.Rectangle {
	for _, n := range r.AppendSemantics(nil) {
		if (n.Desc.Description == name || n.Desc.Label == name) && n.Desc.Gestures&input.ClickGesture != 0 {
			return n.Desc.Bounds
		}
	}
	return image.Rectangle{}
}

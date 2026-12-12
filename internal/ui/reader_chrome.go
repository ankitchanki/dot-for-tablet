package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"dot/internal/settings"
)

// Top controls start below the header. The lower-left zoom controls start
// above the eye rather than covering it, even in a narrow study pane.
func compactReaderZoomPosition(p settings.TabletLayout, edge unit.Dp) (layout.Direction, layout.Inset) {
	if p.ZoomTop {
		if p.ZoomLeft {
			return layout.NW, layout.Inset{Top: 64, Left: edge}
		}
		return layout.NE, layout.Inset{Top: 64, Right: edge}
	}
	if p.ZoomLeft {
		return layout.SW, layout.Inset{Bottom: 64, Left: edge}
	}
	return layout.SE, layout.Inset{Bottom: edge, Right: edge}
}

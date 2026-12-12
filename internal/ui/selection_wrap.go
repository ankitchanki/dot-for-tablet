package ui

import (
	"image"

	"gioui.org/layout"
)

// A nil control is a visual group separator in the selection bar.
func selectionRigid(controls []layout.Widget) []layout.FlexChild {
	children := make([]layout.FlexChild, len(controls))
	for i, control := range controls {
		if control == nil {
			control = vsep
		}
		children[i] = layout.Rigid(control)
	}
	return children
}

// wrapSelectionControls keeps the original middle-aligned layout when the
// controls fit in one row. On a narrow pane it wraps whole controls without
// shrinking their hit targets, repeating layout, or leaving a divider alone.
func wrapSelectionControls(gtx C, controls []layout.Widget) D {
	gtx.Constraints.Min = image.Point{}
	type element struct {
		cell recorded
		x    int
	}
	row := make([]element, 0, len(controls))
	var x, y, rowH, width int
	flush := func() {
		for _, e := range row {
			t := offset(gtx, e.x, y+(rowH-e.cell.dims.Size.Y)/2)
			e.cell.call.Add(gtx.Ops)
			t.Pop()
		}
		width = max(width, x)
		y += rowH
		x, rowH = 0, 0
		row = row[:0]
	}
	add := func(cell recorded) {
		row = append(row, element{cell, x})
		x += cell.dims.Size.X
		rowH = max(rowH, cell.dims.Size.Y)
	}
	var separator recorded
	hasSeparator := false
	for _, control := range controls {
		if control == nil {
			separator = recordWidget(gtx, vsep)
			hasSeparator = true
			continue
		}
		cell := recordWidget(gtx, control)
		w := cell.dims.Size.X
		if hasSeparator {
			w += separator.dims.Size.X
		}
		if len(row) != 0 && x+w > gtx.Constraints.Max.X {
			flush()
		} else if len(row) != 0 && hasSeparator {
			add(separator)
		}
		hasSeparator = false
		add(cell)
	}
	flush()
	return D{Size: image.Pt(width, y)}
}

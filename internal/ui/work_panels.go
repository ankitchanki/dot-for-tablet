package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
)

const workspacePanelWidth unit.Dp = 300

// workPanelPlacement aligns the notebook menu and Page setup to opposite
// edges with the same top line and bottom clearance. One panel at a time
// is drawn if the workspace is too narrow to leave useful writing room.
func (a *App) workPanelPlacement(gtx C, top, left, right, bottom unit.Dp) (layout.Direction, layout.Inset, bool) {
	a.pairedMenu = image.Rectangle{}
	natural := layout.Inset{Right: right, Top: top, Bottom: bottom}
	if !touchUI || !a.showMenu || !a.showSetup || a.home {
		return layout.E, natural, true
	}
	edge := max(left, right)
	size := gtx.Constraints.Max
	if size.X < gtx.Dp(2*workspacePanelWidth+2*edge+132) || size.Y < gtx.Dp(top+bottom+160) {
		return layout.E, natural, false
	}
	x, y := gtx.Dp(edge), gtx.Dp(top)
	a.pairedMenu = image.Rect(x, y, x+gtx.Dp(workspacePanelWidth), size.Y-gtx.Dp(bottom))
	return layout.NE, layout.Inset{Right: edge, Top: top, Bottom: bottom}, true
}

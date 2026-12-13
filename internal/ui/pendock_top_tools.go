//go:build android || tabletpreview

package ui

import "dot/internal/canvas"

var penDockGlyphs = [dockActionCount]glyph{
	dockPen: gTabletPen, dockHighlight: gTabletHighlight, dockErase: gTabletEraser, dockUndo: gUndo, dockRedo: gRedo,
	dockHide: gMinus, dockShow: penDockExpand, dockSticky: gPDFSticky,
	dockLasso: gTabletLasso, dockShape: gShape, dockText: gText, dockArrow: gArrow, dockFill: gFill, dockLaser: gLaser, dockPan: gHand,
}

var penDockLabels = [dockActionCount]string{
	dockPen: "Pen", dockHighlight: "Highlighter", dockErase: "Eraser", dockUndo: "Undo", dockRedo: "Redo",
	dockHide: "Collapse PenDock", dockShow: "Open PenDock", dockSticky: "Add sticky note",
	dockLasso: "Lasso selection", dockShape: "Shapes", dockText: "Text", dockArrow: "Select objects", dockFill: "Fill", dockLaser: "Laser pointer", dockPan: "Pan",
}

func penDockTipLabel(i int) string {
	switch i {
	case dockHide:
		return "Collapse dock"
	case dockShow:
		return "Open dock"
	case dockSticky:
		return "Sticky note"
	default:
		return penDockLabels[i]
	}
}

func dockDrawingTool(id int) (canvas.Tool, bool) {
	switch id {
	case dockPen:
		return canvas.Pen, true
	case dockHighlight:
		return canvas.Highlighter, true
	case dockErase:
		return canvas.Eraser, true
	case dockLasso:
		return canvas.Select, true
	case dockShape:
		return canvas.Shape, true
	case dockText:
		return canvas.Text, true
	case dockFill:
		return canvas.Fill, true
	case dockLaser:
		return canvas.Laser, true
	case dockPan:
		return canvas.Hand, true
	default:
		return 0, false
	}
}

func (a *App) penDockActivate(gtx C, i int) {
	if i == dockSticky {
		diagnosticPenDockEvent("pendock.sticky.add", false)
		a.startPDFSticky(gtx)
	} else {
		a.penDockAction(i)
	}
}

var penDockTopExtras = [...]int{dockShape, dockText, dockSticky, dockArrow, dockFill, dockLaser, dockPan}

const dockTopCoreCount = 7 // pen, highlighter, eraser, lasso, undo, redo, collapse

func (a *App) penDockExtraAvailable(id int) bool {
	switch id {
	case dockSticky:
		return a.cv.CanAddPDFSticky()
	default:
		return true
	}
}

func (a *App) penDockTopActions(out *[dockActionCount]int, capacity int) int {
	copy(out[:], []int{dockPen, dockHighlight, dockErase, dockLasso})
	n, room := 4, max(0, capacity-dockTopCoreCount)
	for _, id := range penDockTopExtras {
		if room > 0 && a.penDockExtraAvailable(id) {
			out[n] = id
			n++
			room--
		}
	}
	copy(out[n:], []int{dockUndo, dockRedo, dockHide})
	return n + 3
}

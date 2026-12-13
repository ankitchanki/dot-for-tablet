//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"dot/internal/canvas"
	stylus "dot/internal/input"
)

func enableWritingTray(h *dockFrameHarness) *fakeDockPen {
	pen := &fakeDockPen{hardware: true}
	h.a.cv.Input = stylus.NewProviderFor(pen)
	h.a.cfg.PenDockWritingTray = true
	h.a.syncPenDockWritingTray()
	return pen
}

func (h *dockFrameHarness) waitTray(d time.Duration) {
	h.now = h.now.Add(d)
	h.frame()
}

func (h *dockFrameHarness) writeTwoLines() {
	h.swipe(image.Pt(480, 505), image.Pt(535, 512), pointer.Mouse)
	h.swipe(image.Pt(482, 526), image.Pt(536, 530), pointer.Mouse)
}

func TestPenDockWritingTrayWaitsForRealPenAndRestoresRail(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	s := &a.penDock.writing
	pen := enableWritingTray(h)
	if a.cv.OnStylusWriting == nil {
		t.Fatal("tray setting did not subscribe to native writing")
	}
	pen.hardware = false
	h.writeTwoLines()
	h.waitTray(writingTrayPause)
	if s.visible || s.writes != 0 {
		t.Fatal("ordinary mouse strokes must not open the tray")
	}
	pen.hardware = true
	h.send(pointer.Move, pointer.Mouse, image.Pt(465, 500))
	h.waitTray(writingTrayPause)
	h.swipe(image.Pt(480, 505), image.Pt(535, 512), pointer.Mouse)
	h.waitTray(writingTrayPause)
	if s.visible {
		t.Fatal("one stroke or hover must not trigger")
	}
	h.waitTray(writingTrayGap)
	h.writeTwoLines()
	if s.visible || s.writes != 2 {
		t.Fatalf("tray must wait after real pen-up; visible %t writes %d", s.visible, s.writes)
	}
	h.waitTray(writingTrayPause)
	if !s.visible || s.rect.Empty() || s.rect.Max.Y > 476 {
		t.Fatalf("tray should appear clear of the writing: %+v", s.rect)
	}
	h.proof(t, "pendock-floating-writing-tray")
	for _, node := range h.r.AppendSemantics(nil) {
		if node.Desc.Description == "Pen" {
			t.Fatal("faded dock must not be interactive below the tray")
		}
	}
	edits := a.doc.Edits
	before := s.rect
	grip := s.grip.Min.Add(s.grip.Size().Div(2))
	h.swipe(grip, grip.Add(image.Pt(-87, 26)), pointer.Touch)
	if !s.visible || s.rect.Min.X >= before.Min.X-65 || s.rect.Min.Y != before.Min.Y || a.doc.Edits != edits {
		t.Fatalf("grip must move horizontally without writing: before %v after %v", before, s.rect)
	}
	h.semanticTap(t, "Quick Highlighter")
	if a.cv.Tool != canvas.Highlighter || !s.visible || a.doc.Edits != edits {
		t.Fatal("tray control must activate native highlighter without drawing")
	}
	h.semanticTap(t, "Dismiss floating writing tools")
	if s.visible || a.penDock.gripRect.Empty() {
		t.Fatal("dismiss should return the normal rail immediately")
	}
	a.cv.SetTool(canvas.Pen)
	h.writeTwoLines()
	h.waitTray(writingTrayPause)
	if s.visible {
		t.Fatal("manual dismissal must not bounce right back")
	}
}

func TestPenDockWritingTrayDoesNotInterruptActivePenOrPages(t *testing.T) {
	h := testCrescentHarness(t)
	enableWritingTray(h)
	s := &h.a.penDock.writing
	h.writeTwoLines()
	h.send(pointer.Press, pointer.Mouse, image.Pt(490, 550))
	h.send(pointer.Move, pointer.Mouse, image.Pt(535, 552))
	h.waitTray(2 * writingTrayPause)
	if s.visible || !h.a.cv.WritingActive() {
		t.Fatal("tray must never appear mid-stroke")
	}
	h.send(pointer.Release, pointer.Mouse, image.Pt(542, 553))
	h.writeTwoLines()
	h.a.showPages = true
	h.waitTray(writingTrayPause)
	if s.visible || s.writes != 0 {
		t.Fatal("Pages should dismiss any pending tray")
	}
	h.a.showPages = false
	h.frame()
	h.writeTwoLines()
	h.waitTray(writingTrayPause)
	if !s.visible || h.a.backDestination() != backPenDock {
		t.Fatal("visible tray should intercept Android Back")
	}
	(backGesture{commit: true}).apply(h.a, backPenDock)
	h.frame()
	if s.visible {
		t.Fatal("Back didn't dismiss writing tray")
	}
}

func TestWritingTrayPlacementAvoidsInkAndPaneChrome(t *testing.T) {
	pane := image.Rect(9, 66, 328, 378)
	r := writingTrayPlacement(pane, image.Pt(235, 48), image.Pt(415, 0), 186, 213, 30)
	if !r.In(pane) || r.Max.X != pane.Max.X || r.Max.Y != 156 {
		t.Fatalf("must clamp X, and prefer a clean slot above: %v", r)
	}
	below := writingTrayPlacement(pane, image.Pt(235, 48), image.Pt(415, 0), 186, 213, 30, r)
	if !below.In(pane) || below.Min.Y != 243 {
		t.Fatalf("must move below when the reader action is above: %v", below)
	}
	if tiny := writingTrayPlacement(image.Rect(10, 30, 240, 218), image.Pt(235, 48), image.Pt(50, 0), 100, 120, 30); !tiny.Empty() {
		t.Fatalf("narrow pane should keep the rail; got %v", tiny)
	}
}

func TestPenDockWritingTrayEndsOnResumeAndTimesOut(t *testing.T) {
	h := testCrescentHarness(t)
	enableWritingTray(h)
	s := &h.a.penDock.writing
	h.writeTwoLines()
	h.waitTray(writingTrayPause)
	if !s.visible {
		t.Fatal("tray should open before resume")
	}
	h.send(pointer.Press, pointer.Mouse, image.Pt(457, 559))
	if s.visible || !h.a.cv.WritingActive() {
		t.Fatal("resuming writing must dismiss the tray without intercepting pen-down")
	}
	h.send(pointer.Move, pointer.Mouse, image.Pt(522, 563))
	h.send(pointer.Release, pointer.Mouse, image.Pt(523, 563))
	h.writeTwoLines()
	h.waitTray(writingTrayPause)
	if !s.visible {
		t.Fatal("a new pause should rearm the tray")
	}
	h.waitTray(writingTrayIdle)
	if s.visible || h.a.penDock.gripRect.Empty() {
		t.Fatal("inactivity must restore the rail")
	}
}

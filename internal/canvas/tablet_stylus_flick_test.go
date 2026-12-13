//go:build tabletpreview

package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/marks"
	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func pdfForStylusFlick(t *testing.T, zoom float32) (*Canvas, func(...pointer.Event)) {
	t.Helper()
	c, frame := addPageCanvas(t)
	c.SetDocument(document.NewPDFDocument("", [][2]float32{{595, 842}, {595, 842}, {595, 842}, {595, 842}}))
	c.RestorePDFView(marks.PDFView{Zoom: zoom, Y: 470})
	c.SetTool(Hand)
	frame()
	return c, frame
}

func routedPan(frame func(...pointer.Event), pen, mouse bool, id pointer.ID, at f32.Point, t time.Duration, kind pointer.Kind) {
	source, buttons := pointer.Touch, pointer.Buttons(0)
	if pen || mouse {
		source = pointer.Mouse
		if kind == pointer.Press || kind == pointer.Move {
			buttons = pointer.ButtonPrimary
		}
	}
	frame(pointer.Event{Kind: kind, Source: source, Buttons: buttons, PointerID: id, PenContact: pen, Position: at, Time: t})
}

func TestTabletStylusPDFGlidesLikeFinger(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta f32.Point
	}{
		{"up", f32.Pt(0, -48)},
		{"down", f32.Pt(0, 48)},
		{"left", f32.Pt(-48, 0)},
		{"right", f32.Pt(48, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got [2][]f32.Point
			for i, pen := range []bool{false, true} {
				c, frame := pdfForStylusFlick(t, 1.55)
				pos := f32.Pt(500, 800)
				now := time.Second
				routedPan(frame, pen, false, 1, pos, now, pointer.Press)
				if c.gesture != gPan {
					t.Fatalf("press did not route to pan: %v", c.gesture)
				}
				before := c.pan
				for range 4 {
					pos = pos.Add(tc.delta)
					now += 16 * time.Millisecond
					routedPan(frame, pen, false, 1, pos, now, pointer.Move)
				}
				if c.pan == before {
					t.Fatal("contact did not move the page")
				}
				routedPan(frame, pen, false, 1, pos, now+5*time.Millisecond, pointer.Release)
				if c.gesture != gNone || !c.scrolling {
					t.Fatalf("pen=%v: release did not start glide: %v, %v", pen, c.gesture, c.scrolling)
				}
				got[i] = append(got[i], c.pan)
				for range 44 {
					frame()
					got[i] = append(got[i], c.pan)
				}
				if c.scrolling || c.pan == got[i][0] || c.Doc.Dirty {
					t.Fatalf("pen=%v: coast didn't move and settle cleanly, pan %v", pen, c.pan)
				}
				advance := got[i][1].Sub(got[i][0])
				if tc.delta.X != 0 && (advance.X*tc.delta.X >= 0 || advance.Y != 0) ||
					tc.delta.Y != 0 && (advance.Y*tc.delta.Y >= 0 || advance.X != 0) {
					t.Fatalf("coast went the wrong direction: %v", advance)
				}
			}
			for i, p := range got[0] {
				if got[1][i] != p {
					t.Fatalf("frame %d: stylus at %v, finger at %v", i, got[1][i], p)
				}
			}
		})
	}
}

func TestTabletStylusPDFFlickRejectsIdleCancelAndMouse(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pen   bool
		end   pointer.Kind
		delay time.Duration
	}{
		{"idle", true, pointer.Release, 90 * time.Millisecond},
		{"cancel", true, pointer.Cancel, 5 * time.Millisecond},
		{"mouse", false, pointer.Release, 5 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, frame := pdfForStylusFlick(t, 1.55)
			routedPan(frame, tc.pen, !tc.pen, 1, f32.Pt(500, 800), time.Second, pointer.Press)
			routedPan(frame, tc.pen, !tc.pen, 1, f32.Pt(500, 710), time.Second+16*time.Millisecond, pointer.Move)
			routedPan(frame, tc.pen, !tc.pen, 1, f32.Pt(500, 710), time.Second+16*time.Millisecond+tc.delay, tc.end)
			if c.scrolling || c.penPan.active || c.gesture != gNone {
				t.Fatal("an inactive/cancelled or mouse drag started a stylus glide")
			}
		})
	}
}

func TestTabletPDFPenInkNeverStartsFlick(t *testing.T) {
	c, frame := pdfForStylusFlick(t, 1.1)
	c.SetTool(Pen)
	pos := f32.Pt(500, 800)
	before := c.pan
	routedPan(frame, true, false, 1, pos, time.Second, pointer.Press)
	if c.gesture != gInk {
		t.Fatalf("pen on paper should write, got gesture %v", c.gesture)
	}
	pos.Y -= 70
	routedPan(frame, true, false, 1, pos, time.Second+16*time.Millisecond, pointer.Move)
	routedPan(frame, true, false, 1, pos, time.Second+21*time.Millisecond, pointer.Release)
	if c.scrolling || c.pan != before || !c.Doc.Dirty {
		t.Fatalf("expected ink only (scrolling=%v, pan=%v, dirty=%v)", c.scrolling, c.pan, c.Doc.Dirty)
	}
}

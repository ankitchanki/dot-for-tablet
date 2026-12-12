//go:build tabletpreview

package canvas

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// Use the real Gio router with documents shaped like PDF and picture imports.
// No prior hover, S Pen stroke, pointer-mode preference or file event is needed.
func TestTabletImportedPagesUsePenNotFinger(t *testing.T) {
	for _, name := range []string{"blank", "pdf", "picture"} {
		t.Run(name, func(t *testing.T) {
			c, frame := addPageCanvas(t)
			d := document.New()
			if name == "pdf" {
				// Background renderer is not needed for pointer routing.
				d = document.NewPDFDocument("", [][2]float32{{595, 842}, {595, 842}})
			}
			if name == "picture" {
				var b bytes.Buffer
				if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
					t.Fatal(err)
				}
				pic := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(b.Bytes())}
				for k, v := range map[string]string{"left": "0", "top": "0", "right": "595", "bottom": "842"} {
					pic.SetAttr(k, v)
				}
				d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items, document.WithLock(pic, true))
			}
			d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items, &document.Stroke{Width: 3, Points: []f32.Point{f32.Pt(200, 260), f32.Pt(300, 280)}})
			c.SetDocument(d)
			frame()
			baseline := len(d.Pages[0].TopLayer().Items)
			start, end := f32.Pt(200, 260), f32.Pt(300, 210)
			stamp := time.Second
			event := func(k pointer.Kind, source pointer.Source, id pointer.ID, at f32.Point) {
				stamp += 20 * time.Millisecond
				buttons := pointer.Buttons(0)
				if source == pointer.Mouse && k != pointer.Release {
					buttons = pointer.ButtonPrimary
				}
				frame(pointer.Event{Kind: k, Source: source, PointerID: id, Position: at, Time: stamp, Buttons: buttons})
			}
			for _, tool := range []Tool{Pen, Highlighter, Eraser, Shape, Text, Select} {
				c.SetTool(tool)
				c.pan.Y, c.scrolling = 0, false
				frame()
				a, b := c.toScreen(d.Pages[0], start), c.toScreen(d.Pages[0], end)
				y := c.pan.Y
				event(pointer.Press, pointer.Touch, 1, a)
				if c.gesture != gPan {
					t.Fatalf("%v turned a finger into a tool action: %v", tool, c.gesture)
				}
				event(pointer.Move, pointer.Touch, 1, b)
				moved := c.pan.Y != y
				event(pointer.Release, pointer.Touch, 1, b)
				if !moved || d.Dirty || len(d.Pages[0].TopLayer().Items) != baseline || c.editing != nil {
					t.Fatalf("tool %v: finger failed to pan or changed the document", tool)
				}
			}

			// The pen can write on first contact even on a non-hover display.
			c.pan.Y = 0
			c.scrolling = false
			c.SetTool(Pen)
			frame()
			a, b := c.toScreen(d.Pages[0], start), c.toScreen(d.Pages[0], end)
			event(pointer.Press, pointer.Mouse, 2, a)
			if c.gesture != gInk {
				t.Fatal("first pen contact did not begin writing")
			}
			event(pointer.Press, pointer.Touch, 3, b)
			event(pointer.Move, pointer.Touch, 3, b.Add(f32.Pt(1, 70)))
			event(pointer.Release, pointer.Touch, 3, b)
			if c.gesture != gInk || len(d.Pages[0].TopLayer().Items) != baseline {
				t.Fatal("palm changed or ended the pen stroke")
			}
			event(pointer.Move, pointer.Mouse, 2, b)
			event(pointer.Release, pointer.Mouse, 2, b)
			if got := len(d.Pages[0].TopLayer().Items); got != baseline+1 {
				t.Fatalf("pen marks: %d, want %d", got, baseline+1)
			}
			stamp += time.Second
			event(pointer.Press, pointer.Touch, 4, a)
			event(pointer.Move, pointer.Touch, 4, b)
			event(pointer.Release, pointer.Touch, 4, b)
			if got := len(d.Pages[0].TopLayer().Items); got != baseline+1 {
				t.Fatalf("finger ink enabled after pen use: %d marks", got)
			}
		})
	}
}

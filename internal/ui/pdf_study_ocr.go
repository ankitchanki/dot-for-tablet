package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"dot/internal/document"
	"dot/internal/pdf"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

type studyOCR struct {
	open, cancelButton, save, retry widget.Clickable
	editor                          widget.Editor
	owner                           *document.Document
	page                            *document.Page
	anchor                          document.StudyLink
	first                           f32.Point
	pickingSecond                   bool
	pick                            byte
	stage                           uint8 // 1 select, 2 recognize, 3 review or retry
	problem                         string
	cancel                          context.CancelFunc
	epoch                           uint64
}

func (s *studyOCR) close() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.epoch++
	s.stage = 0
	s.owner, s.page = nil, nil
	s.pickingSecond = false
	s.problem = ""
	s.editor = widget.Editor{}
}
func (a *App) startStudyOCR(g C) {
	if !studyOCRAvailable() {
		return
	}
	if a.pane != nil && !a.pageNotesActive() {
		a.notify("Close Split View first.")
		return
	}
	p := a.doc.Pages[a.cv.Current()]
	if p.Background.Type != "pdf" || p.Background.PDFPath == "" {
		return
	}
	rel, ok := studyRelative(a.cfg.Dir(), a.path)
	if !ok {
		a.notify("Save this source to Dot's library first.")
		return
	}
	s := &a.studyLinks.ocr
	s.close()
	s.editor = widget.Editor{MaxLen: 2400}
	s.owner, s.page, s.stage = a.doc, p, 1
	s.anchor = document.StudyLink{Path: rel, Anchor: document.StudyAnchor{Page: a.cv.Current(), PageID: p.ID}}
	a.showMenu = false
	g.Execute(op.InvalidateCmd{})
}

func studyOCRBox(pt, end f32.Point) [4]float32 {
	return [4]float32{min(pt.X, end.X), min(pt.Y, end.Y), max(pt.X, end.X), max(pt.Y, end.Y)}
}

func studyOCRCrop(bounds image.Rectangle, w, h float32, b [4]float32) image.Rectangle {
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	x := func(n float32) float64 { return float64(n) / float64(w) * float64(bounds.Dx()) }
	y := func(n float32) float64 { return float64(n) / float64(h) * float64(bounds.Dy()) }
	return image.Rect(int(math.Floor(x(b[0]))), int(math.Floor(y(b[1]))), int(math.Ceil(x(b[2]))), int(math.Ceil(y(b[3])))).Add(bounds.Min).Intersect(bounds)
}

func renderStudyOCR(ctx context.Context, path string, page int, w, h float32, box [4]float32) (image.Image, error) {
	dpi := min(210, int(72*math.Sqrt(6_000_000/float64(w)/float64(h))))
	if dpi < 48 {
		return nil, errors.New("This page is too large for local OCR.")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pageImage, err := pdf.Render(path, page, dpi)
	if err != nil {
		return nil, errors.New("Couldn't render the source PDF page.")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r := studyOCRCrop(pageImage.Bounds(), w, h, box)
	if r.Dx() < 8 || r.Dy() < 8 {
		return nil, errors.New("Choose a larger text region.")
	}
	return pageImage.SubImage(r), nil
}

func (a *App) readStudyOCR(g C, box [4]float32) {
	s := &a.studyLinks.ocr
	if box[2]-box[0] < 6 || box[3]-box[1] < 6 {
		s.problem = "Choose a larger region."
		s.pickingSecond = false
		return
	}
	p, owner, epoch := s.page, s.owner, s.epoch
	path, idx, w, h := p.Background.PDFPath, p.Background.PDFPage, p.Width, p.Height
	s.anchor.Anchor.Box = box
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	s.cancel = cancel
	s.stage, s.problem = 2, ""
	root := a.cfg.Dir()
	a.async(func() func() {
		defer cancel()
		img, err := renderStudyOCR(ctx, path, idx, w, h, box)
		var result string
		if err == nil {
			result, err = runStudyOCR(ctx, img, root)
		}
		result = strings.TrimSpace(result)
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil && result == "" {
			err = errors.New("No text was recognised. Try a tighter, clearer selection.")
		}
		if err == nil && (!utf8.ValidString(result) || utf8.RuneCountInString(result) > 2400) {
			err = errors.New("Select a smaller passage to review all recognised text.")
		}
		return func() {
			if s.epoch != epoch || a.doc != owner || a.home || s.stage != 2 {
				return
			}
			s.stage = 3
			if err != nil {
				s.problem = err.Error()
				return
			}
			s.editor.SetText(result)
		}
	})
	g.Execute(op.InvalidateCmd{})
}

func (a *App) studyOCRView(g C) {
	s := &a.studyLinks.ocr
	if a.doc != s.owner || a.home || a.cv.Current() != s.anchor.Anchor.Page || pIndex(a.doc, s.page) != s.anchor.Anchor.Page {
		s.close()
		return
	}
	if s.cancelButton.Clicked(g) {
		s.close()
		g.Execute(key.FocusCmd{})
		g.Execute(op.InvalidateCmd{})
		return
	}
	if s.stage == 1 {
		for {
			evt, ok := g.Event(pointer.Filter{Target: &s.pick, Kinds: pointer.Press})
			if !ok {
				break
			}
			ev := evt.(pointer.Event)
			local, on := a.cv.StudyPoint(s.page, ev.Position)
			if !on {
				continue
			}
			if !s.pickingSecond {
				s.first, s.pickingSecond, s.problem = local, true, ""
				g.Execute(op.InvalidateCmd{})
				continue
			}
			a.readStudyOCR(g, studyOCRBox(s.first, local))
			break
		}
	}
	if s.stage == 1 {
		c := clip.Rect{Max: g.Constraints.Max}.Push(g.Ops)
		event.Op(g.Ops, &s.pick)
		pointer.CursorCrosshair.Add(g.Ops)
		c.Pop()
		at(g, layout.N, layout.Inset{Top: 52}, func(x C) D {
			return card(x, func(x C) D {
				msg := "Tap one corner of the text region"
				if s.pickingSecond {
					msg = "Tap the opposite corner"
				}
				if s.problem != "" {
					msg = s.problem
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(x,
					layout.Rigid(func(x C) D { return a.text(x, msg, cText, 13) }),
					layout.Rigid(func(x C) D { return a.chip(x, &s.cancelButton, "Cancel", false) }))
			})
		})
		return
	}
	if s.retry.Clicked(g) && s.stage == 3 {
		s.stage, s.problem, s.pickingSecond = 1, "", false
		s.editor.SetText("")
		g.Execute(key.FocusCmd{})
		g.Execute(op.InvalidateCmd{})
		return
	}
	if s.save.Clicked(g) && s.stage == 3 && s.problem == "" {
		value := strings.TrimSpace(s.editor.Text())
		if value != "" {
			p, target := s.page, s.anchor
			s.close()
			g.Execute(key.FocusCmd{})
			a.openPDFPageNotesThen(p, func(q *App) {
				if !q.cv.AddStudyExcerpt(value, target) {
					a.notify("This notes page has no room. Make space and retry.")
				}
			})
			return
		}
	}
	screen := image.Rectangle{Max: g.Constraints.Max}
	paint.FillShape(g.Ops, color.NRGBA{A: 98}, clip.Rect(screen).Op())
	block(g, screen, 0)
	at(g, layout.Center, layout.Inset{Left: 8, Right: 8}, func(x C) D {
		x.Constraints.Min = image.Point{}
		x.Constraints.Max.X = min(x.Constraints.Max.X, x.Dp(440))
		return card(x, func(x C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(x,
				layout.Rigid(func(x C) D { return a.text(x, "Recognise PDF region", cText, 18) }),
				layout.Rigid(func(x C) D {
					if s.stage == 2 {
						return a.text(x, "Reading Hindi and English on this device…", cMuted, 13)
					}
					if s.problem != "" {
						return a.text(x, s.problem, cDanger, 13)
					}
					return a.text(x, "Review and edit before adding to linked notes.", cMuted, 13)
				}),
				layout.Rigid(func(x C) D {
					if s.stage != 3 || s.problem != "" {
						return D{}
					}
					x.Constraints.Max.Y = min(x.Constraints.Max.Y, x.Dp(190))
					return studyField(a, x, &s.editor, "Recognised text")
				}),
				layout.Rigid(func(x C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(x,
						layout.Rigid(func(x C) D { return a.chip(x, &s.cancelButton, "Cancel", false) }),
						layout.Rigid(func(x C) D {
							if s.stage != 3 {
								return D{}
							}
							return a.chip(x, &s.retry, "Choose region again", false)
						}),
						layout.Rigid(func(x C) D {
							if s.stage != 3 || s.problem != "" {
								return D{}
							}
							return a.chip(x, &s.save, "Add to notes", true)
						}))
				}))
		})
	})
}

package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/settings"
	"dot/internal/update"
)

type tabletFeatureGuideState struct {
	open                                      bool
	welcomeOpen, welcomeDismiss, settingsOpen widget.Clickable
	done, outside                             widget.Clickable
	list                                      widget.List
}

type featureGuideSection struct{ title, body string }

func tabletFeatureSections() []featureGuideSection {
	ocr := "OCR is available only in OCR-enabled builds. Regular builds can still annotate scans and attach manually written notes."
	if studyOCRAvailable() {
		ocr = "More → OCR region to page notes: select a small printed Hindi or English region, review the text, and save a linked excerpt. It runs offline and does not search existing handwriting."
	}
	return []featureGuideSection{
		{"Find and read a file", "Use Library search or #tags, and Continue reading to return to your last PDF. Open a PDF from Library or Android Files. One finger pans; two pinch to zoom. A new PDF fits the screen; reopening remembers your position and zoom. Use the page strip or the PDF’s built-in outline to navigate."},
		{"Take notes while reading", "Tap the page-notes icon for that PDF page’s writing sheet. Wide view shows both; try the writable margin button and drag its divider. In narrow view, use the named tabs. Stickies can be moved or previewed by holding a compatible stylus above one; tap to edit, or link it to a selectable PDF word. More has study links and source excerpts."},
		{"Write and use PenDock", "Use your stylus for ink. A two-finger tap undoes; a three-finger tap redoes. In Settings → Writing & S Pen, PenDock is optional: choose Preview to try its controls before turning it on. Drag the grip to move the dock. Press the S Pen side button twice while hovering to open quick tools near the tip, if Android delivers both presses. The edge dock fades while you write. Under Writing & S Pen you can adjust Pressure sensitivity and Stabiliser; there is no separate calibration step. The Pen to Text editor requires a compatible Android 14+ keyboard for handwriting; typing is available without it. It does not convert saved ink."},
		{"Organize chapters and layers", "Use the page navigation panel to add personal chapters or subchapters. Layers in the reader lets you add or hide a layer and choose where to write. By default, the eraser changes only the active layer. Hidden layers are kept in the notebook and omitted from PDF export; hiding isn’t redaction."},
		{"Import and export files", "Open PDFs and use the notebook menu to insert images. Compatible PDF and image drops work in split screen. Self-contained UTF-8 HTML (up to 8 MiB) opens read-only without scripts or remote content. DRM-free EPUB and macro-free DOCX open as local, read-only reading copies; EPUB supports embedded PNG, JPEG and GIF. In the formatted reader, tap Auto-scroll to choose a speed; tap the page or pause to stop. Markdown/TXT (up to 1 MiB, 300 pages) become separate editable notebooks. In More → Export → PDF, choose all, current, or a page range and the picture quality. More → Export → Markdown or HTML only includes visible typed text, not ink or the original imported HTML. Keep .dott if you want to edit later."},
		{"Back up your work", "Settings → Your data → Back up notebooks makes a local ZIP with notebooks and page notes. Verify backup checks the ZIP without restoring or changing anything. Backups do not sync devices or include separately linked external files."},
		{"OCR pilot", ocr},
		{"Diagnostics", "Only test builds with diagnostics enabled show recording tools under Settings → About. They’re optional and do not upload automatically. Using this guide does not start a recording."},
	}
}

func (a *App) offerTabletFeatureGuide() bool {
	return touchUI && !a.isPane && !a.featureGuide.open && !a.cfg.TabletGuideSeen && !a.cfg.HomeTourDone && !a.cfg.TourDone
}

func (a *App) markTabletGuideSeen() {
	if a.cfg.TabletGuideSeen {
		return
	}
	if !a.cfg.HomeTourDone && !a.cfg.TourDone && a.cfg.NotesSeen == "" {
		a.cfg.NotesSeen = update.Version
	}
	a.cfg.TabletGuideSeen = true
	if err := settings.Save(a.collectSettings()); err != nil {
		a.notify("Couldn't save the guide preference.")
	}
}

func (a *App) openTabletFeatureGuide() {
	a.markTabletGuideSeen()
	a.featureGuide.open, a.featureGuide.list = true, widget.List{}
	a.redraw()
}

// First run is a normal Library card. It never blocks Open, New or drawing.
func (a *App) tabletFeatureWelcome(gtx C) D {
	s := &a.featureGuide
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx C) D {
		r := op.Record(gtx.Ops)
		d := layout.UniformInset(10).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.text(gtx, "New to dot for tablet?", cText, 16) }),
				layout.Rigid(layout.Spacer{Height: 3}.Layout),
				layout.Rigid(func(gtx C) D { return a.text(gtx, "Get oriented, or start a notebook now.", cMuted, 13) }),
				layout.Rigid(layout.Spacer{Height: 8}.Layout),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.welcomeOpen, gHelp, "Feature guide", true) }),
						layout.Rigid(layout.Spacer{Width: 6}.Layout),
						layout.Rigid(func(gtx C) D {
							return a.flatButton(gtx, &s.welcomeDismiss, gClose, "Not now", false)
						}),
					)
				}),
			)
		})
		contents := r.Stop()
		paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}, gtx.Dp(10)).Op(gtx.Ops))
		contents.Add(gtx.Ops)
		d.Size.X = gtx.Constraints.Max.X
		return d
	})
}

// A deliberate open shows one scrollable guide, with no slides or animation.
// The fixed header keeps Close reachable in narrow and short windows.
func (a *App) showTabletFeatureGuide(gtx C) {
	s := &a.featureGuide
	if !s.open {
		return
	}
	_, escape := gtx.Event(key.Filter{Name: key.NameEscape})
	if escape || s.done.Clicked(gtx) || s.outside.Clicked(gtx) {
		s.open = false
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	full := gtx.Constraints.Max
	s.outside.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{A: 150}, clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	in := gtx.Dp(12)
	w, h := min(full.X-2*in, gtx.Dp(570)), min(full.Y-2*in, gtx.Dp(630))
	if w < gtx.Dp(180) || h < gtx.Dp(60) {
		return
	}
	defer offset(gtx, (full.X-w)/2, (full.Y-h)/2).Pop()
	card := image.Rect(0, 0, w, h)
	block(gtx, card, 0) // clicking card content does not dismiss the guide
	surface(gtx, card, gtx.Dp(14))
	defer clip.Rect(card).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(card.Size())
	sections := tabletFeatureSections()
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 5, Left: 16, Right: 6}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						title := material.Body1(a.th, "Feature guide")
						title.TextSize, title.Font.Weight, title.Color, title.MaxLines = 20, font.SemiBold, cText, 1
						return title.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.done, gClose, "Close guide", false) }),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			s.list.Axis = layout.Vertical
			s.list.SetDirectDrag(true)
			return a.scroll(&s.list).Layout(gtx, len(sections), func(gtx C, i int) D {
				return layout.Inset{Top: 8, Bottom: 12, Left: 16, Right: 20}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							l := material.Body1(a.th, sections[i].title)
							l.TextSize, l.Font.Weight, l.Color = unit.Sp(15), font.SemiBold, cAccent
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(func(gtx C) D { return a.text(gtx, sections[i].body, cText, 14) }),
					)
				})
			})
		}),
		layout.Rigid(layout.Spacer{Height: 7}.Layout),
	)
}

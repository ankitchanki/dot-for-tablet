package ui

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

type tabletHomeActions struct {
	plus, cancel, create, importFile widget.Clickable
	menu                             bool
}

// Tablet Home has one horizontal destination row, no vertical navigation
// rail, and only one creation entry point.
func (a *App) tabletHomeNav(gtx C) D {
	h := &a.homeUI
	w := gtx.Constraints.Max.X
	ht := gtx.Dp(51)
	button := min(gtx.Dp(40), max(gtx.Dp(28), (w-gtx.Dp(16))/6-gtx.Dp(4)))
	r := image.Rect(0, 0, w, ht)
	paint.FillShape(gtx.Ops, previewWell, clip.Rect(r).Op())
	paint.FillShape(gtx.Ops, cardLine, clip.Rect(image.Rect(0, ht-1, w, ht)).Op())
	x := gtx.Dp(8)
	y := (ht - button) / 2
	labels := w >= gtx.Dp(560)
	page := a.homePage()
	click := func(k string, c *widget.Clickable, g glyph, name string, on, label bool) {
		t := offset(gtx, x, y)
		gtxCopy := gtx
		gtxCopy.Constraints = layout.Constraints{Max: image.Pt(max(button, w-x), button)}
		semantic.DescriptionOp(name).Add(gtx.Ops)
		var d D
		if label {
			d = a.flatButton(gtxCopy, c, g, name, on)
		} else {
			gtxCopy.Constraints = layout.Exact(image.Pt(button, button))
			d = c.Layout(gtxCopy, func(ctx C) D {
				semantic.Button.Add(ctx.Ops)
				semantic.DescriptionOp(name).Add(ctx.Ops)
				semantic.SelectedOp(on).Add(ctx.Ops)
				r := image.Rectangle{Max: image.Pt(button, button)}
				col := cText
				if on || c.Hovered() || c.Pressed() {
					fill := cSurface2
					if on {
						fill, col = cAccent, cWhite
					}
					paint.FillShape(ctx.Ops, fill, clip.UniformRRect(r, ctx.Dp(8)).Op(ctx.Ops))
				}
				isz := min(button-ctx.Dp(6), ctx.Dp(20))
				o := offset(ctx, (button-isz)/2, (button-isz)/2)
				g(ctx, isz, col)
				o.Pop()
				return D{Size: r.Max}
			})
		}
		t.Pop()
		if k != "" {
			h.geo[k] = image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+d.Size.X, y+d.Size.Y)}
		}
		x += max(button, d.Size.X) + gtx.Dp(4)
	}
	click("new", &h.tabletActions.plus, gAdd, "Create or import", h.tabletActions.menu, false)
	h.geo["open"], h.geo["pdf"] = h.geo["new"], h.geo["new"] // feature guide anchors
	click("notebooks", &h.navNotes, gSetup, "Notebooks", page == "notebooks", labels)
	click("templates", &h.navTemplates, homeTemplatesGlyph, "Templates", page == "templates", labels)
	if a.path != "" || a.doc != nil && !isEmpty(a.doc) {
		click("back", &h.backBtn, gUndo, "Back to notebook", false, false)
	}
	const avail = 2
	if remaining := w - gtx.Dp(8) - avail*(button+gtx.Dp(4)); remaining > x {
		x = remaining
	}
	theme, themeName := gSun, "Light theme"
	if lightTheme {
		theme, themeName = gMoon, "Dark theme"
	}
	click("theme", &h.themeBtn, theme, themeName, false, false)
	click("settings-shortcut", &h.navSettings, gSettings, "Settings", a.settingsUI.on, false)
	return D{Size: r.Max}
}

func (a *App) tabletHomeActionClicks(gtx C) bool {
	if !tabletHomePenPreview {
		return false
	}
	h := &a.homeUI
	t := &h.tabletActions
	if t.plus.Clicked(gtx) && !h.folderTools.edit {
		t.menu = !t.menu
		return true
	}
	if !t.menu {
		return false
	}
	if t.cancel.Clicked(gtx) {
		t.menu = false
		return true
	}
	if _, ok := gtx.Event(key.Filter{Focus: &t.cancel, Name: key.NameEscape}); ok {
		t.menu = false
		return true
	}
	if t.create.Clicked(gtx) {
		t.menu = false
		h.newBtn.Click()
		return false
	}
	if t.importFile.Clicked(gtx) {
		t.menu = false
		h.openBtn.Click()
		return false
	}
	return true
}

func (a *App) tabletHomeActionMenu(gtx C) {
	t := &a.homeUI.tabletActions
	if !tabletHomePenPreview || !t.menu {
		return
	}
	size := gtx.Constraints.Max
	// A textless dimmer catches clicks away without covering the page visually.
	t.cancel.Layout(gtx, func(g C) D {
		semantic.DescriptionOp("Close create or import menu").Add(g.Ops)
		return D{Size: size}
	})
	anchor := a.homeUI.geo["new"]
	x, y := max(gtx.Dp(10), min(anchor.Min.X, size.X-gtx.Dp(265))), anchor.Max.Y+gtx.Dp(5)
	w := max(1, min(gtx.Dp(255), size.X-x-gtx.Dp(10)))
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(w, max(0, size.Y-y))}
	p := offset(g, x, y)
	defer p.Pop()
	popup := recordWidget(g, func(g C) D {
		return layout.UniformInset(unit.Dp(5)).Layout(g, func(g C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(g,
				layout.Rigid(func(g C) D { return a.menuRow(g, &t.create, gAdd, "New notebook", "") }),
				layout.Rigid(func(g C) D { return a.menuRow(g, &t.importFile, gFolder, "Import file", "") }))
		})
	})
	radius := gtx.Dp(10)
	box := image.Rectangle{Max: image.Pt(w, popup.dims.Size.Y)}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 75}, clip.UniformRRect(box.Add(image.Pt(0, gtx.Dp(3))), radius).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(box, radius).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(box, radius).Path(gtx.Ops), Width: 1}.Op())
	popup.call.Add(gtx.Ops)
}

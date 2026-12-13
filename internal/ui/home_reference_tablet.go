package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/marks"
	"dot/internal/settings"
)

type tabletLibraryReference struct {
	active, compact, categories, addTag, dates, notebooks, folderBrowse                   bool
	format                                                                                string
	sidebar, collapse, library, category, tagAll, tagAdd, tagCancel, dateMenu, noteFilter widget.Clickable
	light, dark                                                                           widget.Clickable
	swatches                                                                              [3]widget.Clickable
	formats                                                                               [2]widget.Clickable
	folders, tagFiles                                                                     widget.List
}

var (
	refMenu     = iconGlyph(icons.NavigationMenu)
	refBolt     = iconGlyph(icons.ImageFlashOn)
	refPlay     = iconGlyph(icons.AVPlayArrow)
	refBack     = iconGlyph(icons.NavigationChevronLeft)
	refDown     = iconGlyph(icons.NavigationExpandMore)
	refUp       = iconGlyph(icons.NavigationExpandLess)
	refBook     = iconGlyph(icons.ActionBook)
	refFolder   = iconGlyph(icons.FileFolderOpen)
	refTag      = iconGlyph(icons.ActionLabelOutline)
	refBookmark = iconGlyph(icons.ActionBookmarkBorder)
)
var refAccents = []string{"peach", "sage", "lavender"}
var refSwatches = []uint32{0xf5c8aa, 0xb7d3b5, 0xc6b5dc}
var refAppearanceLabels = []string{"Peach appearance", "Green appearance", "Purple appearance"}

func libraryReferenceLayout(g C) bool {
	return tabletHomePenPreview && g.Constraints.Max.X >= g.Dp(825) && g.Constraints.Max.Y >= g.Dp(405) &&
		g.Constraints.Max.X*10 >= g.Constraints.Max.Y*12 && g.Constraints.Max.X <= g.Constraints.Max.Y*23/10
}
func referenceBrandTint(standard uint32) color.NRGBA {
	if accentName == "peach" || accentName == "sage" || accentName == "lavender" {
		return cAccent
	}
	return refLight(standard, cAccent)
}
func referenceCountSurface() color.NRGBA {
	if accentName == "peach" || accentName == "sage" || accentName == "lavender" {
		return cSurface2
	}
	return refLight(0xe9def1, cSurface2)
}
func referenceCountText() color.NRGBA {
	if accentName == "peach" || accentName == "sage" || accentName == "lavender" {
		return cText
	}
	return refLight(0x5e427b, cText)
}
func refLight(light uint32, dark color.NRGBA) color.NRGBA {
	if lightTheme {
		return rgb(light)
	}
	return dark
}
func refRect(g C, r image.Rectangle, rad int, fill, line color.NRGBA) {
	shape := clip.UniformRRect(r, rad)
	if fill.A != 0 {
		paint.FillShape(g.Ops, fill, shape.Op(g.Ops))
	}
	if line.A != 0 {
		paint.FillShape(g.Ops, line, clip.Stroke{Path: shape.Path(g.Ops), Width: 1}.Op())
	}
}
func (a *App) refLabel(g C, s string, sz float32, bold bool, col color.NRGBA) D {
	v := material.Body2(a.th, s)
	v.Color, v.TextSize, v.MaxLines = col, unit.Sp(sz), 1
	v.Font.Typeface = "Go"
	if bold {
		v.Font.Weight = font.SemiBold
	}
	return v.Layout(g)
}
func refAt(g C, x, y, w, h int, fn layout.Widget) D {
	if w <= 0 || h <= 0 {
		return D{}
	}
	defer offset(g, x, y).Pop()
	defer clip.Rect{Max: image.Pt(w, h)}.Push(g.Ops).Pop()
	g.Constraints = layout.Constraints{Max: image.Pt(w, h)}
	return fn(g)
}
func (a *App) refButton(g C, c *widget.Clickable, ico glyph, s, desc string, w, h int, on, outline bool) D {
	if w <= 0 || h <= 0 {
		return D{}
	}
	g.Constraints = layout.Exact(image.Pt(w, h))
	return c.Layout(g, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(desc).Add(g.Ops)
		semantic.SelectedOp(on).Add(g.Ops)
		fill, line := color.NRGBA{}, color.NRGBA{}
		if outline {
			fill, line = buttonBG, buttonLine
		}
		if on || c.Pressed() {
			fill = cSurface2
		} else if c.Hovered() {
			fill = cardHover
		}
		refRect(g, image.Rect(0, 0, w, h), g.Dp(8), fill, line)
		x := g.Dp(9)
		quick := c == &a.homeUI.newBtn || c == &a.homeUI.openBtn
		if quick && s != "" {
			b := g.Dp(29)
			y := (h - b) / 2
			fill := referenceBrandTint(0x9872c9)
			if c == &a.homeUI.openBtn {
				fill = refLight(0xd98b71, cAccent)
			}
			refRect(g, image.Rect(x, y, x+b, y+b), g.Dp(7), fill, color.NRGBA{})
			z := g.Dp(19)
			wx := x + (b-z)/2
			wy := y + (b-z)/2
			refAt(g, wx, wy, z, z, func(g C) D { ico(g, z, cWhite); return D{} })
			x += b + g.Dp(12)
		}
		if ico != nil && !quick {
			z := g.Dp(18)
			if s == "" {
				x = (w - z) / 2
			}
			refAt(g, x, (h-z)/2, z, z, func(g C) D { ico(g, z, cText); return D{Size: image.Pt(z, z)} })
			x += z + g.Dp(7)
		}
		if s != "" {
			refAt(g, x, max(0, (h-g.Sp(17))/2), w-x-g.Dp(4), h, func(g C) D { return a.refLabel(g, s, 14, false, cText) })
		}
		return D{Size: image.Pt(w, h)}
	})
}
func (a *App) referenceTheme(light bool, accent string) {
	if lightTheme == light && accentName == accent {
		return
	}
	accentName = accent
	applyTheme(light, a.th)
	a.cfg.Theme = themeName(light)
	a.cfg.Accent = accent
	if a.pane != nil {
		a.pane.cfg.Theme, a.pane.cfg.Accent = a.cfg.Theme, accent
	}
	if err := settings.Save(a.collectSettings()); err != nil {
		a.notify("Couldn’t save the appearance.")
	}
}
func (a *App) tabletLibraryReferenceClicks(g C) bool {
	h := &a.homeUI
	r := &h.reference
	if !r.active {
		return false
	}
	if r.addTag {
		if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
			r.addTag = false
			return true
		}
		if r.tagCancel.Clicked(g) {
			r.addTag = false
			return true
		}
		for _, n := range h.all {
			if n.refTagFile.Clicked(g) {
				r.addTag = false
				h.tagEdit = tagEdit{path: n.path, name: n.name}
				h.tagEdit.ed.SingleLine = true

				h.tagEdit.focus = true
				return true
			}
		}
		return true
	}
	if r.sidebar.Clicked(g) || r.collapse.Clicked(g) {
		r.compact = !r.compact
		return true
	}
	if r.light.Clicked(g) {
		a.referenceTheme(true, accentName)
		return true
	}
	if r.dark.Clicked(g) {
		a.referenceTheme(false, accentName)
		return true
	}
	for i := range r.swatches {
		if r.swatches[i].Clicked(g) {
			a.referenceTheme(lightTheme, refAccents[i])
			return true
		}
	}
	if r.library.Clicked(g) {
		a.openFolder(a.cfg.Dir())
		r.format, r.notebooks, r.folderBrowse = "", false, false
		h.fileKinds.filter = libraryKindUnknown
		return true
	}
	if r.category.Clicked(g) {
		if r.compact {
			r.compact, r.categories = false, true
		} else {
			r.categories = !r.categories
		}
		return true
	}
	if a.homePage() == "notebooks" && r.categories {
		for i := range h.folderTools.filters {
			if !h.folderTools.filters[i].Clicked(g) {
				continue
			}
			a.openFolder(a.cfg.Dir())
			r.notebooks, r.folderBrowse, r.format = false, true, ""
			h.folderTools.filter = i
			return true
		}
	}
	if r.noteFilter.Clicked(g) {
		r.notebooks = !r.notebooks
		r.format = ""
		h.fileKinds.filter = libraryKindUnknown
		h.list.Position = layout.Position{}
		return true
	}
	if r.tagAll.Clicked(g) {
		h.search.SetText("")
		h.list.Position = layout.Position{}
		return true
	}
	if r.tagAdd.Clicked(g) {
		r.addTag = true
		r.tagFiles.Position = layout.Position{}
		return true
	}
	if r.dateMenu.Clicked(g) {
		r.dates = !r.dates
		return true
	}
	for i, e := range []string{"doc", "epub"} {
		if r.formats[i].Clicked(g) {
			r.notebooks = false
			if r.format == e {
				r.format = ""
			} else {
				r.format = e
			}
			h.fileKinds.filter = libraryKindUnknown
			h.list.Position = layout.Position{}
			return true
		}
	}
	return false
}
func tabletReferenceMatches(n *noteInfo, filter string) bool {
	kind := strings.ToLower(filepath.Ext(n.path))
	if source := marks.Of(n.path).SourceKind; source != "" {
		kind = "." + strings.ToLower(source)
	}
	if filter == "doc" {
		return kind == ".docx" || kind == ".doc" || kind == ".md" || kind == ".markdown" || kind == ".html" || kind == ".htm"
	}
	return filter == "" || filter == "epub" && kind == ".epub"
}
func (a *App) referenceSidebar(g C, w, h, bar int) {
	u := &a.homeUI
	r := &u.reference
	paper, line := previewWell, cardLine
	refRect(g, image.Rect(0, 0, w, h), 0, paper, color.NRGBA{})
	refRect(g, image.Rect(w-1, 0, w, h), 0, line, color.NRGBA{})
	refRect(g, image.Rect(0, bar-1, w, bar), 0, line, color.NRGBA{})
	x := g.Dp(14)
	y := g.Dp(19)
	rowH := g.Dp(40)
	rowW := w - 2*x
	btn := func(x, y, w, h int, c *widget.Clickable, icon glyph, label, desc, geo string, on, border bool) {
		refAt(g, x, y, w, h, func(g C) D { return a.refButton(g, c, icon, label, desc, w, h, on, border) })
		if geo != "" {
			u.geo[geo] = image.Rect(x, y, x+w, y+h)
		}
	}
	btn(x, y, g.Dp(35), rowH, &r.sidebar, refMenu, "", "Toggle sidebar", "", false, false)
	if !r.compact {
		refAt(g, g.Dp(59), g.Dp(26), w-g.Dp(98), g.Dp(26), func(g C) D {
			z := g.Dp(21)
			refBook(g, z, referenceBrandTint(0x9374c7))
			return refAt(g, z+g.Dp(8), 0, g.Constraints.Max.X-z-g.Dp(8), g.Dp(25), func(g C) D { return a.refLabel(g, "dot for tablet", 14.5, true, cText) })
		})
		// The trailing chevron has its own hit region, sharing the same action.
		btn(w-g.Dp(40), g.Dp(24), g.Dp(25), g.Dp(26), &r.collapse, refBack, "", "Collapse sidebar", "", false, true)
	}
	label := func(s string) string {
		if r.compact {
			return ""
		}
		return s
	}
	section := func(y int, s string) {
		if !r.compact {
			refAt(g, x+g.Dp(7), y, rowW, g.Dp(18), func(g C) D { return a.refLabel(g, s, 12, false, cMuted) })
		}
	}
	section(g.Dp(96), "LIBRARY")
	btn(x, g.Dp(121), rowW, rowH, &r.library, refBook, label("Library"), "Library", "library", a.homePage() == "notebooks" && !r.notebooks && u.folderTools.filter == 0, false)
	btn(x, g.Dp(162), rowW, rowH, &u.navTemplates, homeTemplatesGlyph, label("Templates"), "Templates", "templates", a.homePage() == "templates", false)
	section(g.Dp(224), "FOLDERS")
	btn(x, g.Dp(249), rowW, rowH, &r.category, refFolder, label("Categories"), "Categories", "categories", r.categories, false)
	if !r.compact {
		chevron := refDown
		if r.categories {
			chevron = refUp
		}
		refAt(g, w-g.Dp(42), g.Dp(261), g.Dp(18), g.Dp(18), func(g C) D { chevron(g, g.Dp(18), cMuted); return D{} })
	}
	foot := max(g.Dp(290), h-g.Dp(114))
	if r.categories && !r.compact && a.homePage() == "notebooks" && foot > g.Dp(336) {
		r.folders.Axis = layout.Vertical
		folders := a.libraryFoldersShown()
		opts := [3]string{"All folders", "Books", "Categories"}
		visible := len(opts) + len(folders)
		refAt(g, x+g.Dp(12), g.Dp(291), rowW-g.Dp(12), foot-g.Dp(291), func(g C) D {
			return a.scroll(&r.folders).Layout(g, visible, func(g C, i int) D {
				ww := g.Constraints.Max.X
				if i < len(opts) {
					return a.refButton(g, &u.folderTools.filters[i], nil, opts[i], "Show "+opts[i], ww, g.Dp(38), r.folderBrowse && u.folderTools.filter == i, false)
				}
				f := folders[i-len(opts)]
				name := filepath.Base(f.path)
				return a.refButton(g, &f.click, gFolder, name, name, ww, g.Dp(36), false, false)
			})
		})
	}
	if foot >= h {
		return
	}
	refRect(g, image.Rect(0, foot, w, foot+1), 0, line, color.NRGBA{})
	btn(x, foot+g.Dp(7), rowW, rowH, &u.navSettings, gSettings, label("Settings"), "Settings", "settings-shortcut", a.settingsUI.on, false)
	if r.compact {
		icon, c, name := gSun, &r.light, "Light"
		if lightTheme {
			icon, c, name = gMoon, &r.dark, "Dark"
		}
		btn(x, foot+g.Dp(53), rowW, g.Dp(40), c, icon, "", name, "theme", false, true)
		return
	}
	y = foot + g.Dp(52)
	refRect(g, image.Rect(x, y, w-x, y+g.Dp(46)), g.Dp(10), cSurface, line)
	btn(x+g.Dp(10), y+g.Dp(7), g.Dp(35), g.Dp(32), &r.light, gSun, "", "Light appearance", "theme", lightTheme, false)
	btn(x+g.Dp(47), y+g.Dp(7), g.Dp(35), g.Dp(32), &r.dark, gMoon, "", "Dark appearance", "", !lightTheme, false)
	for i, c := range refSwatches {
		cx := x + g.Dp(unit.Dp(103+29*i))
		box := g.Dp(27)
		refAt(g, cx, y+g.Dp(9), box, box, func(g C) D {
			return r.swatches[i].Layout(g, func(g C) D {
				semantic.Button.Add(g.Ops)
				semantic.DescriptionOp(refAppearanceLabels[i]).Add(g.Ops)
				on := accentName == refAccents[i]
				semantic.SelectedOp(on).Add(g.Ops)
				ring := refLight(0xd9c7b6, cardLineHi)
				if on {
					ring = cAccent
				}
				refRect(g, image.Rect(3, 3, box-3, box-3), box/2, rgb(c), ring)
				return D{Size: image.Pt(box, box)}
			})
		})
	}
}

// A separate click target above the card: pinning must not open the note.
func (a *App) tabletLibraryPinRibbon(g C, n *noteInfo, w int, on bool) {
	size := g.Dp(41)
	defer offset(g, w-size-g.Dp(2), g.Dp(2)).Pop()
	g.Constraints = layout.Exact(image.Pt(size, size))
	n.pinBtn.Layout(g, func(g C) D {
		semantic.Button.Add(g.Ops)
		label := "Pin " + n.name
		if on {
			label = "Unpin " + n.name
		}
		semantic.DescriptionOp(label).Add(g.Ops)
		semantic.SelectedOp(on).Add(g.Ops)
		tint, edge := refLight(0xfefbf4, cSurface), refLight(0x77675b, cMuted)
		if n.pinBtn.Hovered() || n.pinBtn.Pressed() {
			tint = cSurface2
			edge = cAccent
		}
		if on {
			tint, edge = rgb(0xc73544), rgb(0x9e2232)
		}
		var path clip.Path
		path.Begin(g.Ops)
		x := float32(size) / 2
		half := float32(g.Dp(8))
		top, bottom, notch := float32(g.Dp(6)), float32(g.Dp(30)), float32(g.Dp(24))
		path.MoveTo(f32.Pt(x-half, top))
		path.LineTo(f32.Pt(x+half, top))
		path.LineTo(f32.Pt(x+half, bottom))
		path.LineTo(f32.Pt(x, notch))
		path.LineTo(f32.Pt(x-half, bottom))
		path.Close()
		shape := path.End()
		paint.FillShape(g.Ops, tint, clip.Outline{Path: shape}.Op())
		paint.FillShape(g.Ops, edge, clip.Stroke{Path: shape, Width: 1.15}.Op())
		return D{Size: image.Pt(size, size)}
	})
}

func (a *App) referencePill(g C, x, y, w, h int, label string, fill, text color.NRGBA) {
	refAt(g, x, y, w, h, func(g C) D {
		refRect(g, image.Rect(0, 0, w, h), h/2, fill, color.NRGBA{})
		g.Constraints = layout.Exact(image.Pt(w, h))
		return layout.Center.Layout(g, func(g C) D { return a.refLabel(g, label, 12, false, text) })
	})
}
func (a *App) referenceSearch(g C, x, y, w, h int) {
	u := &a.homeUI
	u.geo["search"] = image.Rect(x, y, x+w, y+h)
	refAt(g, x, y, w, h, func(g C) D {
		refRect(g, image.Rect(0, 0, w, h), g.Dp(9), buttonBG, buttonLine)
		sz := g.Dp(16)
		refAt(g, g.Dp(13), (h-sz)/2, sz, sz, func(g C) D { gSearch(g, sz, cMuted); return D{} })
		fieldW := w - g.Dp(100)
		refAt(g, g.Dp(36), g.Dp(7), fieldW, h-g.Dp(9), func(g C) D {
			ed := material.Editor(a.th, &u.search, "Search names or #tags")
			ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
			ed.Font.Typeface = "Go"
			if u.searchFocus {
				g.Execute(key.FocusCmd{Tag: &u.search})
				u.search.SetCaret(u.search.Len(), 0)
				u.searchFocus = false
			}
			return ed.Layout(g)
		})
		bw, bh := g.Dp(65), g.Dp(25)
		refAt(g, w-bw-g.Dp(7), (h-bh)/2, bw, bh, func(g C) D {
			return a.refButton(g, &u.contentSearch.start, nil, "In files", "Search inside files", bw, bh, true, false)
		})
		return D{Size: image.Pt(w, h)}
	})
}
func (a *App) referenceCard(g C, w, h int, icon glyph, name string, body func(C, int, int)) {
	r := image.Rect(0, 0, w, h)
	rr := g.Dp(16)
	refRect(g, r.Add(image.Pt(0, g.Dp(3))), rr, refLight(0xeee6da, cShadow), color.NRGBA{})
	refRect(g, r, rr, cardBG, cardLine)
	i := g.Dp(18)
	pad := g.Dp(17)
	refAt(g, pad, g.Dp(18), i, i, func(g C) D { icon(g, i, cText); return D{} })
	refAt(g, pad+g.Dp(26), g.Dp(16), w-2*pad-g.Dp(26), g.Dp(23), func(g C) D { return a.refLabel(g, name, 16, true, cText) })
	refAt(g, pad, g.Dp(53), w-2*pad, h-g.Dp(64), func(g C) D { body(g, g.Constraints.Max.X, g.Constraints.Max.Y); return D{} })
}
func refTagColor(s string) (fill, col color.NRGBA) {
	switch strings.ToLower(s) {
	case "exam":
		return refLight(0xfbe0cb, cSurface2), refLight(0x663d24, cText)
	case "personal":
		return refLight(0xd8e6cf, cSurface2), refLight(0x334a35, cText)
	case "all":
		return refLight(0xf1cbb3, cSurface2), refLight(0x573a29, cText)
	case "study":
		return refLight(0xd8e5ed, cSurface2), refLight(0x214a60, cText)
	default:
		hue := tagHue(s)
		return blend(refLight(0xfaf7f2, cardBG), hue, 0.16), hue
	}
}
func (a *App) referenceTagChip(g C, c *widget.Clickable, tag string, size float32, on bool) D {
	g.Constraints.Min = image.Point{}
	return c.Layout(g, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.SelectedOp(on).Add(g.Ops)
		label := tag
		if tag != "All" {
			label = "#" + tag
		}
		semantic.DescriptionOp("Filter " + label).Add(g.Ops)
		m := recordWidget(g, func(g C) D {
			pad := unit.Dp(4)
			if size >= 14 {
				pad = 6
			}
			return layout.Inset{Left: 9, Right: 9, Top: pad, Bottom: pad}.Layout(g, func(g C) D { _, col := refTagColor(tag); return a.refLabel(g, label, size, false, col) })
		})
		fill, _ := refTagColor(tag)
		line := color.NRGBA{}
		if on && tag != "All" || c.Hovered() {
			line = cAccent
		}
		refRect(g, image.Rectangle{Max: m.dims.Size}, m.dims.Size.Y/2, fill, line)
		m.call.Add(g.Ops)
		return m.dims
	})
}
func (a *App) referenceTags(g C, w, h int, query string) {
	u := &a.homeUI
	r := &u.reference
	if u.tagBtns == nil {
		u.tagBtns = map[string]*widget.Clickable{}
	}
	chips := []layout.Widget{}
	tags := a.libraryTags()
	slices.SortStableFunc(tags, func(a, b tagCount) int {
		rank := func(s string) int {
			switch s {
			case "exam":
				return 0
			case "personal":
				return 1
			case "study":
				return 2
			}
			return 3
		}
		return rank(a.tag) - rank(b.tag)
	})
	for _, t := range tags[:min(len(tags), 4)] {
		tag := t.tag
		if u.tagBtns[tag] == nil {
			u.tagBtns[tag] = new(widget.Clickable)
		}
		chips = append(chips, func(g C) D { return a.referenceTagChip(g, u.tagBtns[tag], tag, 14, query == "#"+tag) })
	}
	chips = append(chips, func(g C) D { return a.referenceTagChip(g, &r.tagAll, "All", 14, query == "") })
	if len(chips) > 5 {
		chips = append(chips[:4], chips[len(chips)-1])
	}
	bw, bh := min(w, g.Dp(102)), g.Dp(31)
	first := min(2, len(chips))
	refAt(g, 0, 0, w, g.Dp(34), func(g C) D { return flowGap(g, 8, chips[:first]...) })
	if first < len(chips) {
		refAt(g, 0, g.Dp(38), w, g.Dp(34), func(g C) D { return flowGap(g, 8, chips[first:]...) })
	}
	refAt(g, 0, h-bh-g.Dp(5), w, bh, func(g C) D {
		return a.refButton(g, &r.tagAdd, gAdd, "Add tag", "Tag a saved file", bw, bh, false, true)
	})
}
func (a *App) referenceThumb(g C, n *noteInfo, r image.Rectangle) {
	defer clip.UniformRRect(r, g.Dp(6)).Push(g.Ops).Pop()
	paint.Fill(g.Ops, refLight(0xfffdfa, cardBG))
	if n.thumbSize.X < 1 || n.thumbSize.Y < 1 {
		return
	}
	s := min(float32(r.Dx())/float32(n.thumbSize.X), float32(r.Dy())/float32(n.thumbSize.Y))
	x := float32(r.Min.X) + (float32(r.Dx())-s*float32(n.thumbSize.X))/2
	y := float32(r.Min.Y) + (float32(r.Dy())-s*float32(n.thumbSize.Y))/2
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(x, y))).Push(g.Ops).Pop()
	t := n.thumb
	t.Filter = paint.FilterLinear
	t.Add(g.Ops)
	paint.PaintOp{}.Add(g.Ops)
}
func (a *App) referenceResume(g C, w, h int) {
	u := &a.homeUI
	n := a.continueReadingNote()
	u.continuePath = ""
	if n == nil {
		a.refLabel(g, "Recently opened notebooks appear here.", 14, false, cMuted)
		return
	}
	u.continuePath = n.path
	pic := g.Dp(82)
	a.referenceThumb(g, n, image.Rect(0, 0, pic, h))
	refRect(g, image.Rect(0, 0, pic, h), g.Dp(7), color.NRGBA{}, refLight(0xeadfd0, cardLine))
	x := pic + g.Dp(16)
	if w-x < g.Dp(50) {
		return
	}
	refAt(g, x, 0, w-x, g.Dp(24), func(g C) D { return a.refLabel(g, n.name, 16, true, cText) })
	refAt(g, x, g.Dp(22), w-x, g.Dp(18), func(g C) D { return a.refLabel(g, "Updated "+noteMeta(n), 12, false, cMuted) })
	page, total := marks.Of(n.path).View.Page, n.pages
	if total > 0 {
		page = min(max(1, page), total)
		track := image.Rect(x, g.Dp(46), w, g.Dp(54))
		refRect(g, track, track.Dy()/2, refLight(0xebe0d2, trackBG), color.NRGBA{})
		track.Max.X = x + track.Dx()*page/total
		refRect(g, track, track.Dy()/2, referenceBrandTint(0xcdb69b), color.NRGBA{})
		refAt(g, x, g.Dp(58), w-x, g.Dp(18), func(g C) D {
			return a.refLabel(g, fmt.Sprintf("Page %d of %d (%d%% through)", page, total, page*100/total), 12, false, cMuted)
		})
	}
	bw, bh := min(w-x, g.Dp(160)), g.Dp(29)
	refAt(g, x, h-bh, bw, bh, func(g C) D {
		return a.refButton(g, &u.continueBtn, refPlay, "Resume Reading", "Continue reading "+n.name, bw, bh, false, true)
	})
}

func (a *App) referenceLibraryMain(g C, shown []*noteInfo, query string) {
	u := &a.homeUI
	r := &u.reference
	w, h := g.Constraints.Max.X, g.Constraints.Max.Y

	dp := g.Dp
	pad, bar := dp(25), dp(75)
	line := cardLine
	refRect(g, image.Rect(0, bar-1, w, bar), 0, line, color.NRGBA{})
	a.referenceSearch(g, pad, dp(20), min(dp(334), w-2*pad), dp(36))
	if u.gallery && query == "" {
		refAt(g, pad, bar+dp(20), w-2*pad, h-bar-dp(20), func(g C) D {
			return a.scroll(&u.list).Layout(g, 2, func(g C, i int) D {
				if i == 0 {
					return a.refLabel(g, "Templates", 24, true, cText)
				}
				return a.homeGallery(g)
			})
		})
		return
	}
	cw := w - 2*pad
	if cw <= 0 {
		return
	}
	top := bar + dp(23)
	label := "Library"
	if r.folderBrowse {
		label = [3]string{"Folders", "Books", "Categories"}[max(0, min(2, u.folderTools.filter))]
	}
	if query != "" {
		label = "Search results"
	} else if a.homeDir() != filepath.Clean(a.cfg.Dir()) {
		label = filepath.Base(a.homeDir())
	}
	labelW := min(dp(210), cw/3)
	ld := refAt(g, pad, top, labelW, dp(37), func(g C) D { return a.refLabel(g, label, 24, true, cText) })
	count := len(u.all)
	if r.folderBrowse {
		count = len(a.libraryFoldersShown())
	}
	if r.notebooks {
		count = 0
		for _, n := range shown {
			switch strings.ToLower(filepath.Ext(n.path)) {
			case ".dott", ".ink", ".xopp", ".xoj":
				count++
			}
		}
	} else if query != "" || a.homeDir() != filepath.Clean(a.cfg.Dir()) {
		count = len(shown)
	}
	a.referencePill(g, pad+ld.Size.X+dp(9), top+dp(4), dp(56), dp(23), fmt.Sprintf("%d %s", count, func() string {
		if r.folderBrowse {
			return plural2(count, "folder", "folders")
		}
		return plural2(count, "file", "files")
	}()), referenceCountSurface(), referenceCountText())
	nw, nh := dp(79), dp(32)
	nx := w - pad - nw
	refAt(g, nx, top, nw, nh, func(g C) D {
		return a.refButton(g, &u.tabletActions.plus, gAdd, "New", "Create or import", nw, nh, u.tabletActions.menu, true)
	})
	u.geo["new"] = image.Rect(nx, top, nx+nw, top+nh)
	u.geo["open"], u.geo["pdf"] = u.geo["new"], u.geo["new"]
	if a.path != "" || a.doc != nil && !isEmpty(a.doc) {
		bx := nx - dp(42)
		refAt(g, bx, top, dp(35), nh, func(g C) D { return a.refButton(g, &u.backBtn, gUndo, "", "Back to notebook", dp(35), nh, false, true) })
	}
	if r.folderBrowse && query == "" {
		folders := a.libraryFoldersShown()
		y := bar + dp(78)
		bw, bh := dp(95), dp(34)
		refAt(g, w-pad-bw, y, bw, bh, func(g C) D {
			return a.refButton(g, &u.folderTools.action, gAdd, "Folder", "Create folder", bw, bh, false, true)
		})
		y += bh + dp(12)
		u.sel.grid = nil
		if len(folders) == 0 {
			refAt(g, pad, y, cw, dp(35), func(g C) D { return a.refLabel(g, "No matching folders yet.", 15, false, cMuted) })
			return
		}
		refAt(g, pad, y, cw, h-y, func(g C) D {
			return a.scroll(&u.list).Layout(g, len(folders), func(g C, i int) D { return a.folderRow(g, folders[i]) })
		})
		return
	}
	if r.notebooks {
		var matching []*noteInfo
		for _, n := range shown {
			switch strings.ToLower(filepath.Ext(n.path)) {
			case ".dott", ".ink", ".xopp", ".xoj":
				matching = append(matching, n)
			}
		}
		shown = matching
	}
	if r.format != "" {
		var matching []*noteInfo
		for _, n := range shown {
			if tabletReferenceMatches(n, r.format) {
				matching = append(matching, n)
			}
		}
		shown = matching
	}
	sidebarFiltered := u.folderTools.filter != 0
	dashboard := (query == "" || strings.HasPrefix(query, "#")) && !sidebarFiltered && a.homeDir() == filepath.Clean(a.cfg.Dir())
	if a.tourUI.on && a.tourUI.home {
		u.list.Position = layout.Position{}
	}
	var rows []layout.Widget
	if dashboard && query == "" && a.offerTabletFeatureGuide() {
		rows = append(rows, a.tabletFeatureWelcome)
	}
	if dashboard {
		rows = append(rows, func(g C) D {
			w, h := g.Constraints.Max.X, dp(184)
			gap := dp(17)
			small := min(dp(253), w*24/100)
			large := w - 2*gap - 2*small
			refAt(g, 0, 0, small, h, func(g C) D {
				a.referenceCard(g, small, h, refBolt, "Quick actions", func(g C, w, h int) {
					bh := min(dp(51), (h-dp(12))/2)
					a.refButton(g, &u.newBtn, gSetup, "New Notebook", "New Notebook", w, bh, false, true)
					refAt(g, 0, bh+dp(12), w, bh, func(g C) D {
						return a.refButton(g, &u.openBtn, gPDF, "Import PDF", "Import PDF or another file", w, bh, false, true)
					})
				})
				return D{}
			})
			refAt(g, small+gap, 0, small, h, func(g C) D {
				a.referenceCard(g, small, h, refTag, "Tags", func(g C, w, h int) { a.referenceTags(g, w, h, query) })
				return D{}
			})
			refAt(g, 2*(small+gap), 0, large, h, func(g C) D {
				a.referenceCard(g, large, h, refBookmark, "Continue reading", a.referenceResume)
				return D{}
			})
			return D{Size: image.Pt(w, h+dp(25))}
		})
	} else if sidebarFiltered || a.homeDir() != filepath.Clean(a.cfg.Dir()) {
		rows = append(rows, a.homePath)
		if fs := a.libraryFoldersShown(); len(fs) > 0 {
			for _, f := range fs {
				rows = append(rows, func(g C) D { return a.folderRow(g, f) })
			}
		}
	}
	rows = append(rows, func(g C) D {
		w := g.Constraints.Max.X
		a.refLabel(g, "Documents", 16, true, cText)
		y := dp(31)
		bh := dp(33)
		x := 0
		add := func(c *widget.Clickable, label string, width unit.Dp, on bool) {
			bw := dp(width)
			refAt(g, x, y, bw, bh, func(g C) D { return a.refButton(g, c, nil, label, label, bw, bh, on, true) })
			x += bw + dp(8)
		}
		add(&u.sortRecent, "Recent", 70, !u.byName && u.dateGroups.mode == "")
		add(&u.sortName, "A–Z", 49, u.byName)
		add(&u.fileKinds.buttons[1], "Ink notes", 84, u.fileKinds.filter == libraryKindInk)
		add(&u.fileKinds.buttons[3], "PDF notes", 89, u.fileKinds.filter == libraryKindPDFNotes)
		add(&r.formats[0], "Doc files", 80, r.format == "doc")
		add(&r.formats[1], "ePub", 58, r.format == "epub")
		bw := dp(91)
		refAt(g, w-bw, y, bw, bh, func(g C) D {
			return a.refButton(g, &u.folderTools.action, gAdd, "Folder", "Create folder", bw, bh, false, true)
		})
		refAt(g, w-dp(35), -dp(2), dp(35), bh, func(g C) D {
			return a.refButton(g, &r.dateMenu, refDown, "", "More document filters", dp(35), bh, r.dates, false)
		})
		extra := 0
		if r.dates || r.notebooks || u.dateGroups.mode != "" || u.fileKinds.filter == libraryKindPlainPDF {
			y += bh + dp(8)
			x = 0
			add(&r.noteFilter, "Notebooks", 92, r.notebooks)
			add(&u.dateGroups.month, "Month", 65, u.dateGroups.mode == "month")
			add(&u.dateGroups.date, "Date", 54, u.dateGroups.mode == "date")
			add(&u.fileKinds.buttons[2], "Plain PDFs", 90, u.fileKinds.filter == libraryKindPlainPDF)
			if u.fileKinds.filter != libraryKindUnknown || r.format != "" {
				add(&u.fileKinds.buttons[0], "All files", 70, false)
			}
			if u.dateGroups.filter != "" {
				add(&u.dateGroups.clear, "Clear date", 94, false)
			}
			extra = bh + dp(8)
		}
		if u.fileKinds.busy || u.fileKinds.partial {
			ty := y + bh + dp(3)
			message := "Some saved file types couldn’t be checked."
			if u.fileKinds.busy {
				message = "Checking saved file types…"
			}
			refAt(g, 0, ty, w-dp(93), dp(24), func(g C) D { return a.refLabel(g, message, 12, false, cMuted) })
			if !u.fileKinds.busy {
				refAt(g, w-dp(87), ty, dp(87), dp(28), func(g C) D {
					return a.refButton(g, &u.fileKinds.refresh, nil, "Check again", "Check file types again", dp(87), dp(28), false, true)
				})
			}
			extra += dp(30)
		}
		return D{Size: image.Pt(w, dp(84)+extra)}
	})
	cols, card, gap := referenceGridGeometry(cw, dp(159), dp(20))
	if a.cfg.CardSize == -1 {
		cols, card, gap = referenceGridGeometry(cw, dp(140), dp(20))
	}
	if a.cfg.CardSize == 1 {
		cols, card, gap = referenceGridGeometry(cw, dp(202), dp(20))
	}
	selec := &u.sel
	selec.grid = selec.grid[:0]
	selRow := -1
	if len(shown) == 0 {
		rows = append(rows, func(g C) D { return a.homeEmpty(g, query) })
	}
	for i := 0; i < len(shown); {
		end := len(shown)
		if mode := u.dateGroups.mode; mode != "" {
			id, txt := modifiedLibraryGroup(shown[i].mod, time.Local, mode)
			end = i + 1
			for end < len(shown) {
				k, _ := modifiedLibraryGroup(shown[end].mod, time.Local, mode)
				if k != id {
					break
				}
				end++
			}
			rows = append(rows, func(g C) D { return a.libraryDateGroupTitle(g, id, txt) })
		}
		for ; i < end; i += cols {
			row := shown[i:min(i+cols, end)]
			paths := make([]string, 0, len(row))
			for _, n := range row {
				paths = append(paths, n.path)
			}
			if slices.Contains(paths, selec.path) {
				selRow = len(rows)
			}
			selec.grid = append(selec.grid, paths)
			rows = append(rows, func(g C) D {
				for j, n := range row {
					x := j * (card + gap)
					cardOffset := offset(g, x, 0)
					a.noteCard(g, n, card)
					cardOffset.Pop()
				}
				return D{Size: image.Pt(cw, thumbHeight(card)+dp(75))}
			})
		}
	}
	if dashboard && len(u.folders) > 0 && query == "" {
		rows = append(rows, func(g C) D { return a.groupTitle(g, "Folders") })
		for _, f := range u.folders {
			rows = append(rows, func(g C) D { return a.folderRow(g, f) })
		}
	}
	if selec.show && selRow >= 0 {
		u.list.Position = layout.Position{First: selRow}
		selec.show = false
	}
	y := bar + dp(79)
	refAt(g, pad, y, cw, h-y, func(g C) D {
		g.Constraints = layout.Exact(image.Pt(cw, h-y))
		return a.scroll(&u.list).Layout(g, len(rows), func(g C, i int) D { return rows[i](g) })
	})
}
func referenceGridGeometry(avail, target, gap int) (cols, w, space int) {
	cols = max(1, (avail+gap)/(target+gap))
	return cols, min(target, max(1, (avail-(cols-1)*gap)/cols)), gap
}
func (a *App) tabletLibraryReferenceView(g C, shown []*noteInfo, query string) {
	u := &a.homeUI
	r := &u.reference
	size := g.Constraints.Max
	// Scale reference spacing at tablet widths; Android font scaling still applies.
	g = scaled(g, max(.70, min(1.08, float32(size.X)/float32(max(1, g.Dp(1344))))))
	paint.Fill(g.Ops, homeBG)
	side := g.Dp(232)
	if r.compact {
		side = g.Dp(63)
	}
	// Sidebar is fixed; only the document strip and its dashboard scroll.
	a.referenceSidebar(g, side, size.Y, g.Dp(75))
	refs := u.geo
	u.geo = map[string]image.Rectangle{}
	t := offset(g, side, 0)
	main := g
	main.Constraints = layout.Exact(image.Pt(size.X-side, size.Y))
	deferClip := clip.Rect{Max: main.Constraints.Max}.Push(g.Ops)
	a.referenceLibraryMain(main, shown, query)
	deferClip.Pop()
	t.Pop()
	for k, v := range u.geo {
		refs[k] = v.Add(image.Pt(side, 0))
	}
	u.geo = refs
}
func (a *App) referenceTagPicker(g C) {
	h := &a.homeUI
	r := &h.reference
	if !r.active || !r.addTag {
		return
	}
	size := g.Constraints.Max
	r.tagCancel.Layout(g, func(g C) D {
		semantic.DescriptionOp("Close tag picker").Add(g.Ops)
		paint.Fill(g.Ops, color.NRGBA{A: 70})
		return D{Size: size}
	})
	w, ht := min(g.Dp(425), size.X-g.Dp(22)), min(g.Dp(356), size.Y-g.Dp(20))
	refAt(g, (size.X-w)/2, (size.Y-ht)/2, w, ht, func(g C) D {
		block(g, image.Rectangle{Max: image.Pt(w, ht)}, 0)
		refRect(g, image.Rectangle{Max: image.Pt(w, ht)}, g.Dp(14), cSurface, cBorder)
		refAt(g, g.Dp(16), g.Dp(13), w-g.Dp(32), g.Dp(30), func(g C) D { return a.refLabel(g, "Choose a document to tag", 17, true, cText) })
		if len(h.all) == 0 {
			refAt(g, g.Dp(16), g.Dp(54), w-g.Dp(32), g.Dp(26), func(g C) D { return a.refLabel(g, "Create or import a document first.", 14, false, cMuted) })
		}
		r.tagFiles.Axis = layout.Vertical
		refAt(g, g.Dp(12), g.Dp(50), w-g.Dp(24), ht-g.Dp(60), func(g C) D {
			return a.scroll(&r.tagFiles).Layout(g, len(h.all), func(g C, i int) D {
				n := h.all[i]
				return a.refButton(g, &n.refTagFile, gTag, n.name, "Tag "+n.name, g.Constraints.Max.X, g.Dp(43), false, false)
			})
		})
		return D{Size: image.Pt(w, ht)}
	})
}

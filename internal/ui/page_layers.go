package ui

import (
	"fmt"
	"image"
	"strings"

	"dot/internal/canvas"
	"dot/internal/document"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type pageLayerPanel struct {
	page   *document.Page
	add    widget.Clickable
	layers map[*document.Layer]*layerRow
}
type layerRow struct{ selectLayer, visibility widget.Clickable }

var (
	gLayerEye    = iconGlyph(icons.ActionVisibility)
	gLayerEyeOff = iconGlyph(icons.ActionVisibilityOff)
)

func (a *App) pageLayerRows(p *document.Page) []layout.Widget {
	s := &a.pageLayers
	if s.page != p {
		*s = pageLayerPanel{page: p, layers: make(map[*document.Layer]*layerRow)}
	}
	rows := []layout.Widget{
		func(g C) D {
			if s.add.Clicked(g) {
				a.cv.AddWritingLayer()
			}
			return a.chip(g, &s.add, "+ Add layer", false)
		},
	}
	// Top of the drawing stack first. No dedicated permanent chrome.
	seen := make(map[*document.Layer]bool, len(p.Layers))
	for i := len(p.Layers) - 1; i >= 0; i-- {
		l := p.Layers[i]
		if l.IsPaper() {
			continue
		}
		seen[l] = true
		r := s.layers[l]
		if r == nil {
			r = &layerRow{}
			s.layers[l] = r
		}
		name := strings.TrimSpace(l.Name)
		if name == "" {
			if i == 0 || i == 1 && p.Layers[0].IsPaper() {
				name = "Ink"
			} else {
				name = fmt.Sprintf("Layer %d", i+1)
			}
		}
		rows = append(rows, func(g C) D {
			if r.selectLayer.Clicked(g) {
				a.cv.SelectWritingLayer(l)
			}
			if r.visibility.Clicked(g) {
				a.cv.ToggleWritingLayer(l)
			}
			return a.layoutPageLayer(g, p, l, r, name)
		})
	}
	for l := range s.layers {
		if !seen[l] {
			delete(s.layers, l)
		}
	}
	if len(seen) == 0 {
		rows = append(rows, func(g C) D { return a.text(g, "New marks will create an Ink layer.", cMuted, 12) })
	}
	return rows
}

func (a *App) layoutPageLayer(gtx C, p *document.Page, l *document.Layer, r *layerRow, name string) D {
	active := p.SelectedLayer() == l
	label, fg := name, cText
	if active {
		label += " · Writing"
	}
	if l.Hidden {
		label += " · Hidden"
		fg = cMuted
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(g C) D {
			return r.selectLayer.Layout(g, func(g C) D {
				semantic.Button.Add(g.Ops)
				semantic.DescriptionOp(label).Add(g.Ops)
				semantic.SelectedOp(active).Add(g.Ops)
				semantic.EnabledOp(!l.Hidden).Add(g.Ops)
				sz := image.Pt(g.Constraints.Max.X, g.Dp(42))
				g.Constraints = layout.Exact(sz)
				if active {
					paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: sz}, g.Dp(5)).Op(g.Ops))
				}
				return layout.W.Layout(g, func(g C) D {
					g.Constraints.Min.Y = 0
					return layout.Inset{Left: 8, Right: 6}.Layout(g, func(g C) D {
						text := material.Body2(a.th, label)
						text.Color, text.TextSize, text.MaxLines = fg, 13, 1
						return text.Layout(g)
					})
				})
			})
		}),
		layout.Rigid(func(g C) D {
			ic, action := gLayerEye, "Hide "+name
			if l.Hidden {
				ic, action = gLayerEyeOff, "Show "+name
			}
			if !canvas.CanToggleLayer(p, l) {
				return D{Size: image.Pt(g.Dp(42), g.Dp(42))}
			}
			return a.iconBtnFeedback(scaled(g, 42.0/36), &r.visibility, ic, false, action, false)
		}),
	)
}

package canvas

import (
	"fmt"
	"slices"

	"dot/internal/document"
)

// Layer editing is deliberately scoped to the current page. Refuse edits
// during a live gesture so a pen stroke cannot jump between layers.
func (c *Canvas) layerPage() *document.Page {
	if c.InputActive() || c.Doc == nil || len(c.Doc.Pages) == 0 {
		return nil
	}
	return c.Doc.Pages[c.Current()]
}

func (c *Canvas) AddWritingLayer() bool {
	p := c.layerPage()
	if p == nil {
		return false
	}
	names := make(map[string]bool, len(p.Layers))
	for _, l := range p.Layers {
		names[l.Name] = true
	}
	var name string
	for i := len(p.Layers) + 1; ; i++ {
		name = fmt.Sprintf("Layer %d", i)
		if !names[name] {
			break
		}
	}
	c.FinishText()
	c.ClearSelection()
	l := &document.Layer{Name: name, Active: true}
	batch := document.Batch{&document.SetLayers{Page: p, Old: p.Layers, New: append(slices.Clone(p.Layers), l)}}
	for _, other := range p.Layers {
		if other.Active {
			batch = append(batch, layerState(p, other, other.Hidden, false))
		}
	}
	c.History.Do(c.Doc, batch)
	return true
}

func (c *Canvas) SelectWritingLayer(l *document.Layer) bool {
	p := c.layerPage()
	if p == nil || !slices.Contains(p.Layers, l) || l.IsPaper() || l.Hidden || l == p.SelectedLayer() {
		return false
	}
	c.FinishText()
	c.ClearSelection()
	batch := document.Batch{}
	for _, other := range p.Layers {
		if active := other == l; other.Active != active {
			batch = append(batch, layerState(p, other, other.Hidden, active))
		}
	}
	c.History.Do(c.Doc, batch)
	return true
}

// CanToggleLayer prevents hiding the only writable layer and protects the
// preset paper from accidental visibility changes.
func CanToggleLayer(p *document.Page, l *document.Layer) bool {
	if l.IsPaper() {
		return false
	}
	if l.Hidden {
		return true
	}
	for _, other := range p.Layers {
		if other != l && !other.Hidden && !other.IsPaper() {
			return true
		}
	}
	return false
}

func (c *Canvas) ToggleWritingLayer(l *document.Layer) bool {
	p := c.layerPage()
	if p == nil || !slices.Contains(p.Layers, l) || !CanToggleLayer(p, l) {
		return false
	}
	c.FinishText()
	c.ClearSelection()
	c.History.Do(c.Doc, layerState(p, l, !l.Hidden, false))
	return true
}

func layerState(p *document.Page, l *document.Layer, hidden, active bool) *document.SetLayerState {
	return &document.SetLayerState{Page: p, Layer: l, OldHidden: l.Hidden, OldActive: l.Active, NewHidden: hidden, NewActive: active}
}

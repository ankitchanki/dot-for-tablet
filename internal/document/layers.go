package document

// SelectedLayer returns the visible writing layer without mutating the page.
// Imported and old files default to their highest visible non-paper layer.
func (p *Page) SelectedLayer() *Layer {
	var top *Layer
	for i := len(p.Layers) - 1; i >= 0; i-- {
		l := p.Layers[i]
		if l.Hidden || l.IsPaper() {
			continue
		}
		if l.Active {
			return l
		}
		if top == nil {
			top = l
		}
	}
	return top
}

// WritingLayer is used for all new page items, including pasted/imported
// items. It also repairs older or external pages without a writable layer.
func (p *Page) WritingLayer() *Layer {
	if l := p.SelectedLayer(); l != nil {
		return l
	}
	l := &Layer{}
	p.Layers = append(p.Layers, l)
	return l
}

// SetLayerState makes visibility and writing-target changes undoable without
// copying items or changing z-order.
type SetLayerState struct {
	Page                 *Page
	Layer                *Layer
	OldHidden, NewHidden bool
	OldActive, NewActive bool
}

func (c *SetLayerState) Apply(*Document)  { c.set(c.NewHidden, c.NewActive) }
func (c *SetLayerState) Revert(*Document) { c.set(c.OldHidden, c.OldActive) }
func (c *SetLayerState) set(hidden, active bool) {
	c.Layer.Hidden, c.Layer.Active = hidden, active
	c.Page.Touch()
}

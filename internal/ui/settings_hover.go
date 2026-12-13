package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// A separate passive tag avoids sharing a clickable's gesture recognizer.
// Hover changes only this transient paint state, never the selected category,
// focused control or saved Settings.
type settingsHoverTag struct {
	category bool
	row      settingsRowID
}

type settingsHoverState struct {
	target settingsHoverTag
	id     pointer.ID
}

func (s *settingsHoverState) over(gtx C, tag settingsHoverTag) bool {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel | pointer.Press})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if e.Source == pointer.Mouse && e.Buttons == 0 && !e.PenContact {
				s.target, s.id = tag, e.PointerID
			}
		case pointer.Press, pointer.Leave, pointer.Cancel:
			if s.target == tag && (e.PointerID == s.id || e.Kind != pointer.Leave) {
				*s = settingsHoverState{}
			}
		}
	}
	return s.target == tag
}

func settingsHoverArea(gtx C, tag settingsHoverTag, size image.Point) {
	p := pointer.PassOp{}.Push(gtx.Ops)
	c := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	c.Pop()
	p.Pop()
}

func paintSettingsHover(gtx C, size image.Point) {
	r := image.Rectangle{Max: size}.Inset(max(1, gtx.Dp(2)))
	if !r.Empty() {
		paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x19), clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	}
}

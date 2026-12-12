package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Scrim is a full-window dismissal surface for modal panels. It deliberately
// ignores clicks inside the panel: widgets inside the panel keep their own
// hit areas, and a row click can never be mistaken for "click outside".
type Scrim struct{}

// Clicked registers the scrim and reports whether the primary button was
// pressed outside panel. It draws no pixels; callers paint the dimming layer.
func (s *Scrim) Clicked(gtx layout.Context, panel image.Rectangle) bool {
	clicked := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || e.Kind != pointer.Press || !e.Buttons.Contain(pointer.ButtonPrimary) {
			continue
		}
		p := image.Pt(int(e.Position.X), int(e.Position.Y))
		if !p.In(panel) {
			clicked = true
		}
	}
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	area.Pop()
	return clicked
}

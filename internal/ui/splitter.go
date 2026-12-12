package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Splitter is a draggable vertical edge between two panes (the sidebar, the
// side panel). It owns a hit strip a few dp wide with a resize cursor, shows
// a small grip so the edge reads as draggable, and lights up while hovered or
// dragged.
//
// The hit strip is registered without an offset op, so pointer positions are
// in the caller's coordinates and stay stable while the edge moves.
type Splitter struct {
	Dragging bool
	hovered  bool
	pressX   float32
	startW   int
}

// Update handles pointer events. cur is the current width in dp; it returns
// the new width while dragging (sign: +1 when dragging right grows the pane,
// -1 when dragging left grows it) and whether a drag ended this frame.
func (s *Splitter) Update(gtx layout.Context, cur, sign int) (w int, changed, ended bool) {
	w = cur
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			s.hovered = true
		case pointer.Leave:
			s.hovered = false
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				s.Dragging = true
				s.pressX = e.Position.X
				s.startW = cur
			}
		case pointer.Drag:
			if s.Dragging {
				d := int((e.Position.X - s.pressX) / gtx.Metric.PxPerDp)
				w = s.startW + sign*d
				changed = true
			}
		case pointer.Release, pointer.Cancel:
			if s.Dragging {
				s.Dragging = false
				ended = true
			}
		}
	}
	return w, changed, ended
}

// Layout draws the edge at x between y0 and y1 and registers its hit strip.
func (r *Renderer) Splitter(gtx layout.Context, s *Splitter, x, y0, y1 int) {
	p := r.Theme.Palette
	hot := s.Dragging || s.hovered
	if hot {
		Fill(gtx, p.Accent, image.Rect(x-1, y0, x+1, y1))
	}
	// Grip: a short pill centred on the edge, visible at rest.
	gh, gw := gtx.Dp(28), gtx.Dp(4)
	cy := (y0 + y1) / 2
	grip := image.Rect(x-gw/2, cy-gh/2, x-gw/2+gw, cy+gh/2)
	col := Mix(p.Border, p.Muted, 0.35)
	if hot {
		col = p.Accent
	}
	RRect(gtx, col, grip, gw/2)
	half := gtx.Dp(4)
	area := clip.Rect(image.Rect(x-half, y0, x+half, y1)).Push(gtx.Ops)
	pointer.CursorColResize.Add(gtx.Ops)
	event.Op(gtx.Ops, s)
	area.Pop()
}

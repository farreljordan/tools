package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// Splitter is a draggable vertical edge between two panes (the sidebar, the
// side panel). It owns a hit strip several dp wide with a resize cursor, shows
// a small grip so the edge reads as draggable, and lights up while hovered or
// dragged.
//
// Windows reports pointer positions in physical pixels, while pane widths are
// stored in dp. The press therefore captures the current metric and the edge's
// pixel position; every drag is applied as a pixel delta and converted back to
// dp once, at the end. Nothing in the middle of a drag depends on a metric that
// could change (moving the window between monitors rescales dp, but must not
// rescale the distance already dragged).
//
// The hit strip is registered without an offset op, so pointer positions are
// in the caller's coordinates and stay stable while the edge moves.
type Splitter struct {
	Label    string
	Dragging bool
	// Min and Max bound the pane width in dp. 0 means unbounded. When a drag
	// hits a bound the press position is re-anchored to it, so moving back
	// moves the edge immediately instead of requiring the cursor to travel
	// through a dead zone.
	Min, Max int
	hovered  bool
	pressPx  float32
	startPx  float32
	pxPerDp  float32
	// pressScreen anchors the physical cursor at press time. Drag math uses
	// screen deltas on Windows, not the area-local event positions, because a
	// pane resize can change the area transform between the press and a move.
	pressScreen float32
	screenOK    bool
}

// screenPointerHook lets tests supply a deterministic physical cursor.
var screenPointerHook func() (x, y float32, ok bool)

func screenPosition() (x, y float32, ok bool) {
	if screenPointerHook != nil {
		return screenPointerHook()
	}
	return screenPointer()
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
			DebugPointer("splitter.press", e.Position.X, e.Position.Y, gtx.Metric.PxPerDp, "splitter", s.Label)
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				s.Dragging = true
				s.pressPx = e.Position.X
				s.screenOK = false
				if e.Source == pointer.Mouse {
					if sx, _, ok := screenPosition(); ok {
						s.pressScreen = sx
						s.screenOK = true
					}
				}
				// Capture the metric at press time. A DPI change in the middle
				// of a drag (moving between monitors) must not rescale the
				// amount already dragged.
				s.pxPerDp = gtx.Metric.PxPerDp
				if s.pxPerDp <= 0 {
					s.pxPerDp = 1
				}
				// Match the pixel width the layout actually draws (gtx.Dp
				// rounds), so the first drag frame does not jump by a pixel.
				s.startPx = float32(gtx.Dp(unit.Dp(cur)))
			}
		case pointer.Drag:
			DebugPointer("splitter.drag", e.Position.X, e.Position.Y, gtx.Metric.PxPerDp, "splitter", s.Label, "dragging", s.Dragging)
			if s.Dragging {
				dx := e.Position.X - s.pressPx
				if s.screenOK && e.Source == pointer.Mouse {
					if sx, _, ok := screenPosition(); ok {
						dx = sx - s.pressScreen
					}
				}
				px := s.startPx + float32(sign)*dx
				minPx, maxPx := float32(0), float32(0)
				if s.Min > 0 {
					minPx = float32(gtx.Dp(unit.Dp(s.Min)))
				}
				if s.Max > 0 {
					maxPx = float32(gtx.Dp(unit.Dp(s.Max)))
				}
				if minPx > 0 && px < minPx {
					px = minPx
					s.startPx, s.pressPx = px, e.Position.X
					if sx, _, ok := screenPosition(); ok {
						s.pressScreen = sx
					}
				}
				if maxPx > 0 && px > maxPx {
					px = maxPx
					s.startPx, s.pressPx = px, e.Position.X
					if sx, _, ok := screenPosition(); ok {
						s.pressScreen = sx
					}
				}
				w = int(px/s.pxPerDp + 0.5)
				DebugPointer("splitter.result", e.Position.X, e.Position.Y, s.pxPerDp, "splitter", s.Label, "width", w)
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
	// Grip: a short pill centred on the edge. At rest the edge is just the
	// pane's hairline; the resize cursor and this grip appear on approach.
	if hot {
		gh, gw := gtx.Dp(unit.Dp(28)), gtx.Dp(unit.Dp(4))
		cy := (y0 + y1) / 2
		RRect(gtx, p.Accent, image.Rect(x-gw/2, cy-gh/2, x-gw/2+gw, cy+gh/2), gw/2)
	}
	// A generous strip makes the edge easy to grab at 125/150% scaling while
	// the visible rule stays 1px. The cursor is registered on this same area,
	// so it wins over any cursor from the panes next to it.
	half := gtx.Dp(unit.Dp(8))
	area := clip.Rect(image.Rect(x-half, y0, x+half, y1)).Push(gtx.Ops)
	pointer.CursorColResize.Add(gtx.Ops)
	event.Op(gtx.Ops, s)
	if s.Label != "" {
		semantic.LabelOp(s.Label).Add(gtx.Ops)
	}
	area.Pop()
}

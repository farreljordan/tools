package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

const tooltipDelay = 450 * time.Millisecond

// Tooltip shows text under anchor (in the caller's coordinates) after the
// pointer has rested on c for a moment. It is drawn with op.Defer so it sits
// above everything else, and it takes no input. It is right-aligned to the
// anchor, which keeps it on screen for buttons at the window's right edge.
func (r *Renderer) Tooltip(gtx layout.Context, c *widget.Clickable, anchor image.Rectangle, text string) {
	if text == "" {
		return
	}
	if r.hoverAt == nil {
		r.hoverAt = map[*widget.Clickable]time.Time{}
	}
	if !c.Hovered() || c.Pressed() {
		delete(r.hoverAt, c)
		return
	}
	t0, ok := r.hoverAt[c]
	if !ok {
		t0 = gtx.Now
		r.hoverAt[c] = t0
	}
	if gtx.Now.Sub(t0) < tooltipDelay {
		gtx.Execute(op.InvalidateCmd{At: t0.Add(tooltipDelay)})
		return
	}
	th := r.Theme
	sz := r.Measure(gtx, text, th.Type.Small, false)
	padX, padY := gtx.Dp(8), gtx.Dp(5)
	w, h := sz.X+padX*2, sz.Y+padY*2
	x := anchor.Max.X - w
	if x < anchor.Min.X-w/2 {
		x = anchor.Min.X - w/2
	}
	y := anchor.Max.Y + gtx.Dp(6)
	m := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	rect := image.Rect(0, 0, w, h)
	RRect(gtx, th.Palette.Shadow, rect.Add(image.Pt(0, gtx.Dp(2))), gtx.Dp(6))
	Box(gtx, rect, gtx.Dp(6), th.Palette.PanelRaised, th.Palette.Border)
	ogtx := gtx
	ogtx.Constraints = layout.Exact(rect.Size())
	layout.Inset{Left: unit.Dp(8), Top: unit.Dp(5)}.Layout(ogtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return r.Label(gtx, text, th.Type.Small, th.Palette.Fg, false)
	})
	off.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

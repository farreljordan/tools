package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// EmptyState is the landing view shared by tools that are registered but not
// implemented yet. It proves a tool can be added and removed without touching
// the shell.
func (r *Renderer) EmptyState(gtx layout.Context, glyph, title, body string) layout.Dimensions {
	th := r.Theme
	full := gtx.Constraints.Max
	cardW := gtx.Dp(unit.Dp(460))
	if max := full.X - gtx.Dp(unit.Dp(48)); cardW > max {
		cardW = max
	}
	cardH := gtx.Dp(unit.Dp(230))
	if max := full.Y - gtx.Dp(unit.Dp(48)); cardH > max {
		cardH = max
	}
	card := image.Rect(
		(full.X-cardW)/2, (full.Y-cardH)/2,
		(full.X-cardW)/2+cardW, (full.Y-cardH)/2+cardH,
	)
	RRect(gtx, th.Palette.Panel, card, gtx.Dp(th.Radius))
	Border(gtx, th.Palette.Border, card, gtx.Dp(th.Radius), 1)

	func() {
		defer clip.Rect(card).Push(gtx.Ops).Pop()
		off := op.Offset(card.Min).Push(gtx.Ops)
		defer off.Pop()
		gtx.Constraints = layout.Exact(card.Size())
		layout.Inset{Top: unit.Dp(26), Bottom: unit.Dp(24), Left: unit.Dp(26), Right: unit.Dp(26)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = cardW - gtx.Dp(unit.Dp(52))
			gtx.Constraints.Max.X = cardW - gtx.Dp(unit.Dp(52))
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(unit.Dp(46))
					gtx.Constraints = layout.Exact(image.Pt(sz, sz))
					rect := image.Rectangle{Max: image.Pt(sz, sz)}
					RRect(gtx, th.Palette.PanelRaised, rect, gtx.Dp(10))
					Border(gtx, th.Palette.Border, rect, gtx.Dp(10), 1)
					defer clip.Rect(rect).Push(gtx.Ops).Pop()
					layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return r.Label(gtx, glyph, unit.Sp(18), th.Palette.AccentText, true)
					})
					return layout.Dimensions{Size: rect.Size()}
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, title, th.Type.Large, th.Palette.Fg, false)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return r.LabelMax(gtx, body, th.Type.Body, th.Palette.Muted, false, 3)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(unit.Dp(98))
					gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(unit.Dp(22))))
					pill := image.Rectangle{Max: image.Pt(w, gtx.Dp(unit.Dp(22)))}
					RRect(gtx, th.Palette.PanelRaised, pill, gtx.Dp(11))
					Border(gtx, th.Palette.Border, pill, gtx.Dp(11), 1)
					defer clip.Rect(pill).Push(gtx.Ops).Pop()
					layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return r.Label(gtx, "registered stub", th.Type.Micro, th.Palette.Faint, false)
					})
					return layout.Dimensions{Size: pill.Size()}
				}),
			)
		})
	}()
	return layout.Dimensions{Size: full}
}

package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// List lays out a scrolling list with the app's scrollbar on its right edge.
// The bar overlays the content, hides itself when everything fits, and can be
// dragged or clicked like any desktop scrollbar. Every scrolling list in the
// app goes through here so they look and behave the same as Raw's bar.
func (r *Renderer) List(gtx layout.Context, l *widget.List, n int, el layout.ListElement) layout.Dimensions {
	if l.Axis != layout.Vertical {
		l.Axis = layout.Vertical
	}
	p := r.Theme.Palette
	ls := material.List(r.Material, l)
	ls.Indicator.Color = Mix(p.Border, p.Muted, 0.45)
	ls.Indicator.HoverColor = p.Muted
	ls.Indicator.MinorWidth = 6
	ls.Indicator.CornerRadius = 3
	ls.Indicator.MajorMinLen = 28
	ls.Track.MinorPadding = 3
	return ls.Layout(gtx, n, el)
}

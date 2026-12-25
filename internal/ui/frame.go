package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
)

// Shared frame pieces. Every tool lays its screen out from these so bars,
// panels and strips have the same heights, colours and behaviour; a tool
// decides what goes in them.

// Frame metrics.
const (
	ToolbarH    unit.Dp = 46 // tool toolbar
	StatusH     unit.Dp = 28 // status bar at the bottom
	StripH      unit.Dp = 34 // header strip above a text pane
	PanelHeadH  unit.Dp = 46 // side panel tabs row
	SidePanelW          = 300
	SidePanelMn         = 204
)

// ToolbarItem is one control in a Toolbar.
type ToolbarItem struct {
	// Prio 0 is always shown; higher numbers drop first when space is short
	// (the tool keeps those actions reachable elsewhere, e.g. a menu).
	Prio  int
	Width int // natural width in px
	GapL  int // gap before it in px
	Draw  layout.Widget
}

// Toolbar draws the bar background and lays out left and right items,
// dropping the highest-priority-number items until everything fits. It
// returns the highest priority number still shown, so the tool can offer the
// dropped ones in a menu.
func (r *Renderer) Toolbar(gtx layout.Context, rect image.Rectangle, left, right []ToolbarItem) (shown int) {
	p := r.Theme.Palette
	Fill(gtx, p.Bg, rect)
	Fill(gtx, p.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	pad := gtx.Dp(12)
	avail := rect.Dx() - pad*2 - gtx.Dp(4)
	maxPrio := 0
	for _, it := range append(append([]ToolbarItem(nil), left...), right...) {
		maxPrio = max(maxPrio, it.Prio)
	}
	total := func(limit int) int {
		w := 0
		for _, it := range append(append([]ToolbarItem(nil), left...), right...) {
			if it.Prio <= limit {
				w += it.Width + it.GapL
			}
		}
		return w
	}
	for maxPrio > 0 && total(maxPrio) > avail {
		maxPrio--
	}
	row := func(items []ToolbarItem) []layout.FlexChild {
		var out []layout.FlexChild
		first := true
		for _, it := range items {
			if it.Prio > maxPrio {
				continue
			}
			it := it
			g := it.GapL
			if first {
				g = 0
			}
			first = false
			out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(float32(g) / gtx.Metric.PxPerDp)}.Layout(gtx, it.Draw)
			}))
		}
		return out
	}
	CenterRow(gtx, rect, unit.Dp(12), unit.Dp(12), func(gtx layout.Context) layout.Dimensions {
		children := row(left)
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
		}))
		children = append(children, row(right)...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
	return maxPrio
}

// ButtonItem is a ToolbarItem for a Button.
func (r *Renderer) ButtonItem(gtx layout.Context, prio, gapL int, c *widget.Clickable, st ButtonStyle) ToolbarItem {
	return ToolbarItem{Prio: prio, Width: r.ButtonWidth(gtx, st), GapL: gapL, Draw: func(gtx layout.Context) layout.Dimensions {
		return r.Button(gtx, c, st)
	}}
}

// GroupItem is a ToolbarItem for a joined Group of buttons.
func (r *Renderer) GroupItem(gtx layout.Context, prio, gapL int, compact bool, segs ...Segment) ToolbarItem {
	return ToolbarItem{Prio: prio, Width: r.GroupWidth(gtx, compact, segs...), GapL: gapL, Draw: func(gtx layout.Context) layout.Dimensions {
		return r.Group(gtx, compact, segs...)
	}}
}

// DividerItem is a thin vertical rule between toolbar groups.
func (r *Renderer) DividerItem(gtx layout.Context, prio, gapL int) ToolbarItem {
	return ToolbarItem{Prio: prio, Width: gtx.Dp(9), GapL: gapL, Draw: func(gtx layout.Context) layout.Dimensions {
		return r.VDivider(gtx, ControlCompactH)
	}}
}

// PanelHeader draws a side panel's background and its tabs row (segmented
// tabs on the left, a close button on the right) and returns the body area.
func (r *Renderer) PanelHeader(gtx layout.Context, tabs []Segment, active int, close *widget.Clickable, closeShortcut string) image.Rectangle {
	p := r.Theme.Palette
	size := gtx.Constraints.Max
	Fill(gtx, p.Panel, image.Rectangle{Max: size})
	headH := gtx.Dp(PanelHeadH)
	head := image.Rect(0, 0, size.X, headH)
	CenterRow(gtx, head, unit.Dp(12), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w := gtx.Constraints.Max.X
				d := r.Segmented(gtx, ControlCompactH, 0, active, tabs...)
				d.Size.X = w // push the close button to the edge
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if close == nil {
					return layout.Dimensions{}
				}
				return r.IconBtn(gtx, close, IconClose, "Hide panel", closeShortcut, 24, false)
			}),
		)
	})
	Fill(gtx, p.BorderSoft, image.Rect(0, headH-1, size.X, headH))
	return image.Rect(0, headH, size.X, size.Y)
}

// StatusBar draws the bottom bar's background and lays w out in it.
func (r *Renderer) StatusBar(gtx layout.Context, rect image.Rectangle, w layout.Widget) {
	p := r.Theme.Palette
	Fill(gtx, p.Rail, rect)
	Fill(gtx, p.BorderSoft, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+1))
	CenterRow(gtx, rect, unit.Dp(10), unit.Dp(12), w)
}

// Strip draws a pane's header strip (bottom rule) and lays w out in it.
func (r *Renderer) Strip(gtx layout.Context, rect image.Rectangle, w layout.Widget) {
	Fill(gtx, r.Theme.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	CenterRow(gtx, rect, unit.Dp(14), unit.Dp(10), w)
}

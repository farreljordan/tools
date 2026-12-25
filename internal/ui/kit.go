package ui

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/theme"
)

// Control metrics. Every interactive control in the app uses one of these two
// heights so rows of mixed controls line up on the same baseline.
const (
	ControlH        unit.Dp = 30
	ControlCompactH unit.Dp = 26
)

// Level is the tone of a status chip or toast.
type Level uint8

const (
	LevelInfo Level = iota
	LevelSuccess
	LevelWarning
	LevelError
)

// Region confines drawing and input to rect and resets minimum constraints to
// zero so child widgets lay out at their natural size instead of stretching to
// the entire region.
func Region(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Constraints{Max: rect.Size()}
	w(gtx)
	return layout.Dimensions{Size: rect.Size()}
}

// CenterBox lays out w with zero minimum constraints and centers the resulting
// natural bounds both horizontally and vertically inside size.
func CenterBox(gtx layout.Context, size image.Point, w layout.Widget) layout.Dimensions {
	defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: size}
	m := op.Record(gtx.Ops)
	dims := w(cgtx)
	call := m.Stop()
	dx := (size.X - dims.Size.X) / 2
	dy := (size.Y - dims.Size.Y) / 2
	if dx < 0 {
		dx = 0
	}
	if dy < 0 {
		dy = 0
	}
	off := op.Offset(image.Pt(dx, dy)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}

// CenterRow lays out a horizontal row inside rect with horizontal padding,
// stretching its width to the inner width while vertically centering its
// natural height inside rect.
func CenterRow(gtx layout.Context, rect image.Rectangle, padL, padR unit.Dp, w layout.Widget) layout.Dimensions {
	return Region(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		left := gtx.Dp(padL)
		right := gtx.Dp(padR)
		innerW := rect.Dx() - left - right
		if innerW < 0 {
			innerW = 0
		}
		h := rect.Dy()
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{
			Min: image.Pt(innerW, 0),
			Max: image.Pt(innerW, h),
		}
		m := op.Record(gtx.Ops)
		dims := w(cgtx)
		call := m.Stop()
		dy := (h - dims.Size.Y) / 2
		if dy < 0 {
			dy = 0
		}
		off := op.Offset(image.Pt(left, dy)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		return layout.Dimensions{Size: rect.Size()}
	})
}

// keycapW is the width of a keycap badge for label.
func (r *Renderer) keycapW(gtx layout.Context, label string) int {
	if label == "" {
		return 0
	}
	w := r.Measure(gtx, label, r.Theme.Type.Micro, false).X + gtx.Dp(10)
	if min := gtx.Dp(18); w < min {
		w = min
	}
	return w
}

// Keycap draws a compact keyboard shortcut badge with centered micro text.
func (r *Renderer) Keycap(gtx layout.Context, label string) layout.Dimensions {
	p := r.Theme.Palette
	return r.keycap(gtx, label, p.Bg, p.BorderSoft, p.Faint)
}

func (r *Renderer) keycap(gtx layout.Context, label string, fill, border, fg color.NRGBA) layout.Dimensions {
	if label == "" {
		return layout.Dimensions{}
	}
	th := r.Theme
	rect := image.Rect(0, 0, r.keycapW(gtx, label), gtx.Dp(18))
	Box(gtx, rect, gtx.Dp(4), fill, border)
	return CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
		return r.Label(gtx, label, th.Type.Micro, fg, false)
	})
}

// ButtonVariant controls the visual weight of a button.
type ButtonVariant uint8

const (
	BtnSecondary ButtonVariant = iota
	BtnPrimary
	BtnGhost
	BtnDanger
)

// ButtonStyle configures a standardized button.
type ButtonStyle struct {
	Label    string
	Shortcut string
	Variant  ButtonVariant
	// Active marks a toggle that is on (e.g. Editing, Panel shown).
	Active bool
	// Compact uses the 26dp height for dense toolbars.
	Compact bool
	// Stretch fills the available width (action grids, dialogs).
	Stretch bool
	// Disabled draws the button muted and ignores input.
	Disabled bool
	// Icon is drawn before the label. With IconOnly the button is a square
	// showing just the icon; Label (and Shortcut) become its tooltip and
	// accessibility name.
	Icon     Icon
	IconOnly bool
}

func (st ButtonStyle) iconSize(gtx layout.Context) int {
	if st.Compact {
		return gtx.Dp(16)
	}
	return gtx.Dp(18)
}

// tooltipText is what an icon-only button shows on hover.
func (st ButtonStyle) tooltipText() string {
	if st.Shortcut != "" {
		return st.Label + "  " + st.Shortcut
	}
	return st.Label
}

func (st ButtonStyle) height(gtx layout.Context) int {
	if st.Compact {
		return gtx.Dp(ControlCompactH)
	}
	return gtx.Dp(ControlH)
}

func (st ButtonStyle) padX(gtx layout.Context) int {
	if st.Compact {
		return gtx.Dp(9)
	}
	return gtx.Dp(12)
}

// ButtonWidth returns the natural width of a button, used by toolbars that
// decide what fits before drawing.
func (r *Renderer) ButtonWidth(gtx layout.Context, st ButtonStyle) int {
	if st.Icon != nil && st.IconOnly {
		return st.height(gtx) + gtx.Dp(2)
	}
	w := r.Measure(gtx, st.Label, r.Theme.Type.Small, false).X + st.padX(gtx)*2
	if st.Variant == BtnPrimary {
		w += gtx.Dp(4) // the medium weight is a little wider
	}
	if st.Icon != nil {
		w += st.iconSize(gtx) + gtx.Dp(6)
	}
	if st.Shortcut != "" {
		w += gtx.Dp(8) + r.keycapW(gtx, st.Shortcut)
	}
	return w
}

// buttonColors resolves fill, text and border for a variant and state. Only
// inputs and Danger have outlines; buttons are told apart by fill, so a row
// of them reads as a row and not as a set of boxes.
func (r *Renderer) buttonColors(st ButtonStyle, hovered, pressed bool) (bg, fg, border color.NRGBA) {
	p := r.Theme.Palette
	switch st.Variant {
	case BtnPrimary:
		bg, fg = p.Accent, p.AccentFg
		if hovered {
			bg = Mix(p.Accent, p.Fg, 0.10)
		}
	case BtnGhost:
		fg = p.Muted
		if hovered {
			bg, fg = p.PanelRaised, p.Fg
		}
	case BtnDanger:
		fg, border = p.Error, Mix(p.Border, p.Error, 0.45)
		if hovered {
			bg = p.ErrorSoft
		}
	default:
		bg, fg = p.PanelRaised, p.Fg
		if hovered {
			bg = Mix(p.PanelRaised, p.Border, 0.6)
		}
	}
	if st.Active && st.Variant != BtnPrimary {
		bg, fg, border = p.AccentSoft, p.AccentText, color.NRGBA{}
	}
	if pressed && bg.A > 0 {
		bg = Mix(bg, p.Bg, 0.28)
	}
	if st.Disabled {
		fg = Mix(p.Faint, p.Bg, 0.25)
		if st.Variant == BtnPrimary {
			bg = p.PanelRaised
		}
	}
	return
}

// Button renders a clickable button with a centered label and an optional
// keycap badge.
func (r *Renderer) Button(gtx layout.Context, c *widget.Clickable, st ButtonStyle) layout.Dimensions {
	th := r.Theme
	h := st.height(gtx)
	w := r.ButtonWidth(gtx, st)
	if st.Stretch && gtx.Constraints.Max.X > w {
		w = gtx.Constraints.Max.X
	}
	rect := image.Rect(0, 0, w, h)
	draw := func(gtx layout.Context, hovered bool) layout.Dimensions {
		bg, fg, border := r.buttonColors(st, hovered, c.Pressed())
		rad := gtx.Dp(th.RadiusSmall)
		Box(gtx, rect, rad, bg, border)
		CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if st.Icon == nil {
						return layout.Dimensions{}
					}
					isz := st.iconSize(gtx)
					if v, ok := r.confirmed(gtx, c); ok {
						in := int(float32(isz) * v)
						off := op.Offset(image.Pt((isz-in)/2, (isz-in)/2)).Push(gtx.Ops)
						IconCheck(gtx, fg, in)
						off.Pop()
					} else {
						st.Icon(gtx, fg, isz)
					}
					gap := gtx.Dp(6)
					if st.IconOnly {
						gap = 0
					}
					return layout.Dimensions{Size: image.Pt(isz+gap, isz)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if st.Icon != nil && st.IconOnly {
						return layout.Dimensions{}
					}
					if st.Variant == BtnPrimary {
						return r.Strong(gtx, st.Label, th.Type.Small, fg, false)
					}
					return r.Label(gtx, st.Label, th.Type.Small, fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if st.Shortcut == "" || (st.Icon != nil && st.IconOnly) {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if st.Variant == BtnPrimary && !st.Disabled {
							// A tinted badge reads as part of the primary button.
							return r.keycap(gtx, st.Shortcut, Mix(bg, fg, 0.16), color.NRGBA{}, fg)
						}
						return r.Keycap(gtx, st.Shortcut)
					})
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(st.Label).Add(gtx.Ops)
		semantic.SelectedOp(st.Active).Add(gtx.Ops)
		semantic.EnabledOp(!st.Disabled).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
	if st.Disabled {
		return draw(gtx, false)
	}
	if st.Icon != nil && st.IconOnly {
		r.Tooltip(gtx, c, rect, st.tooltipText())
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return draw(gtx, c.Hovered())
	})
}

// IconBtn is a square ghost button with a drawn icon and a hover tooltip.
// label is the accessible name; the tooltip adds the shortcut when given.
func (r *Renderer) IconBtn(gtx layout.Context, c *widget.Clickable, ic Icon, label, shortcut string, sizeDp unit.Dp, active bool) layout.Dimensions {
	th := r.Theme
	sz := gtx.Dp(sizeDp)
	rect := image.Rect(0, 0, sz, sz)
	tip := label
	if shortcut != "" {
		tip += "  " + shortcut
	}
	r.Tooltip(gtx, c, rect, tip)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		var bg color.NRGBA
		fg := th.Palette.Muted
		switch {
		case active:
			bg, fg = th.Palette.AccentSoft, th.Palette.AccentText
		case c.Hovered():
			bg, fg = th.Palette.PanelRaised, th.Palette.Fg
		}
		Box(gtx, rect, gtx.Dp(th.RadiusSmall), bg, color.NRGBA{})
		isz := min(sz*2/3, gtx.Dp(18))
		off := op.Offset(image.Pt((sz-isz)/2, (sz-isz)/2)).Push(gtx.Ops)
		ic(gtx, fg, isz)
		off.Pop()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// Segment describes one cell in a Segmented control or a joined Group.
type Segment struct {
	Label string
	Click *widget.Clickable
	// Icon, when set, is drawn before the label (Segmented only).
	Icon Icon
	// Disabled cells are drawn faint and ignore input (Group only).
	Disabled bool
}

func (r *Renderer) segmentCells(gtx layout.Context, cellW unit.Dp, items []Segment) (widths []int, total int) {
	pad := gtx.Dp(3)
	widths = make([]int, len(items))
	maxW := 0
	for _, it := range items {
		w := r.Measure(gtx, it.Label, r.Theme.Type.Small, false).X + gtx.Dp(20)
		if it.Icon != nil {
			w += gtx.Dp(20)
		}
		maxW = max(maxW, w)
	}
	if cellW > 0 && gtx.Dp(cellW) > maxW {
		maxW = gtx.Dp(cellW)
	}
	// Shrink evenly rather than overflow a narrow parent (side panel at 125%).
	if lim := gtx.Constraints.Max.X; lim > 0 && len(items) > 0 && pad*2+maxW*len(items) > lim {
		maxW = (lim - pad*2) / len(items)
	}
	total = pad * 2
	for i := range items {
		widths[i] = maxW
		total += maxW
	}
	return widths, total
}

// SegmentedWidth is the width Segmented will occupy.
func (r *Renderer) SegmentedWidth(gtx layout.Context, cellW unit.Dp, items ...Segment) int {
	_, w := r.segmentCells(gtx, cellW, items)
	return w
}

// Segmented draws a track with equal-width cells and a raised thumb behind the
// active one. The thumb is inset by the same amount on every side so it sits
// exactly centred in the track.
func (r *Renderer) Segmented(gtx layout.Context, height, cellW unit.Dp, active int, items ...Segment) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(height)
	pad := gtx.Dp(3)
	widths, totalW := r.segmentCells(gtx, cellW, items)
	outer := image.Rect(0, 0, totalW, h)
	rad := gtx.Dp(th.RadiusSmall)
	inner := rad - pad/2
	if inner < 2 {
		inner = 2
	}
	// A quiet track and one raised thumb that slides to the active cell.
	track, thumbBg, thumbEdge := th.Palette.PanelRaised, th.Palette.Bg, th.Palette.Border
	if th.Mode == theme.Dark {
		track, thumbBg = th.Palette.Rail, Mix(th.Palette.PanelRaised, th.Palette.Border, 0.6)
		thumbEdge = color.NRGBA{}
	}
	Box(gtx, outer, rad, track, color.NRGBA{})
	if active >= 0 && active < len(items) {
		at := r.Tween(gtx, items[0].Click, float32(active))
		tx := pad + int(at*float32(widths[0])+0.5)
		Box(gtx, image.Rect(tx, pad, tx+widths[0], h-pad), inner, thumbBg, thumbEdge)
	}
	x := pad
	for i, it := range items {
		w := widths[i]
		cell := image.Rect(x, pad, x+w, h-pad)
		isAct := i == active
		Region(gtx, cell, func(gtx layout.Context) layout.Dimensions {
			return it.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				hov := it.Click.Hovered()
				if hov {
					pointer.CursorPointer.Add(gtx.Ops)
				}
				col := th.Palette.Muted
				if isAct || hov {
					col = th.Palette.Fg
				}
				CenterBox(gtx, cell.Size(), func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if it.Icon == nil {
								return layout.Dimensions{}
							}
							d := IconBox(gtx, it.Icon, col, 14)
							d.Size.X += gtx.Dp(6)
							return d
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return r.Label(gtx, it.Label, th.Type.Small, col, false)
						}),
					)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(it.Label).Add(gtx.Ops)
				semantic.SelectedOp(isAct).Add(gtx.Ops)
				return layout.Dimensions{Size: cell.Size()}
			})
		})
		x += w
	}
	return layout.Dimensions{Size: outer.Size()}
}

// GroupWidth is the width of a joined button group.
func (r *Renderer) GroupWidth(gtx layout.Context, compact bool, items ...Segment) int {
	w := 0
	for _, it := range items {
		w += r.ButtonWidth(gtx, ButtonStyle{Label: it.Label, Compact: compact})
	}
	return w
}

// Group draws related actions as one joined control with hairline dividers,
// e.g. [Pretty | Minify]. It reads as one decision instead of loose buttons.
func (r *Renderer) Group(gtx layout.Context, compact bool, items ...Segment) layout.Dimensions {
	th := r.Theme
	st := ButtonStyle{Compact: compact}
	h := st.height(gtx)
	total := r.GroupWidth(gtx, compact, items...)
	outer := image.Rect(0, 0, total, h)
	rad := gtx.Dp(th.RadiusSmall)
	Box(gtx, outer, rad, th.Palette.PanelRaised, color.NRGBA{})
	x := 0
	for i, it := range items {
		w := r.ButtonWidth(gtx, ButtonStyle{Label: it.Label, Compact: compact})
		cell := image.Rect(x, 0, x+w, h)
		it := it
		Region(gtx, cell, func(gtx layout.Context) layout.Dimensions {
			draw := func(gtx layout.Context, hov bool) layout.Dimensions {
				fg := th.Palette.Fg
				if it.Disabled {
					fg = th.Palette.Faint
				}
				if hov {
					defer clip.RRect{Rect: outer.Sub(cell.Min), NW: rad, NE: rad, SW: rad, SE: rad}.Push(gtx.Ops).Pop()
					Fill(gtx, Mix(th.Palette.PanelRaised, th.Palette.Border, 0.45), image.Rectangle{Max: cell.Size()})
				}
				CenterBox(gtx, cell.Size(), func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, it.Label, th.Type.Small, fg, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(it.Label).Add(gtx.Ops)
				semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
				return layout.Dimensions{Size: cell.Size()}
			}
			if it.Disabled {
				return draw(gtx, false)
			}
			return it.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if it.Click.Hovered() {
					pointer.CursorPointer.Add(gtx.Ops)
				}
				return draw(gtx, it.Click.Hovered())
			})
		})
		if i > 0 {
			inset := gtx.Dp(6)
			Fill(gtx, th.Palette.Border, image.Rect(x, inset, x+1, h-inset))
		}
		x += w
	}
	return layout.Dimensions{Size: outer.Size()}
}

// VDivider is a short vertical separator for toolbars.
func (r *Renderer) VDivider(gtx layout.Context, height unit.Dp) layout.Dimensions {
	h := gtx.Dp(height)
	w := gtx.Dp(9)
	x := w / 2
	Fill(gtx, r.Theme.Palette.Border, image.Rect(x, 0, x+1, h))
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// SectionHeader titles a group in a panel, page or list.
func (r *Renderer) SectionHeader(gtx layout.Context, title string) layout.Dimensions {
	th := r.Theme
	return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return r.Strong(gtx, title, th.Type.Small, th.Palette.Muted, false)
	})
}

// GridItem is one action in an ActionList.
type GridItem struct {
	Click    *widget.Clickable
	Label    string
	Shortcut string
	Icon     Icon
	Variant  ButtonVariant
	Active   bool
	Disabled bool
}

// ActionList is a titled column of actions: icon, name, shortcut. One column
// in one reading order is faster to scan than a grid of boxes, and leaves
// room for every shortcut to be read (and learned).
func (r *Renderer) ActionList(gtx layout.Context, title string, items []GridItem) layout.Dimensions {
	w := gtx.Constraints.Max.X
	y := 0
	if title != "" {
		y = r.SectionHeader(gtx, title).Size.Y - gtx.Dp(3)
	}
	h := gtx.Dp(ActionRowH)
	// Rows bleed into the panel's padding so icons line up with the title.
	bleed := gtx.Dp(8)
	for _, it := range items {
		it := it
		off := op.Offset(image.Pt(-bleed, y)).Push(gtx.Ops)
		rgtx := gtx
		rgtx.Constraints = layout.Exact(image.Pt(w+bleed*2, h))
		r.actionRow(rgtx, it)
		off.Pop()
		y += h
	}
	return layout.Dimensions{Size: image.Pt(w, y+gtx.Dp(6))}
}

// ActionRowH is the height of one action in a list or menu.
const ActionRowH unit.Dp = 29

func (r *Renderer) actionRow(gtx layout.Context, it GridItem) layout.Dimensions {
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	draw := func(gtx layout.Context, hov bool) layout.Dimensions {
		r.ActionLine(gtx, rect, it, hov)
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(it.Label).Add(gtx.Ops)
		semantic.SelectedOp(it.Active).Add(gtx.Ops)
		semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
	if it.Disabled {
		return draw(gtx, false)
	}
	return it.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if it.Click.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return draw(gtx, it.Click.Hovered())
	})
}

// ActionLine draws an action's icon, name and shortcut in rect, highlighted
// when hot. Menus, the side panel and the search palette all draw actions
// with it, so an action looks the same wherever it is found.
func (r *Renderer) ActionLine(gtx layout.Context, rect image.Rectangle, it GridItem, hot bool) {
	th := r.Theme
	p := th.Palette
	fg, ic, sc := p.Fg, p.Muted, p.Faint
	switch {
	case it.Disabled:
		fg = Mix(p.Faint, p.Bg, 0.25)
		ic, sc = fg, fg
	case it.Variant == BtnDanger:
		fg, ic = p.Error, p.Error
	case hot:
		ic = p.AccentText
	}
	if hot {
		bg := p.PanelRaised
		if it.Variant == BtnDanger {
			bg = p.ErrorSoft
		}
		RRect(gtx, bg, rect, gtx.Dp(th.RadiusSmall))
	}
	CenterRow(gtx, rect, unit.Dp(8), unit.Dp(9), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				icon := it.Icon
				if icon == nil {
					return layout.Dimensions{}
				}
				if it.Click != nil {
					if _, ok := r.confirmed(gtx, it.Click); ok {
						icon = IconCheck
					}
				}
				d := IconBox(gtx, icon, ic, 16)
				d.Size.X += gtx.Dp(10)
				return d
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return r.Label(gtx, it.Label, th.Type.Small, fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if it.Shortcut == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, it.Shortcut, th.Type.Micro, sc, false)
				})
			}),
		)
	})
}

// gridButton is a full-width button whose label is left aligned and whose
// shortcut sits at the right edge, so a column of them scans cleanly.
func (r *Renderer) gridButton(gtx layout.Context, it GridItem) layout.Dimensions {
	th := r.Theme
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	st := ButtonStyle{Variant: it.Variant, Active: it.Active, Disabled: it.Disabled}
	// The name matters more than the shortcut: drop the badge before the
	// label would be cut short.
	need := r.Measure(gtx, it.Label, th.Type.Small, false).X + gtx.Dp(18+24+8) + r.keycapW(gtx, it.Shortcut)
	draw := func(gtx layout.Context, hov bool) layout.Dimensions {
		bg, fg, border := r.buttonColors(st, hov, it.Click.Pressed())
		Box(gtx, rect, gtx.Dp(th.RadiusSmall), bg, border)
		CenterRow(gtx, rect, unit.Dp(10), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if it.Icon == nil {
						return layout.Dimensions{}
					}
					ic := it.Icon
					if _, ok := r.confirmed(gtx, it.Click); ok {
						ic = IconCheck
					}
					d := IconBox(gtx, ic, fg, 16)
					d.Size.X += gtx.Dp(8)
					return d
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, it.Label, th.Type.Small, fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if it.Shortcut == "" || rect.Dx() < need {
						return layout.Dimensions{}
					}
					if it.Variant == BtnPrimary {
						return r.keycap(gtx, it.Shortcut, Mix(bg, fg, 0.16), color.NRGBA{}, fg)
					}
					return r.Keycap(gtx, it.Shortcut)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(it.Label).Add(gtx.Ops)
		semantic.SelectedOp(it.Active).Add(gtx.Ops)
		semantic.EnabledOp(!it.Disabled).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
	if it.Disabled {
		return draw(gtx, false)
	}
	return it.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if it.Click.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return draw(gtx, it.Click.Hovered())
	})
}

// ActionRow renders a full-width button row with a left-aligned label and a
// right-aligned shortcut badge.
func (r *Renderer) ActionRow(gtx layout.Context, c *widget.Clickable, ic Icon, label, shortcut string, variant ButtonVariant) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ControlH)))
	return r.gridButton(gtx, GridItem{Click: c, Icon: ic, Label: label, Shortcut: shortcut, Variant: variant})
}

// ToggleRow renders a full-width checkbox option row.
func (r *Renderer) ToggleRow(gtx layout.Context, c *widget.Clickable, label, hint string, on bool) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(ControlH)
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		var bg color.NRGBA
		if c.Hovered() {
			bg = th.Palette.PanelRaised
		}
		rad := gtx.Dp(th.RadiusSmall)
		Box(gtx, rect, rad, bg, color.NRGBA{})
		CenterRow(gtx, rect, unit.Dp(8), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(16)
					box := image.Rect(0, 0, sz, sz)
					if on {
						Box(gtx, box, gtx.Dp(4), th.Palette.Accent, color.NRGBA{})
						IconCheck(gtx, th.Palette.AccentFg, sz)
					} else {
						Box(gtx, box, gtx.Dp(4), th.Palette.Bg, th.Palette.Border)
					}
					return layout.Dimensions{Size: box.Size()}
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(9)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, label, th.Type.Small, th.Palette.Fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return r.Keycap(gtx, hint)
				}),
			)
		})
		semantic.ClassOp(semantic.CheckBox).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// levelColors maps a level to its text and soft background.
func (r *Renderer) levelColors(l Level) (fg, bg color.NRGBA) {
	p := r.Theme.Palette
	switch l {
	case LevelSuccess:
		return p.Success, p.SuccessSoft
	case LevelWarning:
		return p.Warning, p.WarningSoft
	case LevelError:
		return p.Error, p.ErrorSoft
	default:
		return p.Muted, p.PanelRaised
	}
}

// levelIcon is the icon that goes with a level, so status never depends on
// colour alone.
func levelIcon(l Level) Icon {
	switch l {
	case LevelSuccess:
		return IconSuccess
	case LevelWarning:
		return IconWarning
	case LevelError:
		return IconError
	}
	return IconInfo
}

// Chip is a status: an icon and a few words. Problems sit on a soft fill;
// everything that is fine is plain text, so only problems stand out. It has a
// fixed height so status rows never reflow.
func (r *Renderer) Chip(gtx layout.Context, text string, l Level) layout.Dimensions {
	th := r.Theme
	fg, bg := r.levelColors(l)
	h := gtx.Dp(20)
	isz := gtx.Dp(14)
	pad := 0
	if l == LevelError || l == LevelWarning {
		pad = gtx.Dp(7)
	}
	tx := pad + isz + gtx.Dp(6)
	w := tx + r.Measure(gtx, text, th.Type.Small, false).X + pad + 1
	if max := gtx.Constraints.Max.X; max > 0 && w > max {
		w = max
	}
	if pad > 0 {
		RRect(gtx, bg, image.Rect(0, 0, w, h), gtx.Dp(4))
	}
	off := op.Offset(image.Pt(pad, (h-isz)/2)).Push(gtx.Ops)
	levelIcon(l)(gtx, fg, isz)
	off.Pop()
	if pad == 0 {
		fg = th.Palette.Muted
	}
	Region(gtx, image.Rect(tx, 0, w, h), func(gtx layout.Context) layout.Dimensions {
		return AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
			return r.Label(gtx, text, th.Type.Small, fg, false)
		})
	})
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// ToastSize measures a toast without drawing it.
func (r *Renderer) ToastSize(gtx layout.Context, text string) image.Point {
	tw := r.Measure(gtx, text, r.Theme.Type.Small, false).X
	w := gtx.Dp(12) + gtx.Dp(16) + gtx.Dp(9) + tw + gtx.Dp(16)
	if max := gtx.Dp(420); w > max {
		w = max
	}
	return image.Pt(w, gtx.Dp(36))
}

// Toast draws one notification card: a soft shadow, the level's icon and a
// single line of text. It registers no input, so it never steals focus or
// clicks from the editor underneath.
func (r *Renderer) Toast(gtx layout.Context, text string, l Level, alpha float32) layout.Dimensions {
	th := r.Theme
	sz := r.ToastSize(gtx, text)
	rect := image.Rectangle{Max: sz}
	rad := gtx.Dp(8)
	fade := func(c color.NRGBA) color.NRGBA {
		c.A = uint8(float32(c.A) * alpha)
		return c
	}
	sh := th.Palette.Shadow
	RRect(gtx, fade(sh), rect.Add(image.Pt(0, gtx.Dp(2))).Inset(-1), rad+1)
	Box(gtx, rect, rad, fade(th.Palette.Panel), fade(th.Palette.Border))
	fg, _ := r.levelColors(l)
	if l == LevelInfo {
		fg = th.Palette.AccentText
	}
	isz := gtx.Dp(16)
	x := gtx.Dp(12)
	off := op.Offset(image.Pt(x, (sz.Y-isz)/2)).Push(gtx.Ops)
	levelIcon(l)(gtx, fade(fg), isz)
	off.Pop()
	tx := x + isz + gtx.Dp(9)
	Region(gtx, image.Rect(tx, 0, sz.X-gtx.Dp(12), sz.Y), func(gtx layout.Context) layout.Dimensions {
		return AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
			return r.Label(gtx, text, th.Type.Small, fade(th.Palette.Fg), false)
		})
	})
	return layout.Dimensions{Size: sz}
}

// Input draws a bordered single-line text field filling the width.
func (r *Renderer) Input(gtx layout.Context, ed *widget.Editor, hint string, mono bool) layout.Dimensions {
	th := r.Theme
	inH := gtx.Dp(ControlH)
	inRect := image.Rect(0, 0, gtx.Constraints.Max.X, inH)
	bCol := th.Palette.Border
	if gtx.Focused(ed) {
		bCol = th.Palette.AccentText
	}
	Box(gtx, inRect, gtx.Dp(th.RadiusSmall), th.Palette.Bg, bCol)
	CenterRow(gtx, inRect, unit.Dp(10), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		style := material.Editor(r.Material, ed, hint)
		style.Color = th.Palette.Fg
		style.HintColor = th.Palette.Faint
		style.SelectionColor = th.Palette.Selection
		style.TextSize = th.Type.Body
		style.Font = Face(mono)
		return style.Layout(gtx)
	})
	return layout.Dimensions{Size: inRect.Size()}
}

// PromptBar draws a standardized single-line input bar (Open, Rename) with
// centered text and hints.
func (r *Renderer) PromptBar(gtx layout.Context, rect image.Rectangle, title, hint, errText, rightHint string, ed *widget.Editor) layout.Dimensions {
	return r.PromptBarWith(gtx, rect, PromptBarStyle{Title: title, Hint: hint, Err: errText, RightHint: rightHint}, ed)
}

// PromptBarStyle configures a PromptBar. Browse adds a "Browse…" button (for
// bars that take a file path) and Close an ✕ button; the tool handles their
// clicks.
type PromptBarStyle struct {
	Title, Hint, Err, RightHint string
	Browse, Close               *widget.Clickable
	BrowseBusy                  bool
}

// PromptBarWith draws a one-line prompt bar: title, input, hint or error, and
// the optional Browse and Close buttons.
func (r *Renderer) PromptBarWith(gtx layout.Context, rect image.Rectangle, st PromptBarStyle, ed *widget.Editor) layout.Dimensions {
	th := r.Theme
	Fill(gtx, th.Palette.Panel, rect)
	Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	return CenterRow(gtx, rect, unit.Dp(14), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return r.Label(gtx, st.Title, th.Type.Small, th.Palette.Fg, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return r.Input(gtx, ed, st.Hint, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if st.Browse == nil {
					return layout.Dimensions{}
				}
				label := "Browse…"
				if st.BrowseBusy {
					label = "Choosing…"
				}
				return r.Button(gtx, st.Browse, ButtonStyle{Label: label, Compact: true, Icon: IconLibrary, Disabled: st.BrowseBusy})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if st.Err != "" {
					return r.Label(gtx, Ellipsis(st.Err, 54), th.Type.Micro, th.Palette.Error, false)
				}
				return r.Label(gtx, st.RightHint, th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if st.Close == nil {
					return layout.Dimensions{}
				}
				return r.IconBtn(gtx, st.Close, IconClose, "Close", "Esc", 24, false)
			}),
		)
	})
}

// Dots draws a horizontal "more" glyph (three dots) as shapes; the bundled
// font has no ⋯ glyph.
func Dots(gtx layout.Context, col color.NRGBA) layout.Dimensions {
	d := gtx.Dp(3)
	gap := gtx.Dp(3)
	w := d*3 + gap*2
	for i := 0; i < 3; i++ {
		x := i * (d + gap)
		RRect(gtx, col, image.Rect(x, 0, x+d, d), d/2+1)
	}
	return layout.Dimensions{Size: image.Pt(w, d)}
}

// MoreButton is an IconButton that draws three dots.
func (r *Renderer) MoreButton(gtx layout.Context, c *widget.Clickable, label string, sizeDp unit.Dp, active bool) layout.Dimensions {
	th := r.Theme
	sz := gtx.Dp(sizeDp)
	rect := image.Rect(0, 0, sz, sz)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		var bg color.NRGBA
		fg := th.Palette.Muted
		switch {
		case active:
			bg, fg = th.Palette.AccentSoft, th.Palette.AccentText
		case c.Hovered():
			bg, fg = th.Palette.PanelRaised, th.Palette.Fg
		}
		Box(gtx, rect, gtx.Dp(th.RadiusSmall), bg, color.NRGBA{})
		CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
			return Dots(gtx, fg)
		})
		r.Tooltip(gtx, c, rect, label)
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// AlignV lays w out at its natural size, vertically centred in the available
// height and pinned to the left (or right) edge. Unlike layout.W/E it does not
// pass the parent's minimum height down, which would top-align text.
func AlignV(gtx layout.Context, right bool, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: size}
	m := op.Record(gtx.Ops)
	d := w(cgtx)
	c := m.Stop()
	x := 0
	if right {
		x = size.X - d.Size.X
	}
	off := op.Offset(image.Pt(x, (size.Y-d.Size.Y)/2)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: size}
}

type switchKey struct{ of any }

func onOff(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

// Switch is an on/off pill used on the Settings page. label is its
// accessible name, key identifies it between frames (its Clickable), and
// hovered tints it; the caller owns the click area (usually
// the whole settings row).
func (r *Renderer) Switch(gtx layout.Context, key any, label string, on, hovered bool) layout.Dimensions {
	p := r.Theme.Palette
	w, h := gtx.Dp(38), gtx.Dp(22)
	rect := image.Rect(0, 0, w, h)
	{
		track := p.Border
		if on {
			track = p.Accent
		} else if hovered {
			track = Mix(p.Border, p.Muted, 0.35)
		}
		RRect(gtx, track, rect, h/2)
		d := h - gtx.Dp(6)
		x := gtx.Dp(3)
		x += int(r.Tween(gtx, switchKey{key}, onOff(on)) * float32(w-d-gtx.Dp(6)))
		knob := p.Bg
		if on {
			knob = p.AccentFg
		}
		RRect(gtx, knob, image.Rect(x, gtx.Dp(3), x+d, gtx.Dp(3)+d), d/2)
		semantic.ClassOp(semantic.Switch).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
}

// Dropdown draws a field-like button showing the current choice with a
// chevron on the right; the caller opens its menu when c is clicked.
func (r *Renderer) Dropdown(gtx layout.Context, c *widget.Clickable, label string, mono bool) layout.Dimensions {
	th := r.Theme
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(ControlH))
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hov := c.Hovered()
		if hov {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg, border := th.Palette.Bg, th.Palette.Border
		if hov {
			bg = th.Palette.PanelRaised
		}
		Box(gtx, rect, gtx.Dp(th.RadiusSmall), bg, border)
		CenterRow(gtx, rect, unit.Dp(10), unit.Dp(6), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return r.LabelMax(gtx, label, th.Type.Small, th.Palette.Fg, mono, 1)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(18)
					IconDown(gtx, th.Palette.Muted, sz)
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

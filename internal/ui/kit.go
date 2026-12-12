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

// Keycap draws a compact keyboard shortcut badge with centered micro text.
func (r *Renderer) Keycap(gtx layout.Context, label string) layout.Dimensions {
	if label == "" {
		return layout.Dimensions{}
	}
	th := r.Theme
	sz := r.Measure(gtx, label, th.Type.Micro, false)
	w := sz.X + gtx.Dp(10)
	h := gtx.Dp(18)
	if w < gtx.Dp(18) {
		w = gtx.Dp(18)
	}
	rect := image.Rect(0, 0, w, h)
	RRect(gtx, th.Palette.Bg, rect, gtx.Dp(4))
	Border(gtx, th.Palette.Border, rect, gtx.Dp(4), 1)
	return CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
		return r.Label(gtx, label, th.Type.Micro, th.Palette.Muted, false)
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
	Active   bool
	Compact  bool
}

// Button renders a clickable button with properly centered label and optional
// keycap badge.
func (r *Renderer) Button(gtx layout.Context, c *widget.Clickable, st ButtonStyle) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(28)
	if st.Compact {
		h = gtx.Dp(24)
	}
	padX := gtx.Dp(10)
	if st.Compact {
		padX = gtx.Dp(8)
	}
	labelSz := r.Measure(gtx, st.Label, th.Type.Small, false)
	w := labelSz.X + padX*2
	if st.Shortcut != "" {
		ks := r.Measure(gtx, st.Shortcut, th.Type.Micro, false)
		kw := ks.X + gtx.Dp(10)
		if kw < gtx.Dp(18) {
			kw = gtx.Dp(18)
		}
		w += gtx.Dp(6) + kw
	}
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg := th.Palette.PanelRaised
		fg := th.Palette.Fg
		border := th.Palette.Border
		hasBorder := true

		switch st.Variant {
		case BtnPrimary:
			bg = th.Palette.Accent
			fg = th.Palette.AccentFg
			hasBorder = false
		case BtnGhost:
			bg = color.NRGBA{}
			fg = th.Palette.Muted
			hasBorder = false
			if c.Hovered() {
				bg = th.Palette.PanelRaised
				fg = th.Palette.Fg
			}
		case BtnDanger:
			bg = th.Palette.PanelRaised
			fg = th.Palette.Error
			border = th.Palette.Error
		default:
			if c.Hovered() {
				bg = th.Palette.Panel
			}
		}
		if st.Active && st.Variant != BtnPrimary {
			bg = th.Palette.Selection
			border = th.Palette.Accent
			fg = th.Palette.Fg
			hasBorder = true
		}
		rad := gtx.Dp(th.RadiusSmall)
		if bg.A > 0 {
			RRect(gtx, bg, rect, rad)
		}
		if hasBorder {
			Border(gtx, border, rect, rad, 1)
		}
		CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, st.Label, th.Type.Small, fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if st.Shortcut == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return r.Keycap(gtx, st.Shortcut)
					})
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(st.Label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// IconButton renders a square icon/glyph button.
func (r *Renderer) IconButton(gtx layout.Context, c *widget.Clickable, glyph, label string, sizeDp unit.Dp, active bool) layout.Dimensions {
	th := r.Theme
	sz := gtx.Dp(sizeDp)
	rect := image.Rect(0, 0, sz, sz)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg := color.NRGBA{}
		fg := th.Palette.Muted
		if active {
			bg = th.Palette.Selection
			fg = th.Palette.Fg
		} else if c.Hovered() {
			bg = th.Palette.PanelRaised
			fg = th.Palette.Fg
		}
		if bg.A > 0 {
			RRect(gtx, bg, rect, gtx.Dp(th.RadiusSmall))
		}
		if active {
			Border(gtx, th.Palette.Accent, rect, gtx.Dp(th.RadiusSmall), 1)
		}
		CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
			return r.Label(gtx, glyph, th.Type.Body, fg, false)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// Segment describes one tab in a Segmented control.
type Segment struct {
	Label string
	Click *widget.Clickable
}

// Segmented draws a pill-style segmented control with equal or natural-width
// cells. If cellW is zero, widths are sized to each label.
func (r *Renderer) Segmented(gtx layout.Context, height, cellW unit.Dp, active int, items ...Segment) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(height)
	pad := gtx.Dp(2)
	widths := make([]int, len(items))
	totalW := pad * 2
	for i, it := range items {
		w := gtx.Dp(cellW)
		if cellW <= 0 {
			w = r.Measure(gtx, it.Label, th.Type.Small, false).X + gtx.Dp(20)
		}
		widths[i] = w
		totalW += w
	}
	outer := image.Rect(0, 0, totalW, h)
	RRect(gtx, th.Palette.Panel, outer, gtx.Dp(th.RadiusSmall))
	Border(gtx, th.Palette.Border, outer, gtx.Dp(th.RadiusSmall), 1)

	x := pad
	cellH := h - pad*2
	for i, it := range items {
		w := widths[i]
		cellRect := image.Rect(x, pad, x+w, pad+cellH)
		isAct := i == active
		if isAct {
			RRect(gtx, th.Palette.Selection, cellRect, gtx.Dp(4))
			Border(gtx, th.Palette.Accent, cellRect, gtx.Dp(4), 1)
		} else if it.Click.Hovered() {
			RRect(gtx, th.Palette.PanelRaised, cellRect, gtx.Dp(4))
		}
		Region(gtx, cellRect, func(gtx layout.Context) layout.Dimensions {
			return it.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if it.Click.Hovered() {
					pointer.CursorPointer.Add(gtx.Ops)
				}
				col := th.Palette.Muted
				if isAct {
					col = th.Palette.Fg
				}
				CenterBox(gtx, cellRect.Size(), func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, it.Label, th.Type.Small, col, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(it.Label).Add(gtx.Ops)
				semantic.SelectedOp(isAct).Add(gtx.Ops)
				return layout.Dimensions{Size: cellRect.Size()}
			})
		})
		x += w
	}
	return layout.Dimensions{Size: outer.Size()}
}

// SectionHeader renders an uppercase micro section title for inspector/action
// panels.
func (r *Renderer) SectionHeader(gtx layout.Context, title string) layout.Dimensions {
	th := r.Theme
	return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return r.Label(gtx, title, th.Type.Micro, th.Palette.Faint, false)
	})
}

// ActionRow renders a full-width button row inside an action panel with a
// left-aligned label and a right-aligned shortcut badge.
func (r *Renderer) ActionRow(gtx layout.Context, c *widget.Clickable, label, shortcut string, variant ButtonVariant) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(30)
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg := th.Palette.PanelRaised
		fg := th.Palette.Fg
		border := th.Palette.Border
		switch variant {
		case BtnPrimary:
			bg = th.Palette.Accent
			fg = th.Palette.AccentFg
			border = th.Palette.Accent
		case BtnDanger:
			fg = th.Palette.Error
			if c.Hovered() {
				border = th.Palette.Error
			}
		default:
			if c.Hovered() {
				bg = th.Palette.Selection
				border = th.Palette.Accent
			}
		}
		rad := gtx.Dp(th.RadiusSmall)
		RRect(gtx, bg, rect, rad)
		Border(gtx, border, rect, rad, 1)
		CenterRow(gtx, rect, unit.Dp(10), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return r.Label(gtx, label, th.Type.Small, fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if shortcut == "" {
						return layout.Dimensions{}
					}
					return r.Keycap(gtx, shortcut)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

// ToggleRow renders a full-width checkbox/switch option row for action/option
// panels.
func (r *Renderer) ToggleRow(gtx layout.Context, c *widget.Clickable, label, hint string, on bool) layout.Dimensions {
	th := r.Theme
	h := gtx.Dp(30)
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg := th.Palette.PanelRaised
		border := th.Palette.BorderSoft
		if on {
			bg = th.Palette.Selection
			border = th.Palette.Accent
		} else if c.Hovered() {
			border = th.Palette.Border
		}
		rad := gtx.Dp(th.RadiusSmall)
		RRect(gtx, bg, rect, rad)
		Border(gtx, border, rect, rad, 1)
		CenterRow(gtx, rect, unit.Dp(8), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(14)
					box := image.Rect(0, 0, sz, sz)
					boxBg := th.Palette.Bg
					boxBorder := th.Palette.Border
					if on {
						boxBg = th.Palette.Accent
						boxBorder = th.Palette.Accent
					}
					RRect(gtx, boxBg, box, gtx.Dp(3))
					Border(gtx, boxBorder, box, gtx.Dp(3), 1)
					if on {
						Fill(gtx, th.Palette.AccentFg, box.Inset(gtx.Dp(3)))
					}
					return layout.Dimensions{Size: box.Size()}
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					col := th.Palette.Muted
					if on {
						col = th.Palette.Fg
					}
					return r.Label(gtx, label, th.Type.Small, col, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if hint == "" {
						return layout.Dimensions{}
					}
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

// PromptBar draws a standardized single-line input bar (Open, Save, Rename,
// Image path) with properly centered text and hints.
func (r *Renderer) PromptBar(gtx layout.Context, rect image.Rectangle, title, hint, errText, rightHint string, ed *widget.Editor) layout.Dimensions {
	th := r.Theme
	Fill(gtx, th.Palette.Panel, rect)
	Fill(gtx, th.Palette.Border, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	return CenterRow(gtx, rect, unit.Dp(14), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return r.Label(gtx, title, th.Type.Small, th.Palette.Accent, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				inH := gtx.Dp(28)
				inRect := image.Rect(0, 0, gtx.Constraints.Max.X, inH)
				RRect(gtx, th.Palette.Bg, inRect, gtx.Dp(5))
				bCol := th.Palette.Border
				if gtx.Focused(ed) {
					bCol = th.Palette.Accent
				}
				Border(gtx, bCol, inRect, gtx.Dp(5), 1)
				return CenterRow(gtx, inRect, unit.Dp(8), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
					style := material.Editor(r.Material, ed, hint)
					style.Color = th.Palette.Fg
					style.HintColor = th.Palette.Faint
					style.SelectionColor = th.Palette.Selection
					style.TextSize = th.Type.Body
					style.Font = Face(false)
					return style.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if errText != "" {
					return r.Label(gtx, Ellipsis(errText, 54), th.Type.Micro, th.Palette.Error, false)
				}
				return r.Label(gtx, rightHint, th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
}

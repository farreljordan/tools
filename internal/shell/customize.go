package shell

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/ui"
)

func (a *App) closeCustomize() {
	a.customizeOpen = false
	a.savePrefs()
}

func (a *App) handleCustomizeKeys(gtx layout.Context) {
	n := len(a.order)
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameUpArrow, Required: key.ModShift},
			key.Filter{Name: key.NameDownArrow, Required: key.ModShift},
			key.Filter{Name: key.NameSpace},
			key.Filter{Name: key.NameReturn},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameEscape:
			a.closeCustomize()
			return
		case e.Name == key.NameUpArrow && e.Modifiers.Contain(key.ModShift):
			if a.customizeSel > 0 {
				a.order[a.customizeSel], a.order[a.customizeSel-1] = a.order[a.customizeSel-1], a.order[a.customizeSel]
				a.customizeSel--
				a.savePrefs()
			}
		case e.Name == key.NameDownArrow && e.Modifiers.Contain(key.ModShift):
			if a.customizeSel < n-1 {
				a.order[a.customizeSel], a.order[a.customizeSel+1] = a.order[a.customizeSel+1], a.order[a.customizeSel]
				a.customizeSel++
				a.savePrefs()
			}
		case e.Name == key.NameUpArrow:
			if a.customizeSel > 0 {
				a.customizeSel--
			}
		case e.Name == key.NameDownArrow:
			if a.customizeSel < n-1 {
				a.customizeSel++
			}
		case e.Name == key.NameSpace, e.Name == key.NameReturn, e.Name == key.NameEnter:
			a.toggleHidden(a.order[a.customizeSel])
		}
	}
}

func (a *App) toggleHidden(id string) {
	if a.hidden[id] {
		delete(a.hidden, id)
	} else {
		a.hidden[id] = true
	}
	if len(a.visibleTools()) == 0 {
		delete(a.hidden, id)
	}
	if a.hidden[a.selID] {
		if vis := a.visibleTools(); len(vis) > 0 {
			a.selID = vis[0].ID()
		}
	}
	a.savePrefs()
	a.Invalidate()
}

func (a *App) moveTool(i, delta int) {
	j := i + delta
	if i < 0 || i >= len(a.order) || j < 0 || j >= len(a.order) {
		return
	}
	a.order[i], a.order[j] = a.order[j], a.order[i]
	a.customizeSel = j
	a.savePrefs()
	a.Invalidate()
}

func (a *App) customizeOverlay(gtx layout.Context) {
	th := a.th
	sz := gtx.Constraints.Max
	for a.customizeScrim.Clicked(gtx) {
		a.closeCustomize()
	}
	a.customizeScrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		ui.Fill(gtx, th.Palette.Scrim, image.Rectangle{Max: sz})
		return layout.Dimensions{Size: sz}
	})
	w := gtx.Dp(unit.Dp(430))
	h := gtx.Dp(unit.Dp(60)) + len(a.order)*gtx.Dp(unit.Dp(42)) + gtx.Dp(unit.Dp(42))
	if h > sz.Y-gtx.Dp(60) {
		h = sz.Y - gtx.Dp(60)
	}
	x := (sz.X - w) / 2
	y := (sz.Y - h) / 2
	rect := image.Rect(x, y, x+w, y+h)
	ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(12))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(12), 1)
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	head := gtx.Dp(unit.Dp(56))
	layout.Inset{Left: unit.Dp(18), Right: unit.Dp(16), Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "Sidebar", th.Type.Large, th.Palette.Fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "Show, hide and reorder tools. Saved automatically.", th.Type.Small, th.Palette.Faint, false)
			}),
		)
	})
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, head, w, head+1))
	if len(a.custRow) < len(a.order) {
		a.custRow = append(a.custRow, make([]widget.Clickable, len(a.order)-len(a.custRow))...)
		a.custUp = append(a.custUp, make([]widget.Clickable, len(a.order)-len(a.custUp))...)
		a.custDown = append(a.custDown, make([]widget.Clickable, len(a.order)-len(a.custDown))...)
	}
	listRect := image.Rect(6, head+6, w-6, h-gtx.Dp(unit.Dp(42)))
	shellRectLayout(gtx, listRect, func(gtx layout.Context) layout.Dimensions {
		rowH := gtx.Dp(unit.Dp(40))
		for i := range a.order {
			id := a.order[i]
			t, ok := a.reg.Get(id)
			if !ok {
				continue
			}
			rowRect := image.Rect(0, i*rowH, listRect.Dx(), (i+1)*rowH)
			shellRectLayout(gtx, rowRect, func(gtx layout.Context) layout.Dimensions {
				if i == a.customizeSel {
					ui.RRect(gtx, th.Palette.Selection, image.Rectangle{Max: rowRect.Size()}, gtx.Dp(6))
				}
				for a.custRow[i].Clicked(gtx) {
					a.customizeSel = i
					a.toggleHidden(id)
				}
				for a.custUp[i].Clicked(gtx) {
					a.moveTool(i, -1)
				}
				for a.custDown[i].Clicked(gtx) {
					a.moveTool(i, 1)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.custSmall(gtx, &a.custUp[i], true, "Move up")
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(2)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.custSmall(gtx, &a.custDown[i], false, "Move down")
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.custRow[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return ui.CenterRow(gtx, image.Rectangle{Max: gtx.Constraints.Max}, unit.Dp(2), unit.Dp(4), func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										sz := gtx.Dp(16)
										box := image.Rect(0, 0, sz, sz)
										ui.RRect(gtx, th.Palette.PanelRaised, box, gtx.Dp(3))
										ui.Border(gtx, th.Palette.Border, box, gtx.Dp(3), 1)
										if !a.hidden[id] {
											ui.Fill(gtx, th.Palette.Accent, box.Inset(3))
										}
										return layout.Dimensions{Size: box.Size()}
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										c := th.Palette.Fg
										if a.hidden[id] {
											c = th.Palette.Faint
										}
										return a.ui.Label(gtx, t.Name(), th.Type.Body, c, false)
									}),
								)
							})
						})
					}),
				)
			})
		}
		return layout.Dimensions{Size: listRect.Size()}
	})
	foot := image.Rect(0, h-gtx.Dp(unit.Dp(42)), w, h)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(foot.Min.X, foot.Min.Y, foot.Max.X, foot.Min.Y+1))
	shellRectLayout(gtx, foot, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = foot.Dy()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, "space show/hide   shift+↑↓ reorder   esc close", th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	})
}

func (a *App) custSmall(gtx layout.Context, c *widget.Clickable, up bool, label string) layout.Dimensions {
	sz := gtx.Dp(unit.Dp(26))
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	rect := image.Rectangle{Max: image.Pt(sz, sz)}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			ui.RRect(gtx, a.th.Palette.PanelRaised, rect, gtx.Dp(5))
		}
		col := a.th.Palette.Muted
		if c.Hovered() {
			col = a.th.Palette.Fg
		}
		cx := sz / 2
		cy := sz / 2
		d := gtx.Dp(4)
		var p clip.Path
		p.Begin(gtx.Ops)
		if up {
			p.MoveTo(f32.Pt(float32(cx), float32(cy-d)))
			p.LineTo(f32.Pt(float32(cx+d), float32(cy+d)))
			p.LineTo(f32.Pt(float32(cx-d), float32(cy+d)))
		} else {
			p.MoveTo(f32.Pt(float32(cx), float32(cy+d)))
			p.LineTo(f32.Pt(float32(cx+d), float32(cy-d)))
			p.LineTo(f32.Pt(float32(cx-d), float32(cy-d)))
		}
		p.Close()
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

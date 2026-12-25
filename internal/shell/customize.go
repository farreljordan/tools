package shell

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/ui"
)

// Sidebar edit mode: the pencil next to Tools (or Settings → Customize…) turns the tool
// list into an editable one, in place. Every tool is listed, hidden ones
// dimmed; drag a row to reorder, click its eye to show or hide it, then
// Done. Keys: ↑↓ select, Shift+↑↓ move, Space show/hide, Enter or Esc done.
// Every change is saved immediately.

const (
	editRowDp unit.Dp = 38
	editGapDp unit.Dp = 3
	editEyeDp unit.Dp = 30 // the eye button's column, at the row's right
)

// railEdit is the drag state of sidebar edit mode.
type railEdit struct {
	dragging bool
	dragID   string
	// expanded is set when edit mode opened a collapsed sidebar, so Done
	// collapses it again.
	expanded bool
	eyes     map[string]*widget.Clickable
	done     widget.Clickable
}

// startCustomize turns sidebar edit mode on.
func (a *App) startCustomize() {
	if a.customizeOpen {
		return
	}
	a.customizeOpen = true
	a.customizeSel = 0
	for i, id := range a.order {
		if id == a.selID {
			a.customizeSel = i
		}
	}
	a.edit.expanded = a.railCollapsed
	a.railCollapsed = false
	a.Invalidate()
}

// closeCustomize leaves edit mode.
func (a *App) closeCustomize() {
	a.customizeOpen = false
	a.edit.dragging = false
	if a.edit.expanded {
		a.railCollapsed = true
		a.edit.expanded = false
	}
	a.savePrefs()
	a.Invalidate()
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
		case e.Name == key.NameEscape, e.Name == key.NameReturn, e.Name == key.NameEnter:
			a.closeCustomize()
			return
		case e.Name == key.NameUpArrow && e.Modifiers.Contain(key.ModShift):
			a.moveTool(a.customizeSel, -1)
		case e.Name == key.NameDownArrow && e.Modifiers.Contain(key.ModShift):
			a.moveTool(a.customizeSel, 1)
		case e.Name == key.NameUpArrow:
			if a.customizeSel > 0 {
				a.customizeSel--
			}
		case e.Name == key.NameDownArrow:
			if a.customizeSel < n-1 {
				a.customizeSel++
			}
		case e.Name == key.NameSpace:
			if a.customizeSel >= 0 && a.customizeSel < n {
				a.toggleHidden(a.order[a.customizeSel])
			}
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

// editHeader is "TOOLS … Done" at the top of the list in edit mode.
func (a *App) editHeader(gtx layout.Context) layout.Dimensions {
	for a.edit.done.Clicked(gtx) {
		a.closeCustomize()
	}
	return layout.Inset{Bottom: unit.Dp(6), Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.ui.Label(gtx, "Tools", a.th.Type.Small, a.th.Palette.Faint, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.ui.Button(gtx, &a.edit.done, ui.ButtonStyle{Label: "Done", Icon: ui.IconCheck, Compact: true, Variant: ui.BtnPrimary})
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "Drag to reorder · eye hides", a.th.Type.Micro, a.th.Palette.Faint, false)
			}),
		)
	})
}

// editList draws every tool as a draggable row. One pointer handler covers
// the whole list, so the dragged row can move under the pointer while the
// coordinates stay put.
func (a *App) editList(gtx layout.Context) layout.Dimensions {
	rowH, gap := gtx.Dp(editRowDp), gtx.Dp(editGapDp)
	pitch := rowH + gap
	w := gtx.Constraints.Max.X
	n := len(a.order)
	size := image.Pt(w, max(n*pitch-gap, 0))
	eyeW := gtx.Dp(editEyeDp)
	if a.edit.eyes == nil {
		a.edit.eyes = map[string]*widget.Clickable{}
	}

	rowAt := func(y float32) int {
		i := int(y) / pitch
		return min(max(i, 0), n-1)
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.edit, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || n == 0 {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if int(e.Position.X) >= w-eyeW {
				continue // the eye button handles its own clicks
			}
			i := rowAt(e.Position.Y)
			a.edit.dragging = true
			a.edit.dragID = a.order[i]
			a.customizeSel = i
		case pointer.Drag:
			if !a.edit.dragging {
				continue
			}
			to := rowAt(e.Position.Y)
			cur := -1
			for i, id := range a.order {
				if id == a.edit.dragID {
					cur = i
				}
			}
			for cur >= 0 && cur < to {
				a.order[cur], a.order[cur+1] = a.order[cur+1], a.order[cur]
				cur++
			}
			for cur > to {
				a.order[cur], a.order[cur-1] = a.order[cur-1], a.order[cur]
				cur--
			}
			a.customizeSel = cur
			a.Invalidate()
		case pointer.Release, pointer.Cancel:
			if a.edit.dragging {
				a.edit.dragging = false
				a.savePrefs()
				a.Invalidate()
			}
		}
	}

	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.edit)
	cursor := pointer.CursorGrab
	if a.edit.dragging {
		cursor = pointer.CursorGrabbing
	}
	cursor.Add(gtx.Ops)
	area.Pop()

	for i, id := range a.order {
		t, ok := a.reg.Get(id)
		if !ok {
			continue
		}
		eye := a.edit.eyes[id]
		if eye == nil {
			eye = new(widget.Clickable)
			a.edit.eyes[id] = eye
		}
		for eye.Clicked(gtx) {
			a.customizeSel = i
			a.toggleHidden(id)
		}
		hidden := a.hidden[id]
		dragged := a.edit.dragging && id == a.edit.dragID
		off := op.Offset(image.Pt(0, i*pitch)).Push(gtx.Ops)
		rect := image.Rect(0, 0, w, rowH)
		switch {
		case dragged:
			ui.RRect(gtx, a.th.Palette.PanelRaised, rect, gtx.Dp(7))
			ui.Border(gtx, a.th.Palette.AccentText, rect, gtx.Dp(7), 1)
		case i == a.customizeSel:
			ui.RRect(gtx, a.th.Palette.Selection, rect, gtx.Dp(7))
		}
		rowGtx := gtx
		rowGtx.Constraints = layout.Exact(rect.Size())
		ui.CenterRow(rowGtx, rect, unit.Dp(6), unit.Dp(4), func(gtx layout.Context) layout.Dimensions {
			fg := a.th.Palette.Fg
			if hidden {
				fg = a.th.Palette.Faint
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.dragHandle(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(unit.Dp(26))
					return ui.CenterBox(gtx, image.Pt(sz, sz), func(gtx layout.Context) layout.Dimensions {
						box := image.Rect(0, 0, sz, sz)
						ink := a.th.Palette.Muted
						if hidden {
							ink = fg
						}
						return ui.CenterBox(gtx, box.Size(), func(gtx layout.Context) layout.Dimensions {
							return a.ui.Strong(gtx, t.Icon().Glyph, unit.Sp(13), ink, true)
						})
					})
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(9)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, t.Name(), a.th.Type.Body, fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic, label := ui.IconVisible, "Hide "+t.Name()
					if hidden {
						ic, label = ui.IconHidden, "Show "+t.Name()
					}
					return a.ui.IconBtn(gtx, eye, ic, label, "", 26, false)
				}),
			)
		})
		// The row's own name for screen readers and tests.
		sem := clip.Rect(image.Rect(0, 0, w-eyeW, rowH)).Push(gtx.Ops)
		semantic.LabelOp("Drag " + t.Name()).Add(gtx.Ops)
		sem.Pop()
		off.Pop()
	}
	return layout.Dimensions{Size: size}
}

// dragHandle draws the six-dot grip at the start of an editable row.
func (a *App) dragHandle(gtx layout.Context) layout.Dimensions {
	dot := gtx.Dp(unit.Dp(2.5))
	step := gtx.Dp(unit.Dp(5))
	sz := image.Pt(step+dot, 2*step+dot)
	col := a.th.Palette.Faint
	for r := 0; r < 3; r++ {
		for c := 0; c < 2; c++ {
			p := image.Pt(c*step, r*step)
			ui.RRect(gtx, col, image.Rectangle{Min: p, Max: p.Add(image.Pt(dot, dot))}, dot/2)
		}
	}
	return layout.Dimensions{Size: sz}
}

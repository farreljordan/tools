package json

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type newAction struct {
	label    string
	shortcut string
	run      func(layout.Context)
}

func (t *Tool) newActions() []newAction {
	return []newAction{
		{"Paste from clipboard", "Ctrl+V", func(gtx layout.Context) { t.requestPaste(gtx) }},
		{"New blank document", "Ctrl+N", func(gtx layout.Context) { t.newDocument(gtx) }},
		{"Saved files", "L", func(gtx layout.Context) { t.openLibrary(gtx) }},
		{"Open from disk…", "Ctrl+O", func(gtx layout.Context) { t.openPathBar(gtx) }},
	}
}

func (t *Tool) closeNewMenu(gtx layout.Context) {
	t.newMenuOpen = false
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) handleNewMenuKeys(gtx layout.Context) {
	items := t.newActions()
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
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
		switch e.Name {
		case key.NameEscape:
			t.closeNewMenu(gtx)
			return
		case key.NameUpArrow:
			if t.newMenuSel > 0 {
				t.newMenuSel--
			}
		case key.NameDownArrow:
			if t.newMenuSel < len(items)-1 {
				t.newMenuSel++
			}
		case key.NameReturn, key.NameEnter:
			if t.newMenuSel >= 0 && t.newMenuSel < len(items) {
				it := items[t.newMenuSel]
				t.closeNewMenu(gtx)
				it.run(gtx)
				return
			}
		}
	}
}

func (t *Tool) newTabMenu(gtx layout.Context, env tool.Env) {
	th := env.Theme
	sz := gtx.Constraints.Max
	for t.newMenuScrim.Clicked(gtx) {
		t.closeNewMenu(gtx)
	}
	t.newMenuScrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		ui.Fill(gtx, th.Palette.Scrim, image.Rectangle{Max: sz})
		return layout.Dimensions{Size: sz}
	})
	items := t.newActions()
	w := gtx.Dp(unit.Dp(230))
	h := gtx.Dp(unit.Dp(8)) + len(items)*gtx.Dp(unit.Dp(34)) + gtx.Dp(unit.Dp(8))
	x := t.newMenuAnchor.X
	if x+w > sz.X-gtx.Dp(12) {
		x = sz.X - w - gtx.Dp(12)
	}
	y := t.newMenuAnchor.Y + gtx.Dp(4)
	if y+h > sz.Y-gtx.Dp(12) {
		y = sz.Y - h - gtx.Dp(12)
	}
	rect := image.Rect(x, y, x+w, y+h)
	ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(10))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(10), 1)
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	if len(t.newMenuClicks) < len(items) {
		t.newMenuClicks = append(t.newMenuClicks, make([]widget.Clickable, len(items)-len(t.newMenuClicks))...)
	}
	layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, func() []layout.FlexChild {
			out := make([]layout.FlexChild, 0, len(items))
			for i := range items {
				i := i
				it := items[i]
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for t.newMenuClicks[i].Clicked(gtx) {
						t.closeNewMenu(gtx)
						it.run(gtx)
					}
					h := gtx.Dp(unit.Dp(34))
					rect := image.Rect(0, 0, gtx.Constraints.Max.X, h)
					if i == t.newMenuSel {
						ui.Fill(gtx, th.Palette.Selection, rect)
					}
					return t.newMenuClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						ui.CenterRow(gtx, rect, unit.Dp(12), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, it.label, th.Type.Body, th.Palette.Fg, false)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return env.UI.Keycap(gtx, it.shortcut)
								}),
							)
						})
						semantic.ClassOp(semantic.Button).Add(gtx.Ops)
						semantic.LabelOp(it.label).Add(gtx.Ops)
						return layout.Dimensions{Size: rect.Size()}
					})
				}))
			}
			return out
		}()...)
	})
}

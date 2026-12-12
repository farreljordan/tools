package base64

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type panelAct struct {
	label    string
	shortcut string
	variant  ui.ButtonVariant
	run      func(layout.Context)
}

func (t *Tool) panelActions() []panelAct {
	return []panelAct{
		{"Open image", "Ctrl+I", ui.BtnSecondary, func(gtx layout.Context) {
			t.imgBar = true
			t.imgFocus = true
			if t.host != nil {
				t.host.CaptureKeyboard(true)
			}
		}},
		{"Encode", "Ctrl+E", ui.BtnPrimary, func(gtx layout.Context) { t.encode() }},
		{"Decode", "Ctrl+D", ui.BtnSecondary, func(gtx layout.Context) { t.decode() }},
		{"Copy output", "Ctrl+Shift+C", ui.BtnSecondary, func(gtx layout.Context) { t.copy(gtx) }},
		{"Swap panes", "Ctrl+Shift+X", ui.BtnSecondary, func(gtx layout.Context) { t.swap() }},
		{"Clear", "", ui.BtnDanger, func(gtx layout.Context) {
			t.input.SetText("")
			t.output.SetText("")
			t.err = ""
			t.imageData = nil
			t.imageName = ""
			t.img = nil
			t.imgOp = imageOpZero()
		}},
	}
}

func (t *Tool) rightPanel(gtx layout.Context, env tool.Env) {
	th := env.Theme
	headH := gtx.Dp(unit.Dp(38))
	ui.CenterRow(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, headH), unit.Dp(10), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		for t.rightTabs[0].Clicked(gtx) {
			t.rightTab = 0
		}
		for t.rightTabs[1].Clicked(gtx) {
			t.rightTab = 1
		}
		return env.UI.Segmented(gtx, 26, 0, t.rightTab,
			ui.Segment{Label: "Options", Click: &t.rightTabs[0]},
			ui.Segment{Label: "Actions", Click: &t.rightTabs[1]},
		)
	})
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, headH, gtx.Constraints.Max.X, headH+1))
	body := image.Rect(0, headH+1, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if body.Dy() <= 0 {
		return
	}
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		off := op.Offset(body.Min).Push(gtx.Ops)
		defer off.Pop()
		gtx.Constraints = layout.Constraints{Max: body.Size()}
		if t.rightTab == 0 {
			t.optionsPanel(gtx, env)
		} else {
			t.actionsPanel(gtx, env)
		}
	}()
}

func (t *Tool) optionsPanel(gtx layout.Context, env tool.Env) {
	th := env.Theme
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SectionHeader(gtx, "ENCODING")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.urlClick.Clicked(gtx) {
					t.urlSafe = !t.urlSafe
				}
				return env.UI.ToggleRow(gtx, &t.urlClick, "URL-safe alphabet", "", t.urlSafe)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.wrapClick.Clicked(gtx) {
					t.wrap = !t.wrap
				}
				return env.UI.ToggleRow(gtx, &t.wrapClick, "Wrap at 76 chars", "", t.wrap)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.dataClick.Clicked(gtx) {
					t.dataURI = !t.dataURI
				}
				return env.UI.ToggleRow(gtx, &t.dataClick, "Data URI prefix", "", t.dataURI)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SectionHeader(gtx, "PREVIEW")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.img == nil {
					return env.UI.LabelMax(gtx, "Open a PNG, JPEG or GIF to see a preview and encode it.", th.Type.Small, th.Palette.Faint, false, 3)
				}
				sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(150)))
				box := image.Rectangle{Max: sz}
				ui.RRect(gtx, th.Palette.PanelRaised, box, gtx.Dp(6))
				ui.Border(gtx, th.Palette.Border, box, gtx.Dp(6), 1)
				inner := box.Inset(gtx.Dp(6))
				defer clip.Rect(inner).Push(gtx.Ops).Pop()
				gtx.Constraints = layout.Exact(inner.Size())
				return widget.Image{Src: t.imgOp, Fit: widget.Contain}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.imageName == "" {
					return layout.Dimensions{}
				}
				return env.UI.LabelMax(gtx, t.imageName, th.Type.Micro, th.Palette.Faint, false, 2)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.err == "" {
					return layout.Dimensions{}
				}
				return env.UI.LabelMax(gtx, t.err, th.Type.Small, th.Palette.Error, false, 3)
			}),
		)
	})
}

func (t *Tool) actionsPanel(gtx layout.Context, env tool.Env) {
	items := t.panelActions()
	if len(t.panelClicks) < len(items) {
		t.panelClicks = append(t.panelClicks, make([]widget.Clickable, len(items)-len(t.panelClicks))...)
	}
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx, func() []layout.FlexChild {
			out := make([]layout.FlexChild, 0, len(items))
			for i := range items {
				i := i
				it := items[i]
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for t.panelClicks[i].Clicked(gtx) {
						it.run(gtx)
					}
					return env.UI.ActionRow(gtx, &t.panelClicks[i], it.label, it.shortcut, it.variant)
				}))
			}
			return out
		}()...)
	})
}

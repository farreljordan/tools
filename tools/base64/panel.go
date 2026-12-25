package base64

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// rightPanel is the side panel: the same header, tabs and sections as the
// JSON tool's panel.
func (t *Tool) rightPanel(gtx layout.Context, env tool.Env) {
	for i := range t.rightTabs {
		for t.rightTabs[i].Clicked(gtx) {
			t.rightTab = i
		}
	}
	for t.btn("panel.close").Clicked(gtx) {
		t.rightOpen = false
	}
	tabs := []ui.Segment{
		{Label: "Options", Click: &t.rightTabs[0]},
		{Label: "Actions", Click: &t.rightTabs[1]},
	}
	body := env.UI.PanelHeader(gtx, tabs, t.rightTab, t.btn("panel.close"), ui.Key("\\"))
	if body.Dy() <= 0 {
		return
	}
	var sections []layout.Widget
	if t.rightTab == 0 {
		sections = t.optionsSections(env)
	} else {
		sections = t.actionSections(env)
	}
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		return env.UI.List(gtx, &t.rightList, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
			top := unit.Dp(14)
			if i > 0 {
				top = 10
			}
			return layout.Inset{Top: top, Bottom: unit.Dp(4), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, sections[i])
		})
	})
}

func (t *Tool) optionsSections(env tool.Env) []layout.Widget {
	th := env.Theme
	toggle := func(id, label, hint string, on *bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			c := t.btn(id)
			for c.Clicked(gtx) {
				*on = !*on
			}
			// A little vertical breathing room between switches; without it
			// the 22dp tracks nearly touch at 125% scaling.
			return layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if c.Hovered() {
						pointerCursor(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Fg, false)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if hint == "" {
										return layout.Dimensions{}
									}
									return env.UI.Label(gtx, hint, th.Type.Micro, th.Palette.Faint, false)
								}),
							)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return env.UI.Switch(gtx, c, label, *on, c.Hovered())
						}),
					)
				})
			})
		}
	}
	encoding := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "Encoding") }),
			layout.Rigid(toggle("o.url", "URL-safe alphabet", "", &t.urlSafe)),
			layout.Rigid(toggle("o.wrap", "Wrap at 76 chars", "", &t.wrap)),
			layout.Rigid(toggle("o.data", "Data URI prefix", "", &t.dataURI)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, "Decode accepts every alphabet, padded or not, and data: URIs.", th.Type.Micro, th.Palette.Faint, false, 2)
				})
			}),
		)
	}
	preview := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "Image") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.img == nil {
					return env.UI.LabelMax(gtx, "Open a PNG, JPEG or GIF ("+ui.Key("I")+") to encode it, or decode Base64 of an image to see it here.", th.Type.Small, th.Palette.Faint, false, 3)
				}
				sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(150)))
				box := image.Rectangle{Max: sz}
				ui.RRect(gtx, th.Palette.PanelRaised, box, gtx.Dp(6))
				ui.Border(gtx, th.Palette.Border, box, gtx.Dp(6), 1)
				inner := box.Inset(gtx.Dp(6))
				defer clip.Rect(inner).Push(gtx.Ops).Pop()
				igtx := gtx
				igtx.Constraints = layout.Exact(inner.Size())
				widget.Image{Src: t.imgOp, Fit: widget.Contain}.Layout(igtx)
				return layout.Dimensions{Size: sz}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.imageName == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, t.imageName, th.Type.Micro, th.Palette.Faint, false, 2)
				})
			}),
		)
	}
	return []layout.Widget{encoding, preview}
}

// commands is everything the tool can do, for the Actions tab and the search
// palette.
func (t *Tool) commands() (convert, more []tool.Command) {
	noOut := t.out.Editor.Len() == 0
	empty := noOut && t.in.Editor.Len() == 0 && t.imageData == nil
	return []tool.Command{
		{Label: "Encode", Shortcut: ui.Key("E"), Icon: ui.IconCode, Run: func(layout.Context) { t.encode() }},
		{Label: "Decode", Shortcut: ui.Key("D"), Icon: ui.IconRename, Run: func(layout.Context) { t.decode() }},
		{Label: "Swap panes", Shortcut: ui.Key("Shift+X"), Icon: ui.IconSwap, Disabled: empty, Run: func(layout.Context) { t.swap() }},
	}, []tool.Command{
		{Label: "Copy output", Shortcut: ui.Key("Shift+C"), Icon: ui.IconCopy, Disabled: noOut, Run: t.copy},
		{Label: "Encode an image…", Shortcut: ui.Key("I"), Icon: ui.IconImage, Run: t.toggleImageBar},
		{Label: "Clear", Icon: ui.IconClear, Disabled: empty, Run: func(layout.Context) { t.clear() }},
	}
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	convert, more := t.commands()
	return append(convert, more...)
}

func (t *Tool) actionSections(env tool.Env) []layout.Widget {
	group := func(title string, cmds []tool.Command) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			items := make([]ui.GridItem, len(cmds))
			for i, cmd := range cmds {
				c := t.btn("a." + cmd.Label)
				for c.Clicked(gtx) {
					cmd.Run(gtx)
				}
				items[i] = ui.GridItem{Click: c, Label: cmd.Label, Shortcut: cmd.Shortcut, Icon: cmd.Icon, Disabled: cmd.Disabled}
			}
			return env.UI.ActionList(gtx, title, items)
		}
	}
	convert, more := t.commands()
	return []layout.Widget{group("Convert", convert), group("More", more)}
}

// Settings is the Base64 section of the shell's Settings page: the defaults
// a new session starts with (the panel's toggles change the current one).
func (t *Tool) Settings() []tool.Setting {
	b := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	save := func(f func(p *prefs.Settings)) {
		if p, err := prefs.Load(); err == nil {
			f(&p)
			_ = prefs.Save(p)
		}
	}
	return []tool.Setting{
		{Label: "Alphabet", Hint: "Used when encoding · decoding accepts both", Kind: tool.SettingChoice,
			Options: []string{"URL-safe", "Standard"}, Choice: b(!t.urlSafe), Set: func(v int) {
				t.urlSafe = v == 0
				save(func(p *prefs.Settings) { p.Base64Standard = !t.urlSafe })
			}},
		{Label: "Wrap output at 76 chars", Hint: "MIME style line breaks", Kind: tool.SettingToggle, On: t.wrap, Set: func(v int) {
			t.wrap = v == 1
			save(func(p *prefs.Settings) { p.Base64Wrap = t.wrap })
		}},
		{Label: "Line numbers", Hint: "In the input and output panes", Kind: tool.SettingToggle, On: t.lineNums, Set: func(v int) {
			t.lineNums = v == 1
			save(func(p *prefs.Settings) { p.Base64LineNumbers = t.lineNums })
		}},
	}
}

func pointerCursor(gtx layout.Context) { pointer.CursorPointer.Add(gtx.Ops) }

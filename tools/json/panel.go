package json

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type panelAction struct {
	label    string
	shortcut string
	variant  ui.ButtonVariant
	run      func(layout.Context)
}

func (t *Tool) panelActions() []panelAction {
	return []panelAction{
		{"New blank JSON", "Ctrl+N", ui.BtnSecondary, func(gtx layout.Context) { t.newDocument(gtx) }},
		{"Paste from clipboard", "Ctrl+V", ui.BtnPrimary, func(gtx layout.Context) { t.requestPaste(gtx) }},
		{"Open from disk", "Ctrl+O", ui.BtnSecondary, func(gtx layout.Context) { t.openPathBar(gtx) }},
		{"Search all files", "Ctrl+K", ui.BtnSecondary, func(gtx layout.Context) { t.openGlobalSearch(gtx) }},
		{"Save to library", "Ctrl+S", ui.BtnSecondary, func(gtx layout.Context) { t.startSave(gtx) }},
		{"Find in file", "Ctrl+F", ui.BtnSecondary, func(gtx layout.Context) { t.openFind(gtx) }},
		{"Copy all", "Ctrl+Shift+C", ui.BtnSecondary, func(gtx layout.Context) { t.copyAll(gtx) }},
		{"Copy as escaped string", "", ui.BtnSecondary, func(gtx layout.Context) { t.escapeCopy(gtx) }},
		{"Unescape to new tab", "", ui.BtnSecondary, func(gtx layout.Context) { t.unescapeToNew(gtx) }},
		{"Format (pretty)", "", ui.BtnSecondary, func(gtx layout.Context) { t.formatJSON(true) }},
		{"Minify", "", ui.BtnSecondary, func(gtx layout.Context) { t.formatJSON(false) }},
		{"Validate", "", ui.BtnSecondary, func(gtx layout.Context) { t.validateNow() }},
		{"Rename…", "F2", ui.BtnSecondary, func(gtx layout.Context) { t.startRename(gtx) }},
		{"Delete…", "Del", ui.BtnDanger, func(gtx layout.Context) { t.startDelete(gtx) }},
		{"Library", "L", ui.BtnSecondary, func(gtx layout.Context) { t.openLibrary(gtx) }},
	}
}

func (t *Tool) detail(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, image.Rectangle{Max: gtx.Constraints.Max})
	headH := gtx.Dp(unit.Dp(40))
	head := image.Rect(0, 0, gtx.Constraints.Max.X, headH)
	ui.CenterRow(gtx, head, unit.Dp(12), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
		for t.rightTabs[0].Clicked(gtx) {
			t.rightTab = 0
		}
		for t.rightTabs[1].Clicked(gtx) {
			t.rightTab = 1
		}
		for t.rightTabs[2].Clicked(gtx) {
			t.rightTab = 2
		}
		for t.rightClose.Clicked(gtx) {
			t.rightOpen = false
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Segmented(gtx, 26, 0, t.rightTab,
					ui.Segment{Label: "Inspect", Click: &t.rightTabs[0]},
					ui.Segment{Label: "Actions", Click: &t.rightTabs[1]},
					ui.Segment{Label: "File", Click: &t.rightTabs[2]},
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.IconButton(gtx, &t.rightClose, "×", "Close right panel", 24, false)
			}),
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
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: body.Size()}
		switch t.rightTab {
		case 1:
			t.actionsPanel(cgtx, env)
		case 2:
			t.filePanel(cgtx, env, d)
		default:
			t.inspector(cgtx, env, d)
		}
	}()
}

func (t *Tool) actionsPanel(gtx layout.Context, env tool.Env) {
	th := env.Theme
	items := t.panelActions()
	if len(t.panelClicks) < len(items) {
		t.panelClicks = append(t.panelClicks, make([]widget.Clickable, len(items)-len(t.panelClicks))...)
	}
	_ = th
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.rightList.Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
			it := items[i]
			for t.panelClicks[i].Clicked(gtx) {
				it.run(gtx)
			}
			return layout.Inset{Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.ActionRow(gtx, &t.panelClicks[i], it.label, it.shortcut, it.variant)
			})
		})
	})
}

func (t *Tool) filePanel(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SectionHeader(gtx, "FILE")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, d.Label(), th.Type.Medium, th.Palette.Fg, true)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.fileField(gtx, env, "location", documentLocation(d))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.fileField(gtx, env, "size", formatBytes(d.Size()))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.fileField(gtx, env, "storage", documentStorage(d))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				group := d.libraryGroup
				if group == "" {
					group = "Not stored yet"
				}
				return t.fileField(gtx, env, "library folder", group)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SectionHeader(gtx, "DEFAULT VIEW")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.defTreeClick.Clicked(gtx) {
					t.setDefaultView(false)
				}
				for t.defRawClick.Clicked(gtx) {
					t.setDefaultView(true)
				}
				active := 0
				if t.defaultRaw {
					active = 1
				}
				return env.UI.Segmented(gtx, 28, 0, active,
					ui.Segment{Label: "Tree", Click: &t.defTreeClick},
					ui.Segment{Label: "Raw", Click: &t.defRawClick},
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "RAW STARTS AS", th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.defReadClick.Clicked(gtx) {
					t.setDefaultEditable(false)
				}
				for t.defEditClick.Clicked(gtx) {
					t.setDefaultEditable(true)
				}
				active := 0
				if t.defaultEditable {
					active = 1
				}
				return env.UI.Segmented(gtx, 28, 0, active,
					ui.Segment{Label: "Read-only", Click: &t.defReadClick},
					ui.Segment{Label: "Editable", Click: &t.defEditClick},
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("%d open file(s)", t.DocCount()), th.Type.Small, th.Palette.Faint, false)
			}),
		)
	})
}

func (t *Tool) fileField(gtx layout.Context, env tool.Env, label, value string) layout.Dimensions {
	th := env.Theme
	return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, label, th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.LabelMax(gtx, value, th.Type.Small, th.Palette.Muted, true, 3)
			}),
		)
	})
}

// documentLocation keeps OS paths out of the normal UI. Pasted documents are
// described by state; only files explicitly opened from disk show a path.
func documentLocation(d *Document) string {
	switch {
	case d.libraryPath != "":
		group := d.libraryGroup
		if group == "" {
			group = "Root"
		}
		return "Library · " + group
	case d.tempPath != "":
		return "Pasted · not stored yet"
	default:
		return d.Path
	}
}

func documentStorage(d *Document) string {
	switch {
	case d.libraryPath != "":
		return "in-app library · memory-mapped"
	case d.tempPath != "":
		return "temporary · save to library"
	default:
		return "original file · memory-mapped"
	}
}

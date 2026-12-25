package json

import (
	"fmt"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// The side panel is the same in Tree and Raw: Inspect, Actions and File tabs.
// It is hidden only by the user (Panel button in the tab strip, Cmd/Ctrl+\).

func (t *Tool) detail(gtx layout.Context, env tool.Env, d *Document) {
	for i := range t.rightTabs {
		for t.rightTabs[i].Clicked(gtx) {
			t.rightTab = i
		}
	}
	for t.rightClose.Clicked(gtx) {
		t.togglePanel()
	}
	tabs := []ui.Segment{
		{Label: "Inspect", Click: &t.rightTabs[0]},
		{Label: "Actions", Click: &t.rightTabs[1]},
		{Label: "Replace", Click: &t.rightTabs[2]},
		{Label: "File", Click: &t.rightTabs[3]},
	}
	body := env.UI.PanelHeader(gtx, tabs, t.rightTab, &t.rightClose, ui.Key("\\"))
	if body.Dy() <= 0 {
		return
	}
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		off := op.Offset(body.Min).Push(gtx.Ops)
		defer off.Pop()
		cgtx := gtx
		cgtx.Constraints = layout.Exact(body.Size())
		switch t.rightTab {
		case 1:
			t.actionsPanel(cgtx, env, d)
		case rightTabReplace:
			t.rewritePanel(cgtx, env, d)
		case 3:
			t.filePanel(cgtx, env, d)
		default:
			t.inspector(cgtx, env, d)
		}
	}()
}

// panelList lays out sections in the shared scrolling list with consistent
// padding.
func (t *Tool) panelList(gtx layout.Context, env tool.Env, sections []layout.Widget) {
	// The list spans the whole panel so its scrollbar sits on the panel's
	// edge; the padding goes inside each section.
	env.UI.List(gtx, &t.rightList, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
		top := unit.Dp(14)
		if i > 0 {
			top = 10
		}
		return layout.Inset{Top: top, Bottom: unit.Dp(4), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, sections[i])
	})
}

// ---------------------------------------------------------------------------
// Actions

// actionsPanel lists every action, grouped, one per line with its shortcut.
func (t *Tool) actionsPanel(gtx layout.Context, env tool.Env, d *Document) {
	for _, it := range t.actions() {
		if it.header {
			continue
		}
		c := t.btn("a." + it.key())
		for c.Clicked(gtx) {
			t.runCopy(gtx, env.UI, c, it.run)
		}
	}
	// Built again: a click above may have changed what is possible.
	var sections []layout.Widget
	var title string
	var items []ui.GridItem
	flush := func() {
		title, items := title, items
		if len(items) > 0 {
			sections = append(sections, func(gtx layout.Context) layout.Dimensions {
				return env.UI.ActionList(gtx, title, items)
			})
		}
	}
	for _, it := range t.actions() {
		if it.header {
			flush()
			title, items = it.label, nil
			continue
		}
		items = append(items, it.grid(t.btn("a."+it.key())))
	}
	flush()
	t.panelList(gtx, env, sections)
}

// ---------------------------------------------------------------------------
// Inspect

func (t *Tool) inspector(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	p := th.Palette
	if t.rawView {
		t.panelList(gtx, env, []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Strong(gtx, d.Label(), th.Type.Medium, p.Fg, false)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label, level := t.rawState(d)
						return env.UI.Chip(gtx, label, level)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.detailField(gtx, env, "size", formatBytes(d.Size()))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						src := "—"
						if d.EscapedSource() != nil {
							src = "kept · " + formatBytes(len(d.EscapedSource()))
						}
						return t.detailField(gtx, env, "original", src)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.detailField(gtx, env, "stored", documentWhere(d))
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.LabelMax(gtx, "Switch to Tree ("+ui.Key("1")+") to inspect and edit single values.", th.Type.Small, p.Faint, false, 3)
					}),
				)
			},
		})
		return
	}
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		t.panelList(gtx, env, []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, "Select a node in the tree", th.Type.Body, p.Muted, false)
		}})
		return
	}
	n := row.Node
	name := "root"
	if row.Key != "" {
		name = row.Key
	} else if n.KeyStart >= 0 {
		name = t.keyText(d, n)
	} else if n.Depth > 0 {
		name = fmt.Sprintf("[%d]", n.Index)
	}
	t.syncValueEditor(d, row)
	for {
		ev, ok := t.valueEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			t.applyValueEdit(gtx)
		}
	}
	for t.btn("i.apply").Clicked(gtx) {
		t.applyValueEdit(gtx)
	}
	for t.btn("i.copy").Clicked(gtx) {
		t.runCopy(gtx, env.UI, t.btn("i.copy"), t.copySelected)
	}
	for t.btn("i.path").Clicked(gtx) {
		t.runCopy(gtx, env.UI, t.btn("i.path"), t.copyPath)
	}
	for t.btn("i.raw").Clicked(gtx) {
		t.editInRaw(gtx)
	}
	if gtx.Focused(&t.valueEd) && t.host != nil {
		t.host.CaptureKeyboard(true)
	}

	node := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, truncateClean(name, 40), th.Type.Large, p.Fg, true)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "type", n.Kind.String())
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "size", formatBytes(n.Size()))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !n.Kind.container() {
					return layout.Dimensions{}
				}
				kids, done := d.Children(n)
				count := fmt.Sprintf("%d", len(kids))
				if !done {
					count += "+"
				}
				return t.detailField(gtx, env, "children", count)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "path", Path(t.selectedPath(d)))
			}),
		)
	}
	value := func(gtx layout.Context) layout.Dimensions {
		if n.Kind.container() {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "Edit") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, "Add, rename or delete entries right in the tree (right-click, N, D, Del), or edit the whole text in Raw.", th.Type.Small, p.Faint, false, 3)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Button(gtx, t.btn("i.raw"), ui.ButtonStyle{Label: "Edit in Raw", Icon: ui.IconEdit, Shortcut: ui.Key("E"), Stretch: true})
				}),
			)
		}
		hint := "JSON value: number, true, false, null"
		if n.Kind == String {
			hint = "Text (quotes and escapes are added for you)"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "Value") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Input(gtx, &t.valueEd, "", true)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.valueErr != "" {
					return env.UI.LabelMax(gtx, t.valueErr, th.Type.Micro, p.Error, false, 2)
				}
				return env.UI.LabelMax(gtx, hint, th.Type.Micro, p.Faint, false, 2)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, t.btn("i.apply"), ui.ButtonStyle{Label: "Apply", Icon: ui.IconCheck, Shortcut: "Enter", Variant: ui.BtnPrimary, Stretch: true})
			}),
		)
	}
	copies := func(gtx layout.Context) layout.Dimensions {
		return env.UI.ActionList(gtx, "", []ui.GridItem{
			{Click: t.btn("i.copy"), Label: "Copy value", Shortcut: "C", Icon: ui.IconCopy},
			{Click: t.btn("i.path"), Label: "Copy path", Icon: ui.IconLink},
		})
	}
	structure := func(gtx layout.Context) layout.Dimensions {
		if t.treeEditBlock(d) != "" {
			return layout.Dimensions{}
		}
		var grid []ui.GridItem
		for _, it := range t.structureItems(row) {
			it := it
			c := t.btn("s." + it.label)
			for c.Clicked(gtx) {
				it.run(gtx)
			}
			grid = append(grid, it.grid(c))
		}
		if len(grid) == 0 {
			return layout.Dimensions{}
		}
		return env.UI.ActionList(gtx, "Change the tree", grid)
	}
	t.panelList(gtx, env, []layout.Widget{node, copies, value, structure})
}

// valueEditLimit is the largest value the Inspect field and the tree's
// inline editor load: they are single text fields that lay out the whole
// value. Larger values are edited in Raw (up to rawLimit).
const valueEditLimit = 1 << 20

// syncValueEditor loads the selected value into the inline editor when the
// selection changes, without clobbering text the user is typing.
func (t *Tool) syncValueEditor(d *Document, row Row) {
	n := row.Node
	if t.valueFor == n.Start && t.valueDoc == d {
		return
	}
	t.valueFor = n.Start
	t.valueDoc = d
	t.valueErr = ""
	if n.Kind.container() || n.End > len(d.Data()) || n.End <= n.Start {
		t.valueEd.SetText("")
		return
	}
	raw := d.Data()[n.Start:n.End]
	if len(raw) > valueEditLimit {
		t.valueEd.SetText("")
		return
	}
	if n.Kind == String {
		t.valueEd.SetText(decodeStringString(raw))
	} else {
		t.valueEd.SetText(string(raw))
	}
}

func (t *Tool) detailField(gtx layout.Context, env tool.Env, label, value string) layout.Dimensions {
	th := env.Theme
	return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(unit.Dp(64))
				return env.UI.Label(gtx, capitalize(label), th.Type.Small, th.Palette.Faint, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return env.UI.LabelMax(gtx, value, th.Type.Small, th.Palette.Fg, false, 3)
			}),
		)
	})
}

// ---------------------------------------------------------------------------
// File

func (t *Tool) filePanel(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	for t.defTreeClick.Clicked(gtx) {
		t.setDefaultView(false)
	}
	for t.defRawClick.Clicked(gtx) {
		t.setDefaultView(true)
	}
	for t.defReadClick.Clicked(gtx) {
		t.setDefaultEditable(false)
	}
	for t.defEditClick.Clicked(gtx) {
		t.setDefaultEditable(true)
	}
	for t.btn("f.save").Clicked(gtx) {
		t.saveAction(gtx)
	}
	for t.btn("f.library").Clicked(gtx) {
		if d.diskPath != "" {
			// A file opened from disk: put a copy in the Library. The tab
			// then edits that copy; the original file is left alone.
			t.startSave(gtx)
		} else {
			t.openLibrary(gtx)
		}
	}
	info := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Strong(gtx, d.Label(), th.Type.Medium, th.Palette.Fg, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "stored", documentWhere(d))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "size", formatBytes(d.Size()))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				state := "Saved"
				if d.modified {
					state = "Unsaved changes"
				} else if d.libraryPath == "" && d.diskPath == "" {
					state = "Not saved yet"
				}
				return t.detailField(gtx, env, "state", state)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gap := gtx.Dp(6)
				w := (gtx.Constraints.Max.X - gap) / 2
				return layout.Flex{Axis: layout.Horizontal, Gap: gap}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
						return env.UI.ActionRow(gtx, t.btn("f.save"), ui.IconSave, "Save", "", ui.BtnPrimary)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
						label := "Library"
						if d.diskPath != "" {
							label = "Save to Library"
						}
						return env.UI.ActionRow(gtx, t.btn("f.library"), ui.IconLibrary, label, "", ui.BtnSecondary)
					}),
				)
			}),
		)
	}
	defaults := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "New documents open in") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				active := 0
				if t.defaultRaw {
					active = 1
				}
				return env.UI.Segmented(gtx, ui.ControlCompactH, 0, active,
					ui.Segment{Label: "Tree", Click: &t.defTreeClick},
					ui.Segment{Label: "Raw", Click: &t.defRawClick},
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "Raw starts") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				active := 0
				if t.defaultEditable {
					active = 1
				}
				return env.UI.Segmented(gtx, ui.ControlCompactH, 0, active,
					ui.Segment{Label: "Read-only", Click: &t.defReadClick},
					ui.Segment{Label: "Editable", Click: &t.defEditClick},
				)
			}),
		)
	}
	t.panelList(gtx, env, []layout.Widget{info, defaults})
}

// copyPath copies the selected node's path, e.g. $.items[3].name.
func (t *Tool) copyPath(gtx layout.Context) {
	d := t.Active()
	if d == nil || t.rawView {
		return
	}
	path := Path(t.selectedPath(d))
	t.writeClipboard(gtx, path)
	t.notify("Copied path "+ui.Ellipsis(path, 40), ui.LevelSuccess)
}

var _ = key.FocusCmd{}

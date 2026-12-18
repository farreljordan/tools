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

func (t *Tool) actionsPanel(gtx layout.Context, env tool.Env, d *Document) {
	run := func(id string, f func()) {
		for t.btn(id).Clicked(gtx) {
			f()
		}
	}
	run("a.tree", func() { t.setRawView(gtx, false) })
	run("a.raw", func() { t.setRawView(gtx, true) })
	run("a.diff", func() { t.setDiffView(gtx) })
	run("a.edit", func() {
		if t.rawView {
			t.toggleEditing(gtx)
		} else {
			t.editInRaw(gtx)
		}
	})
	run("a.source", func() { t.toggleEscapedView(gtx) })
	run("a.fold", func() { t.foldAll(gtx, false) })
	run("a.unfold", func() { t.foldAll(gtx, true) })
	run("a.find", func() { t.openFind(gtx) })
	run("a.unescape", func() { t.unescapeInPlace(gtx) })
	run("a.escape", func() { t.escapeInPlace(gtx) })
	run("a.pretty", func() { t.formatJSON(true) })
	run("a.minify", func() { t.formatJSON(false) })
	run("a.validate", func() { t.validateNow() })
	run("a.undo", func() { t.undoAction(gtx, false) })
	run("a.redo", func() { t.undoAction(gtx, true) })
	run("a.rewrite", func() { t.openRewrite(gtx) })
	run("a.copy", func() { t.copyCurrent(gtx) })
	run("a.copyesc", func() { t.escapeCopy(gtx) })
	run("a.copysel", func() { t.copySelected(gtx) })
	run("a.copypath", func() { t.copyPath(gtx) })
	run("a.save", func() { t.saveAction(gtx) })
	run("a.saveas", func() { t.startSave(gtx) })
	run("a.rename", func() { t.startRename(gtx) })
	run("a.library", func() { t.openLibrary(gtx) })
	run("a.newtab", func() { t.openStart(gtx) })
	run("a.discard", func() { t.discardEdit(gtx) })
	run("a.delete", func() { t.startDelete(gtx) })
	run("a.close", func() {
		t.mu.RLock()
		i := t.active
		t.mu.RUnlock()
		t.pendingClose = i
	})

	editLabel := "Edit text"
	if t.rawView && t.editing {
		editLabel = "Stop editing"
	}
	view := []ui.GridItem{
		{Click: t.btn("a.tree"), Label: "Tree", Shortcut: ui.Key("1"), Active: !t.rawView && !t.diffView},
		{Click: t.btn("a.raw"), Label: "Raw", Shortcut: ui.Key("2"), Active: t.rawView},
		{Click: t.btn("a.diff"), Label: "Diff", Shortcut: ui.Key("3"), Active: t.diffView},
		{Click: t.btn("a.edit"), Label: editLabel, Shortcut: ui.Key("E"), Active: t.rawView && t.editing},
		{Click: t.btn("a.find"), Label: "Find", Shortcut: ui.Key("F")},
	}
	if t.rawView && t.escapedSrc {
		label := "Show original"
		if t.rawEscaped {
			label = "Show JSON"
		}
		view = append(view, ui.GridItem{Click: t.btn("a.source"), Label: label, Active: t.rawEscaped})
	}
	if !t.rawView {
		view = append(view, ui.GridItem{Click: t.btn("a.unfold"), Label: "Expand all"}, ui.GridItem{Click: t.btn("a.fold"), Label: "Collapse all"})
	}
	transform := []ui.GridItem{
		{Click: t.btn("a.unescape"), Label: "Unescape", Shortcut: ui.Key("Shift+U")},
		{Click: t.btn("a.escape"), Label: "Escape", Shortcut: ui.Key("Shift+E")},
		{Click: t.btn("a.pretty"), Label: "Pretty", Shortcut: ui.Key("Shift+P")},
		{Click: t.btn("a.minify"), Label: "Minify", Shortcut: ui.Key("Shift+M")},
		{Click: t.btn("a.validate"), Label: "Validate"},
		{Click: t.btn("a.rewrite"), Label: "Replace / Redact…"},
		{Click: t.btn("a.undo"), Label: "Undo", Shortcut: ui.Key("Z"), Disabled: !t.canUndo(d)},
		{Click: t.btn("a.redo"), Label: "Redo", Shortcut: ui.Key("Shift+Z"), Disabled: !t.canRedo(d)},
	}
	copyLabel := "Copy document"
	if t.rawView {
		copyLabel = "Copy what Raw shows"
	}
	cp := []ui.GridItem{
		{Click: t.btn("a.copy"), Label: copyLabel, Variant: ui.BtnPrimary, Wide: true},
		{Click: t.btn("a.copyesc"), Label: "Copy escaped"},
		{Click: t.btn("a.copypath"), Label: "Copy path", Disabled: t.rawView},
	}
	if !t.rawView {
		cp = append(cp, ui.GridItem{Click: t.btn("a.copysel"), Label: "Copy value", Wide: true})
	}
	file := []ui.GridItem{
		{Click: t.btn("a.save"), Label: "Save", Shortcut: ui.Key("S")},
		{Click: t.btn("a.saveas"), Label: "Save to Library…"},
		{Click: t.btn("a.rename"), Label: "Rename", Shortcut: "F2"},
		{Click: t.btn("a.library"), Label: "Library", Shortcut: ui.Key("L")},
		{Click: t.btn("a.newtab"), Label: "New tab", Shortcut: ui.Key("T")},
		{Click: t.btn("a.close"), Label: "Close tab", Shortcut: ui.Key("W")},
	}
	if t.rawView && t.editDirty {
		file = append(file, ui.GridItem{Click: t.btn("a.discard"), Label: "Discard edits", Variant: ui.BtnDanger, Wide: true})
	}
	if d.libraryPath != "" {
		file = append(file, ui.GridItem{Click: t.btn("a.delete"), Label: "Delete from Library", Variant: ui.BtnDanger, Wide: true})
	}
	grid := func(title string, items []ui.GridItem) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return env.UI.ActionGrid(gtx, title, 2, items)
		}
	}
	t.panelList(gtx, env, []layout.Widget{
		grid("VIEW", view),
		grid("TRANSFORM", transform),
		grid("COPY", cp),
		grid("FILE", file),
	})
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
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "DOCUMENT") }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, d.Label(), th.Type.Medium, p.Fg, false)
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
		t.copySelected(gtx)
	}
	for t.btn("i.path").Clicked(gtx) {
		t.copyPath(gtx)
	}
	for t.btn("i.raw").Clicked(gtx) {
		t.editInRaw(gtx)
	}
	if gtx.Focused(&t.valueEd) && t.host != nil {
		t.host.CaptureKeyboard(true)
	}

	node := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "SELECTED") }),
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
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "EDIT") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, "Add, rename or delete entries right in the tree (right-click, N, D, Del), or edit the whole text in Raw.", th.Type.Small, p.Faint, false, 3)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Button(gtx, t.btn("i.raw"), ui.ButtonStyle{Label: "Edit in Raw", Shortcut: ui.Key("E"), Stretch: true})
				}),
			)
		}
		hint := "JSON value: number, true, false, null"
		if n.Kind == String {
			hint = "Text (quotes and escapes are added for you)"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "VALUE") }),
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
				return env.UI.Button(gtx, t.btn("i.apply"), ui.ButtonStyle{Label: "Apply", Shortcut: "Enter", Variant: ui.BtnPrimary, Stretch: true})
			}),
		)
	}
	copyRow := func(gtx layout.Context) layout.Dimensions {
		gap := gtx.Dp(6)
		w := (gtx.Constraints.Max.X - gap) / 2
		return layout.Flex{Axis: layout.Horizontal, Gap: gap}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
				return env.UI.ActionRow(gtx, t.btn("i.copy"), "Copy value", "", ui.BtnSecondary)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
				return env.UI.ActionRow(gtx, t.btn("i.path"), "Copy path", "", ui.BtnSecondary)
			}),
		)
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
			gi := ui.GridItem{Click: c, Label: it.label, Shortcut: it.hint}
			if it.label == "Delete" {
				gi.Variant = ui.BtnDanger
			}
			grid = append(grid, gi)
		}
		if len(grid) == 0 {
			return layout.Dimensions{}
		}
		return env.UI.ActionGrid(gtx, "STRUCTURE", 2, grid)
	}
	t.panelList(gtx, env, []layout.Widget{node, value, structure, copyRow})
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
				return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Faint, false)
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "THIS DOCUMENT") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, d.Label(), th.Type.Medium, th.Palette.Fg, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "stored", documentWhere(d))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.detailField(gtx, env, "size", formatBytes(d.Size()))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				state := "saved"
				if d.modified {
					state = "unsaved changes"
				} else if d.libraryPath == "" && d.diskPath == "" {
					state = "not saved yet"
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
						return env.UI.ActionRow(gtx, t.btn("f.save"), "Save", "", ui.BtnPrimary)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
						label := "Library"
						if d.diskPath != "" {
							label = "Save to Library"
						}
						return env.UI.ActionRow(gtx, t.btn("f.library"), label, "", ui.BtnSecondary)
					}),
				)
			}),
		)
	}
	defaults := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "NEW DOCUMENTS OPEN IN") }),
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, "RAW STARTS") }),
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

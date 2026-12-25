package json

import (
	"image"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/farreljordan/tools/internal/ui"
)

// Right-click menus reuse the "more" menu's overlay, keys and rows; only the
// item list and the anchor differ. The pointer position is tracked by a
// handler on the tool's root area: Gio delivers pointer events to every
// handler from the hit area up through its ancestors, so it sees presses
// meant for rows and the editor too.

// trackPointer must run first in layout, with the tool's full-size clip
// pushed, so every later area is a descendant of it.
func (t *Tool) trackPointer(gtx layout.Context) {
	event.Op(gtx.Ops, &t.ptrTag)
	t.ctxPress = false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.ptrTag, Kinds: pointer.Press | pointer.Move})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		t.ptrPos = e.Position.Round()
		if e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonSecondary) && !t.menuOpen {
			t.ctxPress = true
		}
	}
}

// currentMenu is what the open menu shows: a right-click menu or the toolbar's.
func (t *Tool) currentMenu() []menuAction {
	if t.ctxItems != nil {
		return t.ctxItems
	}
	return t.menuItems()
}

func (t *Tool) openContextMenu(items []menuAction) {
	if len(items) == 0 {
		return
	}
	t.ctxItems = items
	t.ctxAt = t.ptrPos
	t.menuOpen = true
	t.menuSel = 0
	for t.menuSel < len(items) && items[t.menuSel].header {
		t.menuSel++
	}
	t.menuList.Position = layout.Position{}
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

// treeContextMenu opens the row menu for the row under the pointer after a
// right-click; it selects that row first, like every desktop tree.
func (t *Tool) treeContextMenu() {
	if !t.ctxPress {
		return
	}
	first := t.list.Position.First
	last := min(first+t.list.Position.Count, len(t.rows), len(t.rowClicks))
	for i := first; i < last; i++ {
		if !t.rowClicks[i].Hovered() {
			continue
		}
		row := t.rows[i]
		if row.Kind != rowNode {
			return
		}
		t.selRow = i
		t.ctxPress = false
		t.openContextMenu(t.rowMenu(row))
		return
	}
}

func (t *Tool) rowMenu(row Row) []menuAction {
	d := t.Active()
	if d == nil {
		return nil
	}
	n := row.Node
	items := []menuAction{
		{label: "Copy value", icon: ui.IconCopy, hint: "C", run: func(gtx layout.Context) { t.copySelected(gtx) }},
	}
	if key := t.fullKey(d, row); key != "" {
		items = append(items, menuAction{label: "Copy key", icon: ui.IconRename, run: func(gtx layout.Context) {
			t.writeClipboard(gtx, key)
			t.notify("Copied key "+ui.Ellipsis(key, 40), ui.LevelSuccess)
		}})
	}
	items = append(items, menuAction{label: "Copy path", icon: ui.IconLink, run: func(gtx layout.Context) { t.copyPath(gtx) }})
	if t.treeEditBlock(d) == "" {
		items = append(items, menuAction{header: true})
		items = append(items, t.structureItems(row)...)
		items = append(items, menuAction{header: true})
	}
	if n.Kind.container() {
		label, ic := "Expand", ui.IconExpandAll
		if row.Expanded {
			label, ic = "Collapse", ui.IconCollapseAll
		}
		items = append(items, menuAction{label: label, icon: ic, hint: "Space", run: func(gtx layout.Context) { t.toggle(n) }})
	}
	items = append(items, menuAction{label: "Edit in Raw", icon: ui.IconCode, hint: ui.Key("E"), run: func(gtx layout.Context) { t.editInRaw(gtx) }})
	return items
}

// fullKey is the row's key, decoded and untruncated, for copying.
func (t *Tool) fullKey(d *Document, row Row) string {
	n := row.Node
	if n.KeyStart >= 0 && n.KeyEnd <= len(d.Data()) && n.KeyEnd > n.KeyStart {
		return decodeStringString(d.Data()[n.KeyStart:n.KeyEnd])
	}
	return row.Key
}

// rawContextArea registers the Raw editor's area for right-clicks. It passes
// events through so the editor still gets its own presses.
func (t *Tool) rawContextArea(gtx layout.Context, area image.Rectangle) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.rawCtxTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) && !t.menuOpen {
			t.openContextMenu(t.rawMenu())
		}
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &t.rawCtxTag)
}

func (t *Tool) rawMenu() []menuAction {
	a, b := t.rawArea.Editor.Selection()
	hasSel := a != b
	copyLabel := "Copy"
	if !hasSel {
		copyLabel = "Copy all"
	}
	items := []menuAction{
		{label: copyLabel, icon: ui.IconCopy, hint: ui.Key("C"), run: func(gtx layout.Context) {
			if hasSel {
				s := t.rawArea.Editor.SelectedText()
				t.writeClipboard(gtx, s)
				t.notify("Copied selection · "+formatBytes(len(s)), ui.LevelSuccess)
				return
			}
			t.copyRaw(gtx)
		}},
	}
	if t.editing {
		if hasSel {
			items = append(items, menuAction{label: "Cut", icon: ui.IconCut, hint: ui.Key("X"), run: func(gtx layout.Context) {
				t.writeClipboard(gtx, t.rawArea.Editor.SelectedText())
				t.rawArea.Editor.Insert("")
				t.rawFocus = true
			}})
		}
		items = append(items, menuAction{label: "Paste", icon: ui.IconPaste, hint: ui.Key("V"), run: func(gtx layout.Context) {
			gtx.Execute(key.FocusCmd{Tag: &t.rawArea.Editor})
			gtx.Execute(clipboard.ReadCmd{Tag: &t.rawArea.Editor})
		}})
	}
	items = append(items, menuAction{label: "Select all", icon: ui.IconSelectAll, hint: ui.Key("A"), run: func(gtx layout.Context) {
		t.rawArea.Editor.SetCaret(t.rawArea.Editor.Len(), 0)
		t.rawFocus = true
	}})
	editLabel := "Edit text"
	if t.editing {
		editLabel = "Stop editing"
	}
	items = append(items, menuAction{label: editLabel, icon: ui.IconEdit, hint: ui.Key("E"), run: func(gtx layout.Context) { t.toggleEditing(gtx) }})
	return items
}

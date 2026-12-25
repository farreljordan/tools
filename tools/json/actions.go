package json

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// menuAction is one thing to do, in every menu of this tool.
type menuAction struct {
	label  string
	hint   string // shortcut, or a short note
	icon   ui.Icon
	header bool // a group title; without a label just a divider
	danger bool
	// disabled actions stay in place, drawn faint, so lists do not jump.
	disabled bool
	// id identifies an action whose label changes with its state.
	id string
	// bar is 1 + the toolbar priority of the button that does the same.
	// While the toolbar shows that button, the More menu leaves it out.
	bar int
	run func(layout.Context)
}

func (it menuAction) grid(c *widget.Clickable) ui.GridItem {
	g := ui.GridItem{Click: c, Label: it.label, Shortcut: it.hint, Icon: it.icon, Disabled: it.disabled}
	if it.danger {
		g.Variant = ui.BtnDanger
	}
	return g
}

func (it menuAction) key() string {
	if it.id != "" {
		return it.id
	}
	return it.label
}

// Toolbar priorities: 0 always stays, higher numbers drop first.
const (
	prioAlways = 0
	prioEscape = 1
	prioFormat = 2
	prioEdit   = 3
	prioSave   = 3
	prioFold   = 4
	prioUndo   = 5
	prioFind   = 6
)

// actions is everything that can be done to the open document. The Actions
// panel lists all of it, the More menu what the toolbar has no room for, and
// the search palette finds any of it by name.
func (t *Tool) actions() []menuAction {
	d := t.Active()
	if d == nil {
		return nil
	}
	h := func(title string) menuAction { return menuAction{label: title, header: true} }
	editLabel := "Edit text"
	if t.rawView && t.editing {
		editLabel = "Stop editing"
	}
	// The shortcut always copies the document, also from Raw.
	copyLabel, copyKey := "Copy document", ui.Key("Shift+C")
	if t.rawView {
		copyLabel, copyKey = "Copy what Raw shows", ""
	}
	items := []menuAction{
		h("Transform"),
		{label: "Pretty", icon: ui.IconPretty, hint: ui.Key("Shift+P"), bar: 1 + prioFormat, run: func(gtx layout.Context) { t.formatJSON(true) }},
		{label: "Minify", icon: ui.IconMinify, hint: ui.Key("Shift+M"), bar: 1 + prioFormat, run: func(gtx layout.Context) { t.formatJSON(false) }},
		{label: "Unescape", icon: ui.IconUnescape, hint: ui.Key("Shift+U"), bar: 1 + prioEscape, run: func(gtx layout.Context) { t.unescapeInPlace(gtx) }},
		{label: "Escape", icon: ui.IconEscape, hint: ui.Key("Shift+E"), bar: 1 + prioEscape, run: func(gtx layout.Context) { t.escapeInPlace(gtx) }},
		{label: "Replace / Redact…", icon: ui.IconReplace, run: func(gtx layout.Context) { t.openRewrite(gtx) }},
		{label: "Validate", icon: ui.IconValidate, run: func(gtx layout.Context) { t.validateNow() }},
		h("Copy"),
		{label: copyLabel, id: "copy", icon: ui.IconCopy, hint: copyKey, bar: 1 + prioAlways, run: func(gtx layout.Context) { t.copyCurrent(gtx) }},
		{label: "Copy escaped", icon: ui.IconEscape, run: func(gtx layout.Context) { t.escapeCopy(gtx) }},
	}
	if !t.rawView && !t.diffView {
		items = append(items,
			menuAction{label: "Copy value", icon: ui.IconCode, hint: "C", run: func(gtx layout.Context) { t.copySelected(gtx) }},
			menuAction{label: "Copy path", icon: ui.IconLink, run: func(gtx layout.Context) { t.copyPath(gtx) }},
		)
	}
	items = append(items,
		h("Edit"),
		menuAction{label: editLabel, id: "edit", icon: ui.IconEdit, hint: ui.Key("E"), bar: 1 + prioEdit, run: t.toggleEditMode},
		menuAction{label: "Find", icon: ui.IconSearch, hint: ui.Key("F"), bar: 1 + prioFind, run: t.openFind},
		menuAction{label: "Undo", icon: ui.IconUndo, hint: ui.Key("Z"), bar: 1 + prioUndo, disabled: !t.canUndo(d), run: func(gtx layout.Context) { t.undoAction(gtx, false) }},
		menuAction{label: "Redo", icon: ui.IconRedo, hint: ui.Key("Shift+Z"), bar: 1 + prioUndo, disabled: !t.canRedo(d), run: func(gtx layout.Context) { t.undoAction(gtx, true) }},
		menuAction{label: "Expand all", icon: ui.IconExpandAll, bar: 1 + prioFold, run: func(gtx layout.Context) { t.foldAll(gtx, true) }},
		menuAction{label: "Collapse all", icon: ui.IconCollapseAll, bar: 1 + prioFold, run: func(gtx layout.Context) { t.foldAll(gtx, false) }},
		menuAction{label: t.lineNumbersLabel(), id: "numbers", icon: ui.IconNumbers, hint: ui.Key("Shift+N"), run: func(gtx layout.Context) { t.setLineNumbers(!t.lineNums) }},
	)
	if t.escapedSrc && t.rawView {
		items = append(items, menuAction{label: t.escapeLabel(), id: "source", icon: ui.IconVisible, run: t.toggleEscapedView})
	}
	items = append(items,
		h("File"),
		menuAction{label: "Save", icon: ui.IconSave, hint: ui.Key("S"), bar: 1 + prioSave, run: t.saveAction},
		menuAction{label: "Save to Library…", icon: ui.IconLibrary, hint: ui.Key("Shift+S"), run: t.startSave},
		menuAction{label: "Rename…", icon: ui.IconRename, run: t.startRename},
	)
	if t.rawView && t.editDirty {
		items = append(items, menuAction{label: "Discard edits", icon: ui.IconUndo, danger: true, run: t.discardEdit})
	}
	if d.libraryPath != "" {
		items = append(items, menuAction{label: "Delete from Library", icon: ui.IconDelete, danger: true, run: t.startDelete})
	}
	return items
}

// menuItems is the More menu: the actions the toolbar does not show at this
// width, with dividers between groups.
func (t *Tool) menuItems() []menuAction {
	var items []menuAction
	group := false
	for _, it := range t.actions() {
		if it.header {
			group = len(items) > 0
			continue
		}
		if it.bar > 0 && it.bar <= 1+t.barShown {
			continue
		}
		if group {
			items = append(items, menuAction{header: true})
			group = false
		}
		items = append(items, it)
	}
	return items
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	var cmds []tool.Command
	add := func(items ...menuAction) {
		for _, it := range items {
			if !it.header {
				cmds = append(cmds, tool.Command{Label: it.label, Shortcut: it.hint, Icon: it.icon, Disabled: it.disabled, Run: it.run})
			}
		}
	}
	hasDoc := t.Active() != nil && !t.startOpen
	if hasDoc {
		add(t.actions()...)
		add(
			menuAction{label: "Show Tree", icon: ui.IconTree, hint: ui.Key("1"), run: func(gtx layout.Context) { t.setRawView(gtx, false) }},
			menuAction{label: "Show Raw", icon: ui.IconCode, hint: ui.Key("2"), run: func(gtx layout.Context) { t.setRawView(gtx, true) }},
			menuAction{label: "Show Diff", icon: ui.IconCompare, hint: ui.Key("3"), run: t.setDiffView},
			menuAction{label: "Show or hide the side panel", icon: ui.IconPanelRight, hint: ui.Key("\\"), run: func(layout.Context) { t.togglePanel() }},
		)
	}
	add(
		menuAction{label: "Paste as new document", icon: ui.IconPaste, run: t.requestPaste},
		menuAction{label: "New blank document", icon: ui.IconNewFile, hint: ui.Key("N"), run: t.newDocument},
		menuAction{label: "Open file…", icon: ui.IconOpenFile, hint: ui.Key("O"), run: t.openPathBar},
		menuAction{label: "Open Library", icon: ui.IconLibrary, hint: ui.Key("L"), run: t.openLibrary},
	)
	if hasDoc {
		add(menuAction{label: "Close tab", icon: ui.IconClose, hint: ui.Key("W"), run: func(layout.Context) {
			t.mu.RLock()
			t.pendingClose = t.active
			t.mu.RUnlock()
		}})
	}
	return cmds
}

// toggleEditMode is the Edit button: it opens Raw for typing, or stops.
func (t *Tool) toggleEditMode(gtx layout.Context) {
	if t.rawView {
		t.toggleEditing(gtx)
	} else {
		t.editInRaw(gtx)
	}
}

// runCopy runs an action for button c, which shows a check mark if the
// action put something on the clipboard.
func (t *Tool) runCopy(gtx layout.Context, u *ui.Renderer, c *widget.Clickable, run func(layout.Context)) {
	t.copied = false
	run(gtx)
	if t.copied {
		u.Confirm(gtx, c)
	}
}

func (t *Tool) openMenu(gtx layout.Context) {
	t.ctxItems = nil
	t.menuOpen = true
	t.menuSel = 0
	t.menuList.Position = layout.Position{}
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeMenu(gtx layout.Context) {
	t.menuOpen = false
	t.ctxItems = nil
	if t.host != nil {
		t.host.CaptureKeyboard(t.rawView && t.editing || t.findOpen)
		t.host.Invalidate()
	}
}

func (t *Tool) handleMenuKeys(gtx layout.Context) {
	items := t.currentMenu()
	step := func(d int) {
		i := t.menuSel
		for {
			i += d
			if i < 0 || i >= len(items) {
				return
			}
			if !items[i].header && !items[i].disabled {
				t.menuSel = i
				t.menuList.ScrollTo(i)
				return
			}
		}
	}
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
			t.closeMenu(gtx)
			return
		case key.NameUpArrow:
			step(-1)
		case key.NameDownArrow:
			step(1)
		case key.NameReturn, key.NameEnter:
			if t.menuSel >= 0 && t.menuSel < len(items) && !items[t.menuSel].header && !items[t.menuSel].disabled {
				item := items[t.menuSel]
				t.closeMenu(gtx)
				item.run(gtx)
				return
			}
		}
	}
}

// menuOverlay is the grouped "more" menu, anchored under the toolbar's right
// edge and scrollable when the window is short.
func (t *Tool) menuOverlay(gtx layout.Context, env tool.Env) {
	th := env.Theme
	p := th.Palette
	sz := gtx.Constraints.Max
	items := t.currentMenu()
	if len(t.menuClicks) < len(items) {
		t.menuClicks = append(t.menuClicks, make([]widget.Clickable, len(items)-len(t.menuClicks))...)
	}
	rowH := gtx.Dp(ui.ActionRowH)
	pad := gtx.Dp(6)
	h := pad * 2
	for _, it := range items {
		h += t.menuRowH(gtx, it, rowH)
	}
	w := gtx.Dp(unit.Dp(260))
	x := sz.X - w - gtx.Dp(unit.Dp(12))
	y := gtx.Dp(tabBarH) + gtx.Dp(toolbarH) - gtx.Dp(4)
	if t.ctxItems != nil {
		// Right-click menu: at the pointer, flipped to stay on screen.
		w = gtx.Dp(unit.Dp(220))
		margin := gtx.Dp(8)
		x = max(margin, min(t.ctxAt.X, sz.X-w-margin))
		y = t.ctxAt.Y
		if y+h > sz.Y-margin {
			y = max(margin, t.ctxAt.Y-h)
		}
	}
	if max := sz.Y - y - gtx.Dp(unit.Dp(12)); h > max {
		h = max
	}
	rect := image.Rect(x, y, x+w, y+h)
	if t.menuScrim.Clicked(gtx, rect) {
		t.closeMenu(gtx)
		return
	}
	// Nothing behind the menu is dimmed: the document stays readable while
	// choosing what to do with it.
	defer env.UI.FadeIn(gtx, &t.menuList)()
	rad := gtx.Dp(8)
	ui.RRect(gtx, p.Shadow, rect.Add(image.Pt(0, gtx.Dp(3))).Inset(-gtx.Dp(1)), rad+gtx.Dp(1))
	ui.Box(gtx, rect, rad, p.Panel, p.Border)
	rectLayout(gtx, rect.Inset(1), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(5)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return env.UI.List(gtx, &t.menuList, len(items), func(gtx layout.Context, i int) layout.Dimensions {
				return t.menuRow(gtx, env, i, items[i], rowH)
			})
		})
	})
}

// menuRowH is the height of one menu row: an action, a title or a divider.
func (t *Tool) menuRowH(gtx layout.Context, it menuAction, rowH int) int {
	switch {
	case !it.header:
		return rowH
	case it.label == "":
		return gtx.Dp(9)
	}
	return gtx.Dp(28)
}

func (t *Tool) menuRow(gtx layout.Context, env tool.Env, i int, item menuAction, rowH int) layout.Dimensions {
	th := env.Theme
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, t.menuRowH(gtx, item, rowH))
	if item.header {
		if item.label == "" {
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, rect.Max.Y/2, rect.Max.X, rect.Max.Y/2+1))
		} else {
			ui.CenterRow(gtx, rect, unit.Dp(8), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
				return env.UI.Strong(gtx, item.label, th.Type.Small, th.Palette.Muted, false)
			})
		}
		return layout.Dimensions{Size: rect.Size()}
	}
	c := &t.menuClicks[i]
	draw := func(gtx layout.Context) layout.Dimensions {
		env.UI.ActionLine(gtx, rect, item.grid(nil), i == t.menuSel && !item.disabled)
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(item.label).Add(gtx.Ops)
		semantic.EnabledOp(!item.disabled).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
	if item.disabled {
		return draw(gtx)
	}
	for c.Clicked(gtx) {
		t.menuSel = i
		t.closeMenu(gtx)
		item.run(gtx)
	}
	if c.Hovered() {
		t.menuSel = i
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return draw(gtx)
	})
}

// startRename renames the tab; for Library documents it also renames the
// stored file. Files opened from disk are never renamed on disk.
func (t *Tool) startRename(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	base := d.Label()
	if d.libraryPath != "" {
		base = trimJSON(filepath.Base(d.libraryPath))
	}
	t.renameBar = true
	t.renameFocus = true
	t.renameErr = ""
	t.renameEditor.SetText(base)
	t.renameEditor.SetCaret(len([]rune(base)), 0)
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeRename(gtx layout.Context) {
	t.renameBar = false
	t.renameFocus = false
	t.renameErr = ""
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(t.rawView && t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) tryRename(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.libraryPath == "" {
		label := strings.TrimSpace(t.renameEditor.Text())
		if label == "" {
			t.renameErr = "Enter a name"
			return
		}
		d.label = label
		t.closeRename(gtx)
		t.notify("Renamed to "+label, ui.LevelSuccess)
		return
	}
	name := sanitizeName(strings.TrimSuffix(t.renameEditor.Text(), ".json"))
	if name == "" {
		t.renameErr = "Enter a file name"
		return
	}
	oldPath := d.libraryPath
	newPath := filepath.Join(filepath.Dir(oldPath), name+".json")
	if newPath == oldPath {
		t.closeRename(gtx)
		return
	}
	if _, err := os.Stat(newPath); err == nil {
		t.renameErr = "A file named " + name + " already exists in this folder"
		return
	}
	mapped := d.Path == oldPath
	if !mapped {
		// The document holds unsaved edits in a temp copy; only the stored
		// file moves.
		if err := os.Rename(oldPath, newPath); err != nil {
			t.renameErr = err.Error()
			return
		}
		d.libraryPath = newPath
		d.label = name
	} else {
		// Unmap before renaming: Windows cannot rename a mapped file.
		nd, err := t.reopenAt(d, func() (string, error) {
			return newPath, os.Rename(oldPath, newPath)
		})
		if err != nil {
			t.renameErr = err.Error()
			return
		}
		nd.libraryPath = newPath
		nd.label = name
	}
	t.closeRename(gtx)
	t.recentAt = time.Time{}
	t.notify("Renamed to "+name, ui.LevelSuccess)
}

// reopenAt closes d, runs move (which returns the new path), and maps the
// document again from there, keeping its place, state and history.
func (t *Tool) reopenAt(d *Document, move func() (string, error)) (*Document, error) {
	label, group, libPath, disk := d.label, d.libraryGroup, d.libraryPath, d.diskPath
	esc, hist, mod := d.escapedSource, retainAll(d.history), d.modified
	defer releaseAll(hist)
	escView, escAt := d.escapedView, d.escapeAt
	d.cacheMu.Lock()
	expanded := make(map[int]bool, len(d.expanded))
	for k, v := range d.expanded {
		expanded[k] = v
	}
	d.cacheMu.Unlock()
	d.Close()
	path, err := move()
	if err != nil {
		path = d.Path
	}
	nd, oerr := openDocument(d.ID, path)
	if oerr != nil {
		return nil, oerr
	}
	nd.Name = d.Name
	nd.label, nd.libraryGroup, nd.libraryPath, nd.diskPath = label, group, libPath, disk
	nd.escapedSource, nd.history, nd.modified = esc, retainAll(hist), mod
	nd.escapedView, nd.escapeAt = escView, escAt
	for k, v := range expanded {
		nd.expanded[k] = v
	}
	t.mu.Lock()
	for i, x := range t.docs {
		if x == d {
			t.docs[i] = nd
		}
	}
	t.mu.Unlock()
	t.dirty = true
	t.rebuild()
	return nd, err
}

// startDelete asks to delete a Library document. Other documents are only
// closed; the app never deletes files the user opened from disk.
func (t *Tool) startDelete(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.libraryPath == "" {
		t.notify("Not in the Library · use Close tab ("+ui.Key("W")+")", ui.LevelInfo)
		return
	}
	t.deleteConfirm = true
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) cancelDelete(gtx layout.Context) {
	t.deleteConfirm = false
	if t.host != nil {
		t.host.CaptureKeyboard(t.rawView && t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) confirmDelete(gtx layout.Context) {
	d := t.Active()
	t.deleteConfirm = false
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
	if d == nil || d.libraryPath == "" {
		return
	}
	path, name := d.libraryPath, d.Label()
	t.mu.RLock()
	idx := t.active
	t.mu.RUnlock()
	t.closeDoc(idx)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.notify("Closed, but the file could not be deleted: "+err.Error(), ui.LevelError)
		return
	}
	t.recentAt = time.Time{}
	t.notify("Deleted "+name+" from the Library", ui.LevelSuccess)
}

func (t *Tool) copyAll(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	var s string
	switch {
	case t.editing:
		s = t.rawArea.Editor.Text()
	case d.escapedView:
		out, _ := escapeString(d.Data())
		s = string(out)
	default:
		s = string(d.Data())
	}
	if len(s) > clipboardLimit {
		t.setNotice(clipboardTooBig, true)
		return
	}
	t.writeClipboard(gtx, s)
	label := "Copied document"
	if len(s) > 0 && s[0] == '"' {
		label = "Copied escaped string"
	}
	t.notify(fmt.Sprintf("%s · %s", label, formatBytes(len(s))), ui.LevelSuccess)
}

func (t *Tool) validateNow() {
	var err error
	var n int
	if t.editing {
		n = t.rawArea.Editor.Len()
		err = validate([]byte(t.rawArea.Editor.Text()))
	} else if d := t.Active(); d != nil {
		n = d.Size()
		err = validate(d.Data())
	}
	if err != nil {
		t.setNotice("Invalid: "+err.Error(), true)
	} else {
		t.setNotice(fmt.Sprintf("Valid JSON · %s", formatBytes(n)), false)
	}
}

func (t *Tool) renameBarView(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	env.UI.PromptBar(gtx, rect, "Rename", "Name", t.renameErr, "Enter rename   Esc cancel", &t.renameEditor)
}

func (t *Tool) deleteBarView(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Error, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	if d := t.Active(); d != nil {
		ui.CenterRow(gtx, rect, unit.Dp(14), unit.Dp(12), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Delete “"+d.Label()+"” from the Library? This cannot be undone.", th.Type.Small, th.Palette.Error, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Enter delete   Esc cancel", th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}
}

func (t *Tool) escapeLabel() string {
	if t.escapedSrc {
		if t.rawEscaped {
			return "Show unescaped JSON"
		}
		return "Show escaped source"
	}
	if t.unescaped {
		return "Show escaped values"
	}
	return "Show unescaped values"
}

func (t *Tool) currentText() string {
	if d := t.Active(); d != nil {
		if t.rawView && t.rawEscaped && d.EscapedSource() != nil {
			return string(d.EscapedSource())
		}
		if t.rawView && (t.editing || t.rawDocID == d.ID) {
			return t.rawArea.Editor.Text()
		}
		return string(d.Data())
	}
	return ""
}

// payloadText returns the JSON payload, never the escaped wrapper.
func (t *Tool) payloadText() string {
	if d := t.Active(); d != nil {
		return string(d.Data())
	}
	return ""
}

// escapeCopy copies the JSON payload encoded as one escaped JSON string, ready
// to paste into a log or another JSON document.
func (t *Tool) escapeCopy(gtx layout.Context) {
	src := t.payloadText()
	if src == "" {
		return
	}
	if len(src) > clipboardLimit {
		t.setNotice(clipboardTooBig, true)
		return
	}
	out, err := escapeString([]byte(src))
	if err != nil {
		t.setNotice("Escape failed: "+err.Error(), true)
		return
	}
	t.writeClipboard(gtx, string(out))
	t.notify(fmt.Sprintf("Copied as escaped string · %s", formatBytes(len(out))), ui.LevelSuccess)
}

// unescapeToNew detects the escaped form in the current text (or the original
// escaped source) and opens the unescaped JSON in a new tab.
func (t *Tool) unescapeToNew(gtx layout.Context) {
	src := t.currentText()
	if d := t.Active(); d != nil && d.EscapedSource() != nil && d.tempPath != "" && !t.editDirty {
		src = string(d.EscapedSource())
	}
	if src == "" {
		return
	}
	if len(src) > pasteLimit {
		t.setNotice(clipboardTooBig, true)
		return
	}
	payload, _, wasEscaped := normalizePaste([]byte(src))
	if !wasEscaped {
		t.setNotice("Nothing to unescape: this is already plain JSON.", true)
		return
	}
	t.mu.Lock()
	id := t.nextID
	t.nextID++
	t.mu.Unlock()
	d, err := openPasted(id, []byte(src))
	if err != nil {
		t.setNotice("Unescape failed: "+err.Error(), true)
		return
	}
	d.label = "Unescaped"
	t.addDocument(d)
	t.setNotice(fmt.Sprintf("Unescaped %s into a new tab", formatBytes(len(payload))), false)
}

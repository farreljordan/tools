package json

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type menuAction struct {
	label  string
	hint   string
	header bool
	run    func(layout.Context)
}

func (t *Tool) menuItems() []menuAction {
	h := func(title string) menuAction { return menuAction{label: title, header: true} }
	editLabel := "Edit text"
	if t.rawView && t.editing {
		editLabel = "Stop editing"
	}
	panel := "Hide panel"
	if !t.rightOpen {
		panel = "Show panel"
	}
	items := []menuAction{
		h("VIEW"),
		{label: "Tree", hint: ui.Key("1"), run: func(gtx layout.Context) { t.setRawView(gtx, false) }},
		{label: "Raw", hint: ui.Key("2"), run: func(gtx layout.Context) { t.setRawView(gtx, true) }},
		{label: editLabel, hint: ui.Key("E"), run: func(gtx layout.Context) {
			if t.rawView {
				t.toggleEditing(gtx)
			} else {
				t.editInRaw(gtx)
			}
		}},
	}
	if t.escapedSrc && t.rawView {
		items = append(items, menuAction{label: t.escapeLabel(), run: func(gtx layout.Context) { t.toggleEscapedView(gtx) }})
	}
	items = append(items,
		menuAction{label: t.lineNumbersLabel(), hint: ui.Key("Shift+N"), run: func(gtx layout.Context) { t.setLineNumbers(!t.lineNums) }},
		menuAction{label: "Expand all", run: func(gtx layout.Context) { t.foldAll(gtx, true) }},
		menuAction{label: "Collapse all", run: func(gtx layout.Context) { t.foldAll(gtx, false) }},
		menuAction{label: "Find in document", hint: ui.Key("F"), run: func(gtx layout.Context) { t.openFind(gtx) }},
		menuAction{label: "Search all files", hint: ui.Key("K"), run: func(gtx layout.Context) { t.openGlobalSearch(gtx) }},
		menuAction{label: panel, hint: ui.Key("\\"), run: func(gtx layout.Context) { t.togglePanel() }},
		h("TRANSFORM"),
		menuAction{label: "Unescape", hint: ui.Key("Shift+U"), run: func(gtx layout.Context) { t.unescapeInPlace(gtx) }},
		menuAction{label: "Escape", hint: ui.Key("Shift+E"), run: func(gtx layout.Context) { t.escapeInPlace(gtx) }},
		menuAction{label: "Pretty", hint: ui.Key("Shift+P"), run: func(gtx layout.Context) { t.formatJSON(true) }},
		menuAction{label: "Minify", hint: ui.Key("Shift+M"), run: func(gtx layout.Context) { t.formatJSON(false) }},
		menuAction{label: "Validate", run: func(gtx layout.Context) { t.validateNow() }},
		menuAction{label: "Replace / Redact…", run: func(gtx layout.Context) { t.openRewrite(gtx) }},
		menuAction{label: "Undo", hint: ui.Key("Z"), run: func(gtx layout.Context) { t.undoAction(gtx, false) }},
		menuAction{label: "Redo", hint: ui.Key("Shift+Z"), run: func(gtx layout.Context) { t.undoAction(gtx, true) }},
		h("COPY"),
		menuAction{label: "Copy document", hint: ui.Key("Shift+C"), run: func(gtx layout.Context) { t.copyAll(gtx) }},
		menuAction{label: "Copy as escaped string", run: func(gtx layout.Context) { t.escapeCopy(gtx) }},
		h("FILE"),
		menuAction{label: "Save", hint: ui.Key("S"), run: func(gtx layout.Context) { t.saveAction(gtx) }},
		menuAction{label: "Save as…", hint: ui.Key("Shift+S"), run: func(gtx layout.Context) { t.startSave(gtx) }},
		menuAction{label: "Rename…", hint: "F2", run: func(gtx layout.Context) { t.startRename(gtx) }},
		menuAction{label: "Library", hint: ui.Key("L"), run: func(gtx layout.Context) { t.openLibrary(gtx) }},
		menuAction{label: "New tab", hint: ui.Key("T"), run: func(gtx layout.Context) { t.openStart(gtx) }},
	)
	if t.rawView && t.editDirty {
		items = append(items, menuAction{label: "Discard edits", run: func(gtx layout.Context) { t.discardEdit(gtx) }})
	}
	items = append(items, menuAction{label: "Close tab", hint: ui.Key("W"), run: func(gtx layout.Context) {
		t.mu.RLock()
		i := t.active
		t.mu.RUnlock()
		t.pendingClose = i
	}})
	return items
}

func (t *Tool) openGlobalSearch(gtx layout.Context) {
	if t.host != nil {
		t.host.OpenSearch()
	}
}

func (t *Tool) openMenu(gtx layout.Context) {
	t.ctxItems = nil
	t.menuOpen = true
	t.menuSel = 1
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
			if !items[i].header {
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
			if t.menuSel >= 0 && t.menuSel < len(items) && !items[t.menuSel].header {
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
	rowH, headH := gtx.Dp(unit.Dp(30)), gtx.Dp(unit.Dp(26))
	pad := gtx.Dp(6)
	h := pad * 2
	for _, it := range items {
		if it.header {
			h += headH
		} else {
			h += rowH
		}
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
	ui.Fill(gtx, p.Scrim, image.Rectangle{Max: sz})
	rad := gtx.Dp(10)
	ui.RRect(gtx, p.Shadow, rect.Add(image.Pt(0, gtx.Dp(3))).Inset(-gtx.Dp(1)), rad+gtx.Dp(1))
	ui.Box(gtx, rect, rad, p.Panel, p.Border)
	rectLayout(gtx, rect.Inset(1), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(5)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return env.UI.List(gtx, &t.menuList, len(items), func(gtx layout.Context, i int) layout.Dimensions {
				return t.menuRow(gtx, env, i, items[i], rowH, headH)
			})
		})
	})
}

func (t *Tool) menuRow(gtx layout.Context, env tool.Env, i int, item menuAction, rowH, headH int) layout.Dimensions {
	th := env.Theme
	if item.header {
		rect := image.Rect(0, 0, gtx.Constraints.Max.X, headH)
		if i > 0 {
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(gtx.Dp(6), gtx.Dp(4), rect.Max.X-gtx.Dp(6), gtx.Dp(4)+1))
		}
		ui.CenterRow(gtx, image.Rect(0, gtx.Dp(6), rect.Max.X, headH), unit.Dp(10), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, item.label, th.Type.Micro, th.Palette.Faint, false)
		})
		return layout.Dimensions{Size: rect.Size()}
	}
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, rowH)
	c := &t.menuClicks[i]
	for c.Clicked(gtx) {
		t.menuSel = i
		t.closeMenu(gtx)
		item.run(gtx)
	}
	if c.Hovered() {
		t.menuSel = i
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if i == t.menuSel {
			ui.RRect(gtx, th.Palette.Selection, rect, gtx.Dp(6))
		}
		ui.CenterRow(gtx, rect, unit.Dp(10), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, item.label, th.Type.Body, th.Palette.Fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, item.hint, th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(item.label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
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
	esc, hist, mod := d.escapedSource, d.history, d.modified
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
	nd.escapedSource, nd.history, nd.modified = esc, hist, mod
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
	case d.escapedView && d.Size() <= transformLimit:
		out, _ := escapeString(d.Data())
		s = string(out)
	default:
		s = string(d.Data())
	}
	if len(s) > 32<<20 {
		t.setNotice("Copy all is limited to 32MB", true)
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
	if len(src) > 16<<20 {
		t.setNotice("Copy as escaped string is limited to 16MB", true)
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
		t.setNotice("Unescape is limited to 128MB", true)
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

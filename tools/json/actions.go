package json

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type menuAction struct {
	label string
	hint  string
	run   func(layout.Context)
}

func (t *Tool) menuItems() []menuAction {
	items := []menuAction{
		{label: "New JSON", hint: "Ctrl+N", run: func(gtx layout.Context) { t.newDocument(gtx) }},
		{label: "Find in file", hint: "Ctrl+F", run: func(gtx layout.Context) { t.openFind(gtx) }},
		{label: "Rename…", hint: "F2", run: func(gtx layout.Context) { t.startRename(gtx) }},
		{label: "Delete…", hint: "Del", run: func(gtx layout.Context) { t.startDelete(gtx) }},
		{label: "Copy all", hint: "Ctrl+Shift+C", run: func(gtx layout.Context) { t.copyAll(gtx) }},
		{label: "Validate", hint: "", run: func(gtx layout.Context) { t.validateNow() }},
		{label: "Format (pretty)", hint: "", run: func(gtx layout.Context) { t.formatJSON(true) }},
		{label: "Minify", hint: "", run: func(gtx layout.Context) { t.formatJSON(false) }},
		{label: t.escapeLabel(), hint: "E", run: func(gtx layout.Context) { t.toggleEscaped() }},
		{label: "Library", hint: "L", run: func(gtx layout.Context) { t.openLibrary(gtx) }},
	}
	if t.editing {
		items = append(items, menuAction{label: "Discard changes", hint: "", run: func(gtx layout.Context) { t.discardEdit(gtx) }})
	}
	return items
}

func (t *Tool) openMenu(gtx layout.Context) {
	t.menuOpen = true
	t.menuSel = 0
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeMenu(gtx layout.Context) {
	t.menuOpen = false
	if t.host != nil {
		t.host.CaptureKeyboard(t.editing || t.findOpen)
		t.host.Invalidate()
	}
}

func (t *Tool) handleMenuKeys(gtx layout.Context) {
	items := t.menuItems()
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
			if t.menuSel > 0 {
				t.menuSel--
			}
		case key.NameDownArrow:
			if t.menuSel < len(items)-1 {
				t.menuSel++
			}
		case key.NameReturn, key.NameEnter:
			if t.menuSel >= 0 && t.menuSel < len(items) {
				item := items[t.menuSel]
				t.closeMenu(gtx)
				item.run(gtx)
				return
			}
		}
	}
}

func (t *Tool) menuOverlay(gtx layout.Context, env tool.Env) {
	th := env.Theme
	sz := gtx.Constraints.Max
	for t.menuScrim.Clicked(gtx) {
		t.closeMenu(gtx)
	}
	t.menuScrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		ui.Fill(gtx, th.Palette.Scrim, image.Rectangle{Max: sz})
		return layout.Dimensions{Size: sz}
	})
	items := t.menuItems()
	w := gtx.Dp(unit.Dp(220))
	h := gtx.Dp(unit.Dp(8)) + len(items)*gtx.Dp(unit.Dp(34)) + gtx.Dp(unit.Dp(8))
	x := sz.X - w - gtx.Dp(unit.Dp(14))
	y := gtx.Dp(unit.Dp(88))
	rect := image.Rect(x, y, x+w, y+h)
	ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(10))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(10), 1)
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	if len(t.menuClicks) < len(items) {
		t.menuClicks = append(t.menuClicks, make([]widget.Clickable, len(items)-len(t.menuClicks))...)
	}
	layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, func() []layout.FlexChild {
			out := make([]layout.FlexChild, 0, len(items))
			for i := range items {
				i := i
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.menuRow(gtx, env, i, items[i])
				}))
			}
			return out
		}()...)
	})
}

func (t *Tool) menuRow(gtx layout.Context, env tool.Env, i int, item menuAction) layout.Dimensions {
	th := env.Theme
	h := gtx.Dp(unit.Dp(34))
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, h)
	if i == t.menuSel {
		ui.Fill(gtx, th.Palette.Selection, rect)
	}
	for t.menuClicks[i].Clicked(gtx) {
		t.menuSel = i
		t.closeMenu(gtx)
		item.run(gtx)
	}
	return t.menuClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		layout.Inset{Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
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

func (t *Tool) startRename(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	base := strings.TrimSuffix(filepath.Base(d.Path), filepath.Ext(d.Path))
	t.renameBar = true
	t.renameFocus = true
	t.renameErr = ""
	t.renameEditor.SetText(base)
	t.renameEditor.SetCaret(0, len(base))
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
		t.host.CaptureKeyboard(t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) tryRename(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	name := sanitizeName(t.renameEditor.Text())
	if name == "" {
		t.renameErr = "Enter a file name"
		return
	}
	oldPath := d.Path
	newPath := filepath.Join(filepath.Dir(oldPath), name+".json")
	if newPath == oldPath {
		t.closeRename(gtx)
		return
	}
	if _, err := os.Stat(newPath); err == nil {
		t.renameErr = "A file with that name exists"
		return
	}
	id := d.ID
	label, group, libPath, tempPath := d.label, d.libraryGroup, d.libraryPath, d.tempPath
	t.mu.Lock()
	t.docs[t.active] = d // keep slot while we reopen
	t.mu.Unlock()
	d.Close()
	if err := os.Rename(oldPath, newPath); err != nil {
		t.renameErr = err.Error()
		return
	}
	nd, err := openDocument(id, newPath)
	if err != nil {
		t.renameErr = err.Error()
		return
	}
	nd.label, nd.libraryGroup, nd.libraryPath, nd.tempPath = label, group, libPath, tempPath
	if nd.libraryPath != "" {
		nd.libraryPath = newPath
	}
	t.mu.Lock()
	t.docs[t.active] = nd
	t.mu.Unlock()
	t.dirty = true
	t.rebuild()
	t.renameBar = false
	t.renameFocus = false
	t.setNotice("Renamed to "+name+".json", false)
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) startDelete(gtx layout.Context) {
	if t.Active() == nil {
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
		t.host.CaptureKeyboard(t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) confirmDelete(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	path := d.Path
	idx := t.active
	t.closeDoc(idx)
	if path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.setNotice("Deleted tab, but file: "+err.Error(), true)
		}
	}
	t.deleteConfirm = false
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) copyAll(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	var s string
	if t.editing {
		s = t.editEditor.Text()
	} else {
		s = string(d.Data())
	}
	if len(s) > 32<<20 {
		t.setNotice("Copy all is limited to 32MB", true)
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	t.setNotice(fmt.Sprintf("Copied %s", formatBytes(len(s))), false)
	if t.host != nil {
		host := t.host
		time.AfterFunc(2100*time.Millisecond, host.Invalidate)
	}
}

func (t *Tool) validateNow() {
	var err error
	var n int
	if t.editing {
		n = t.editEditor.Len()
		err = validate([]byte(t.editEditor.Text()))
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
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Border, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "Rename", th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := materialEditor(env, &t.renameEditor, "file name")
				return ed.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.renameErr != "" {
					return env.UI.Label(gtx, ui.Ellipsis(t.renameErr, 50), th.Type.Micro, th.Palette.Error, false)
				}
				return env.UI.Label(gtx, ".json   ↵ rename   esc cancel", th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
}

func (t *Tool) deleteBarView(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Border, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	if d := t.Active(); d != nil {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(14), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = rect.Dy()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Delete "+d.Label()+" and its file? This cannot be undone.", th.Type.Small, th.Palette.Error, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "↵ delete   esc cancel", th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}
}

func (t *Tool) escapeLabel() string {
	if d := t.Active(); d != nil && d.EscapedSource() != nil {
		if t.rawView {
			return "Show JSON tree"
		}
		return "Show escaped source"
	}
	if t.unescaped {
		return "Show escaped values"
	}
	return "Show unescaped values"
}

func (t *Tool) toggleEscaped() {
	if d := t.Active(); d != nil && d.EscapedSource() != nil {
		t.rawView = !t.rawView
		if t.rawView {
			t.rawEditor.SetText(string(d.EscapedSource()))
		}
	} else {
		t.unescaped = !t.unescaped
	}
	t.invalidate()
}

func (t *Tool) currentText() string {
	if t.editing {
		return t.editEditor.Text()
	}
	if d := t.Active(); d != nil {
		return string(d.Data())
	}
	return ""
}

func (t *Tool) setText(text string) {
	if !t.editing {
		t.enterEdit(layout.Context{})
	}
	t.editEditor.SetText(text)
	t.editDirty = text != t.editOriginal
	t.editErr = validate([]byte(text))
	t.pushSnapshot()
	t.invalidate()
}

func (t *Tool) formatJSON(pretty bool) {
	src := t.currentText()
	if len(src) > 32<<20 {
		t.setNotice("Formatting is limited to 32MB", true)
		return
	}
	var out bytes.Buffer
	var err error
	if pretty {
		err = json.Indent(&out, []byte(src), "", "  ")
	} else {
		err = json.Compact(&out, []byte(src))
	}
	if err != nil {
		t.setNotice("Invalid JSON: "+err.Error(), true)
		t.editErr = err
		return
	}
	t.setText(out.String())
	t.editDirty = true
	t.setNotice("Formatted · not saved", false)
}

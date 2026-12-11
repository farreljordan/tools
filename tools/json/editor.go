package json

import (
	"image"
	"os"
	"path/filepath"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

func (t *Tool) enterEdit(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.Size() > 32<<20 {
		t.setNotice("Editing is limited to 32MB; this file stays read-only.", true)
		return
	}
	t.editing = true
	t.editDirty = false
	t.editErr = d.Err()
	text := string(d.Data())
	t.editOriginal = text
	t.lastSnap = text
	t.lastSnapAt = time.Now()
	t.undoStack = t.undoStack[:0]
	t.redoStack = t.redoStack[:0]
	t.editEditor.SetText(text)
	t.editEditor.SetCaret(0, 0)
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) exitEdit(gtx layout.Context) {
	if t.editDirty {
		t.setNotice("Save with Ctrl+S or Discard from the menu.", true)
		return
	}
	t.editing = false
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) discardEdit(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	t.editEditor.SetText(string(d.Data()))
	t.editDirty = false
	t.editErr = d.Err()
	t.editing = false
	t.undoStack = t.undoStack[:0]
	t.redoStack = t.redoStack[:0]
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) pushSnapshot() {
	text := t.editEditor.Text()
	if text == t.lastSnap {
		return
	}
	if time.Since(t.lastSnapAt) < 350*time.Millisecond {
		return
	}
	t.undoStack = append(t.undoStack, t.lastSnap)
	if len(t.undoStack) > 100 {
		t.undoStack = t.undoStack[1:]
	}
	t.redoStack = t.redoStack[:0]
	t.lastSnap = text
	t.lastSnapAt = time.Now()
}

func (t *Tool) undo() {
	if len(t.undoStack) == 0 {
		return
	}
	t.redoStack = append(t.redoStack, t.editEditor.Text())
	text := t.undoStack[len(t.undoStack)-1]
	t.undoStack = t.undoStack[:len(t.undoStack)-1]
	t.editEditor.SetText(text)
	t.editDirty = text != t.editOriginal
}

func (t *Tool) redo() {
	if len(t.redoStack) == 0 {
		return
	}
	t.undoStack = append(t.undoStack, t.editEditor.Text())
	text := t.redoStack[len(t.redoStack)-1]
	t.redoStack = t.redoStack[:len(t.redoStack)-1]
	t.editEditor.SetText(text)
	t.editDirty = text != t.editOriginal
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".edit-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (t *Tool) saveEdit(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	text := t.editEditor.Text()
	if err := validate([]byte(text)); err != nil {
		t.editErr = err
		t.setNotice("Not saved: invalid JSON", true)
		t.invalidate()
		return
	}
	if err := writeAtomic(d.Path, []byte(text)); err != nil {
		t.setNotice("Save failed: "+err.Error(), true)
		t.invalidate()
		return
	}
	id := d.ID
	label, group, libPath, tempPath := d.label, d.libraryGroup, d.libraryPath, d.tempPath
	nd, err := openDocument(id, d.Path)
	if err != nil {
		t.setNotice("Reopen failed: "+err.Error(), true)
		return
	}
	nd.label, nd.libraryGroup, nd.libraryPath, nd.tempPath = label, group, libPath, tempPath
	t.mu.Lock()
	t.docs[t.active] = nd
	t.mu.Unlock()
	d.Close()
	t.editDirty = false
	t.editErr = nil
	t.editOriginal = text
	t.lastSnap = text
	t.selRow = 0
	t.dirty = true
	t.rebuild()
	t.copyNote = "Saved"
	t.copyAt = time.Now()
	t.copyErr = false
	t.invalidate()
}

func (t *Tool) editorPane(gtx layout.Context, env tool.Env) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	if env.Active && !t.findOpen && !gtx.Focused(&t.editEditor) {
		gtx.Execute(key.FocusCmd{Tag: &t.editEditor})
	}
	layout.Inset{Left: unit.Dp(18), Right: unit.Dp(18), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				status := "EDITING"
				c := th.Palette.Warning
				if t.editDirty {
					status = "EDITED"
				}
				if t.editErr != nil {
					status += " · invalid"
					c = th.Palette.Error
				} else if !t.editDirty {
					status += " · valid"
					c = th.Palette.Success
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, status, th.Type.Micro, c, false)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, "Ctrl+Z undo   Ctrl+S save   Ctrl+F find", th.Type.Micro, th.Palette.Faint, false)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := materialEditor(env, &t.editEditor, "")
				ed.Color = th.Palette.Fg
				ed.TextSize = th.Type.Code
				ed.Font = ui.Face(true)
				return ed.Layout(gtx)
			}),
		)
	})
}

func (t *Tool) newDocument(gtx layout.Context) {
	t.mu.Lock()
	id := t.nextID
	t.nextID++
	t.mu.Unlock()
	d, err := openPasted(id, []byte("{\n\n}"))
	if err != nil {
		t.setNotice("New file failed: "+err.Error(), true)
		return
	}
	d.label = "Untitled"
	t.addDocument(d)
	t.enterEdit(gtx)
}

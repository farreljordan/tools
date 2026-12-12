package json

import (
	"image"
	"os"
	"path/filepath"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// applyDefaultView decides Tree vs Raw, and whether Raw starts editable, when
// a document becomes active. The choice is persisted so it survives restarts.
func (t *Tool) applyDefaultView(d *Document) {
	if d == nil {
		t.rawView = false
		t.editing = false
		t.escapedSrc = false
		return
	}
	t.escapedSrc = d.EscapedSource() != nil
	if d.Size() > 32<<20 {
		t.rawView = false
		t.editing = false
		return
	}
	t.rawView = t.defaultRaw
	t.editing = t.rawView && t.defaultEditable
	t.rawEscaped = false
	if t.rawView {
		t.loadRawBuffer(d)
	}
}

// loadRawBuffer fills the raw editor from the document. Raw is always loaded
// from the JSON tree payload unless the escaped-source view is selected.
func (t *Tool) loadRawBuffer(d *Document) {
	t.rawDocID = d.ID
	t.escapedSrc = d.EscapedSource() != nil
	t.editErr = d.Err()
	var text string
	if t.rawEscaped && t.escapedSrc {
		text = string(d.EscapedSource())
		t.editing = false
	} else {
		text = string(d.Data())
	}
	t.editOriginal = text
	t.editDirty = false
	t.editEditor.ReadOnly = !t.editing
	t.editEditor.SetText(text)
	t.editEditor.SetCaret(0, 0)
	t.undoStack = t.undoStack[:0]
	t.redoStack = t.redoStack[:0]
	t.lastSnap = text
	t.lastSnapAt = time.Now()
}

// setRawView switches between the folded Tree and the Raw text view.
func (t *Tool) setRawView(gtx layout.Context, raw bool) {
	d := t.Active()
	if d == nil {
		return
	}
	if raw && d.Size() > 32<<20 {
		t.setNotice("Raw view is limited to 32MB; this file stays in Tree view.", true)
		return
	}
	if !raw && t.editDirty {
		t.setNotice("Save with Ctrl+S or Discard before leaving Raw.", true)
		return
	}
	if raw == t.rawView {
		return
	}
	t.rawView = raw
	if raw {
		if t.rawDocID != d.ID {
			t.rawEscaped = false
			t.loadRawBuffer(d)
		}
	} else {
		t.editing = false
		gtx.Execute(key.FocusCmd{})
		if t.host != nil {
			t.host.CaptureKeyboard(false)
		}
	}
	t.invalidate()
}

// setEditing turns the Raw view editable or read-only without leaving Raw.
func (t *Tool) setEditing(gtx layout.Context, on bool) {
	d := t.Active()
	if d == nil {
		return
	}
	if on {
		if !t.rawView {
			t.rawView = true
			t.rawEscaped = false
			t.loadRawBuffer(d)
		}
		if t.rawEscaped {
			t.rawEscaped = false
			t.loadRawBuffer(d)
		}
		if t.rawDocID != d.ID {
			t.loadRawBuffer(d)
		}
		t.editing = true
		t.editEditor.ReadOnly = false
		if t.host != nil {
			t.host.CaptureKeyboard(true)
		}
		gtx.Execute(key.FocusCmd{Tag: &t.editEditor})
	} else {
		if t.editDirty {
			t.setNotice("Save with Ctrl+S or Discard before switching to read-only.", true)
			return
		}
		t.editing = false
		t.editEditor.ReadOnly = true
		gtx.Execute(key.FocusCmd{})
		if t.host != nil {
			t.host.CaptureKeyboard(false)
		}
	}
	t.invalidate()
}

func (t *Tool) toggleEditing(gtx layout.Context) {
	t.setEditing(gtx, !t.editing)
}

// enterEdit is kept for menu/panel actions: it opens Raw and makes it editable.
func (t *Tool) enterEdit(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.Size() > 32<<20 {
		t.setNotice("Editing is limited to 32MB; this file stays read-only.", true)
		return
	}
	t.setEditing(gtx, true)
}

func (t *Tool) exitEdit(gtx layout.Context) {
	if t.editDirty {
		t.setNotice("Save with Ctrl+S or Discard from the menu.", true)
		return
	}
	t.setEditing(gtx, false)
}

func (t *Tool) discardEdit(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	t.editing = false
	t.rawEscaped = false
	t.loadRawBuffer(d)
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

// toggleEscapedView switches the Raw pane between the JSON payload and the
// original escaped text it was pasted from.
func (t *Tool) toggleEscapedView(gtx layout.Context) {
	d := t.Active()
	if d == nil || d.EscapedSource() == nil {
		return
	}
	if t.editDirty {
		t.setNotice("Save with Ctrl+S or Discard before changing the Raw source.", true)
		return
	}
	t.rawView = true
	t.rawEscaped = !t.rawEscaped
	t.editing = false
	t.loadRawBuffer(d)
	t.invalidate()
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
	if t.rawEscaped {
		t.setNotice("Escaped source is read-only. Switch to JSON to edit.", true)
		return
	}
	text := t.editEditor.Text()
	if err := validate([]byte(text)); err != nil {
		t.editErr = err
		t.setNotice("Not saved: invalid JSON", true)
		t.invalidate()
		return
	}
	target := d.Path
	if d.libraryPath != "" {
		target = d.libraryPath
	}
	if err := writeAtomic(target, []byte(text)); err != nil {
		t.setNotice("Save failed: "+err.Error(), true)
		t.invalidate()
		return
	}
	id := d.ID
	label, group, libPath, tempPath := d.label, d.libraryGroup, d.libraryPath, d.tempPath
	nd, err := openDocument(id, target)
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
	t.loadRawBuffer(nd)
	t.editEditor.ReadOnly = !t.editing
	t.copyNote = "Saved"
	t.copyAt = time.Now()
	t.copyErr = false
	t.invalidate()
}

// rawPane draws the Raw view. The same editor is used read-only or editable so
// selection, scrolling and copy shortcuts keep working in both modes.
func (t *Tool) rawPane(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	if env.Active && t.editing && !t.findOpen && !gtx.Focused(&t.editEditor) {
		gtx.Execute(key.FocusCmd{Tag: &t.editEditor})
	}
	layout.Inset{Left: unit.Dp(18), Right: unit.Dp(18), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				status := "RAW · READ-ONLY"
				c := th.Palette.Faint
				hint := "Click Edit to change it, or copy the text as-is"
				switch {
				case t.rawEscaped:
					status = "RAW · ESCAPED SOURCE · READ-ONLY"
					c = th.Palette.Warning
					hint = "This is exactly what was pasted"
				case t.editing && t.editDirty:
					status = "RAW · EDITED · NOT SAVED"
					c = th.Palette.Warning
					hint = "Ctrl+Z undo   Ctrl+S save   Ctrl+F find"
				case t.editing:
					status = "RAW · EDITABLE"
					c = th.Palette.Success
					hint = "Ctrl+Z undo   Ctrl+S save   Ctrl+F find"
				}
				if t.editErr != nil {
					status += " · INVALID"
					c = th.Palette.Error
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, status, th.Type.Micro, c, false)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, hint, th.Type.Micro, th.Palette.Faint, false)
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
	t.rawView = true
	t.rawEscaped = false
	t.editing = true
	t.loadRawBuffer(d)
	t.editEditor.ReadOnly = false
	if t.host != nil {
		t.host.CaptureKeyboard(true)
	}
	gtx.Execute(key.FocusCmd{Tag: &t.editEditor})
}

func (t *Tool) handleRawKeys(gtx layout.Context) {
	if t.editing {
		for {
			ev, ok := t.editEditor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				text := t.editEditor.Text()
				t.editDirty = text != t.editOriginal
				t.pushSnapshot()
				if len(text) <= 512<<10 {
					t.editErr = validate([]byte(text))
				}
				t.invalidate()
			}
		}
	}
	filters := []key.Filter{
		{Name: "S", Required: key.ModShortcut},
		{Name: "F", Required: key.ModShortcut},
		{Name: "E", Required: key.ModShortcut},
		{Name: key.NameEscape},
	}
	if t.editing {
		filters = append(filters,
			key.Filter{Name: "Z", Required: key.ModShortcut},
			key.Filter{Name: "Y", Required: key.ModShortcut},
			key.Filter{Name: "N", Required: key.ModShortcut},
		)
	} else {
		filters = append(filters,
			key.Filter{Name: "E"},
			key.Filter{Name: "C"},
			key.Filter{Name: "S"},
			key.Filter{Name: "F"},
			key.Filter{Name: "L"},
			key.Filter{Name: "T"},
			key.Filter{Name: "R"},
		)
	}
	var evs []event.Filter
	for _, f := range filters {
		evs = append(evs, f)
	}
	for {
		ev, ok := gtx.Event(evs...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameEscape:
			if t.editing {
				t.exitEdit(gtx)
			} else {
				t.setRawView(gtx, false)
			}
		case e.Name == "S":
			t.saveAction(gtx)
		case e.Name == "F":
			t.openFind(gtx)
		case e.Name == "E" && e.Modifiers.Contain(key.ModShortcut):
			t.toggleEditing(gtx)
		case e.Name == "E":
			t.toggleEscapedView(gtx)
		case e.Name == "C":
			t.copyRaw(gtx)
		case e.Name == "L":
			t.openLibrary(gtx)
		case e.Name == "T":
			t.setRawView(gtx, false)
		case e.Name == "R":
			t.setRawView(gtx, true)
		case e.Name == "Z":
			t.undo()
		case e.Name == "Y":
			t.redo()
		case e.Name == "N":
			if !t.editDirty {
				t.newDocument(gtx)
			}
		}
	}
}

// saveAction is the toolbar/Ctrl+S action. Pasted documents are written to
// their temp buffer first, then the Library picker opens so the result is
// actually stored. Editing an already-saved library file writes it in place.
func (t *Tool) saveAction(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if !t.editing {
		t.startSave(gtx)
		return
	}
	t.saveEdit(gtx)
	if t.editDirty {
		return
	}
	if nd := t.Active(); nd != nil && nd.tempPath != "" {
		t.startSave(gtx)
	}
}

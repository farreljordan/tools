package json

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"unsafe"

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
	if d.Size() > rawLimit {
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
	switch {
	case t.rawEscaped && t.escapedSrc:
		text = string(d.EscapedSource())
		t.editing = false
	case d.escapedView && !t.editing && d.Size() <= rawLimit:
		out, _ := escapeString(d.Data())
		text = string(out)
		t.editing = false
	default:
		text = string(d.Data())
	}
	t.editOriginal = text
	t.editDirty = false
	t.rawArea.Editor.ReadOnly = !t.editing
	t.rawArea.Editor.SetText(text)
	t.rawArea.TextChanged()
	t.rawArea.Editor.SetCaret(0, 0)
	t.undoStack = t.undoStack[:0]
	t.redoStack = t.redoStack[:0]
	t.lastSnap = text
	t.lastSnapAt = time.Now()
}

// rawEdited refreshes the Raw state after the editor text changes. It is used
// by both ChangeEvents and programmatic indent/outdent (which cannot produce a
// ChangeEvent).
func (t *Tool) rawEdited() {
	text := t.rawArea.Editor.Text()
	t.editDirty = text != t.editOriginal
	t.pushSnapshot()
	t.checkRaw(text)
	t.invalidate()
}

// rawCheckSync is the largest Raw text checked on every keystroke. Larger
// texts are checked on a background goroutine once typing pauses, and the
// result shows on the next frame (applyRawCheck).
const (
	rawCheckSync  = 512 << 10
	rawCheckPause = 250 * time.Millisecond
)

// rawCheck is the result of a background check of the Raw text.
type rawCheck struct {
	mu    sync.Mutex
	seq   int
	ready bool
	err   error
}

func (t *Tool) checkRaw(text string) {
	t.rawChk.mu.Lock()
	t.rawChk.seq++
	seq := t.rawChk.seq
	t.rawChk.ready = false
	t.rawChk.mu.Unlock()
	if len(text) <= rawCheckSync {
		t.editErr = validate([]byte(text))
		return
	}
	go func() {
		time.Sleep(rawCheckPause)
		t.rawChk.mu.Lock()
		stale := t.rawChk.seq != seq
		t.rawChk.mu.Unlock()
		if stale {
			return // more typing since; a newer check is pending
		}
		err := validate(unsafe.Slice(unsafe.StringData(text), len(text)))
		t.rawChk.mu.Lock()
		if t.rawChk.seq == seq {
			t.rawChk.ready, t.rawChk.err = true, err
		}
		t.rawChk.mu.Unlock()
		t.invalidate()
	}()
}

// applyRawCheck moves a finished background check into editErr. It runs on
// the UI goroutine every frame.
func (t *Tool) applyRawCheck() {
	t.rawChk.mu.Lock()
	if t.rawChk.ready {
		t.editErr = t.rawChk.err
		t.rawChk.ready = false
	}
	t.rawChk.mu.Unlock()
}

// setDiffView opens the git-review diff of the current document against its
// saved/pasted base. It applies pending Raw edits first so the diff reflects
// exactly what a Copy would produce.
func (t *Tool) setDiffView(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if t.rawView && t.editDirty && !t.commitRaw() {
		return
	}
	t.rawView = false
	t.editing = false
	t.diffView = true
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
	t.invalidate()
}

// setRawView switches between the folded Tree and the Raw text view.
func (t *Tool) setRawView(gtx layout.Context, raw bool) {
	d := t.Active()
	if d == nil {
		return
	}
	if raw && d.Size() > rawLimit {
		t.setNotice("Raw view is limited to 32MB; this file stays in Tree view.", true)
		return
	}
	if raw == t.rawView && !t.diffView {
		return
	}
	if !raw && !t.commitRaw() {
		return
	}
	t.rawView = raw
	t.diffView = false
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
	if t.findOpen {
		t.startFind(gtx)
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
		t.editing = true
		if !t.rawView {
			t.rawView = true
		}
		// Editing always edits the JSON bytes. An escaped view is a
		// presentation mode: it stays on and comes back when editing ends.
		if d.escapedView || t.rawEscaped || t.rawDocID != d.ID {
			t.rawEscaped = false
			t.loadRawBuffer(d)
		}
		t.rawArea.Editor.ReadOnly = false
		if t.host != nil {
			t.host.CaptureKeyboard(true)
		}
		gtx.Execute(key.FocusCmd{Tag: &t.rawArea.Editor})
	} else {
		if !t.commitRaw() {
			return
		}
		t.editing = false
		if nd := t.Active(); nd != nil && nd.escapedView {
			t.loadRawBuffer(nd)
		} else {
			t.rawArea.Editor.ReadOnly = true
		}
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
	if d.Size() > rawLimit {
		t.setNotice("Editing is limited to 32MB; this file stays read-only.", true)
		return
	}
	t.setEditing(gtx, true)
}

func (t *Tool) exitEdit(gtx layout.Context) {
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
	t.notify("Discarded unsaved edits", ui.LevelInfo)
}

// toggleEscapedView switches the Raw pane between the JSON payload and the
// original escaped text it was pasted from.
func (t *Tool) toggleEscapedView(gtx layout.Context) {
	d := t.Active()
	if d == nil || d.EscapedSource() == nil {
		return
	}
	if !t.commitRaw() {
		return
	}
	t.rawView = true
	t.rawEscaped = !t.rawEscaped
	t.editing = false
	t.loadRawBuffer(d)
	t.invalidate()
}

// Raw text undo. Typing is grouped into bursts: a pause of more than
// undoGroup starts a new undo step. A step stores only what changed (where,
// the text before, the text after), so even a large document keeps a long
// history; the cap is on changed bytes, not document size.
const (
	undoGroup    = 600 * time.Millisecond
	undoMaxSteps = 1000
	undoMaxBytes = 64 << 20
)

// textEdit turns text A into text B by replacing old with new at byte at.
type textEdit struct {
	at       int
	old, new string
}

func diffText(a, b string) textEdit {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	return textEdit{at: pre, old: a[pre : len(a)-suf], new: b[pre : len(b)-suf]}
}

// back undoes e on text (which must be e's "after" text).
func (e textEdit) back(text string) string {
	return text[:e.at] + e.old + text[e.at+len(e.new):]
}

// forward redoes e on text (which must be e's "before" text).
func (e textEdit) forward(text string) string {
	return text[:e.at] + e.new + text[e.at+len(e.old):]
}

func (e textEdit) size() int { return len(e.old) + len(e.new) }

func (t *Tool) pushSnapshot() {
	text := t.rawArea.Editor.Text()
	if text == t.lastSnap {
		return
	}
	if len(t.undoStack) == 0 || time.Since(t.lastSnapAt) > undoGroup {
		// A new burst: diff against the text it started from. Strings are
		// immutable, so keeping it costs no copy.
		t.groupStart = t.lastSnap
		t.undoStack = append(t.undoStack, textEdit{})
	}
	t.undoStack[len(t.undoStack)-1] = diffText(t.groupStart, text)
	total := 0
	for _, e := range t.undoStack {
		total += e.size()
	}
	for len(t.undoStack) > 1 && (len(t.undoStack) > undoMaxSteps || total > undoMaxBytes) {
		total -= t.undoStack[0].size()
		t.undoStack = t.undoStack[1:]
	}
	t.redoStack = t.redoStack[:0]
	t.lastSnap = text
	t.lastSnapAt = time.Now()
}

func (t *Tool) undo() bool {
	if len(t.undoStack) == 0 {
		return false
	}
	e := t.undoStack[len(t.undoStack)-1]
	t.undoStack = t.undoStack[:len(t.undoStack)-1]
	t.redoStack = append(t.redoStack, e)
	t.setRawText(e.back(t.rawArea.Editor.Text()))
	return true
}

func (t *Tool) redo() bool {
	if len(t.redoStack) == 0 {
		return false
	}
	e := t.redoStack[len(t.redoStack)-1]
	t.redoStack = t.redoStack[:len(t.redoStack)-1]
	t.undoStack = append(t.undoStack, e)
	t.setRawText(e.forward(t.rawArea.Editor.Text()))
	return true
}

// setRawText replaces the Raw buffer for undo/redo and puts the caret where
// the two texts first differ, so the change is in view.
func (t *Tool) setRawText(text string) {
	cur := t.rawArea.Editor.Text()
	n := 0
	for n < len(cur) && n < len(text) && cur[n] == text[n] {
		n++
	}
	for n > 0 && n < len(text) && !utf8.RuneStart(text[n]) {
		n--
	}
	caret := utf8.RuneCountInString(text[:n])
	t.rawArea.TextChanged()
	t.rawArea.Editor.SetText(text)
	t.rawArea.Editor.SetCaret(caret, caret)
	t.lastSnap = text
	t.lastSnapAt = time.Time{}
	t.editDirty = text != t.editOriginal
	t.checkRaw(text)
	t.invalidate()
}

// canUndo reports whether Undo has something to do: typing in Raw first,
// then whole-document steps (transforms, applied edits).
func (t *Tool) canUndo(d *Document) bool {
	if t.rawView && t.editing && len(t.undoStack) > 0 {
		return true
	}
	return d != nil && (len(d.history) > 0 || d.escapedView)
}

func (t *Tool) canRedo(d *Document) bool {
	if t.rawView && t.editing && len(t.redoStack) > 0 {
		return true
	}
	return d != nil && len(d.future) > 0
}

// undoAction is the Undo/Redo button and Cmd/Ctrl+Z (Shift for redo).
func (t *Tool) undoAction(gtx layout.Context, redo bool) {
	if t.rawView && t.editing {
		if redo {
			if t.redo() {
				return
			}
		} else if t.undo() {
			return
		}
	}
	if redo {
		t.redoTransform(gtx)
		return
	}
	t.undoTransform(gtx)
}

func writeAtomic(path string, data []byte) error {
	// Write through a symlink to its target instead of replacing the link
	// with a regular file.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	// Keep an existing file's permissions; new files stay private (0600,
	// what CreateTemp makes).
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".edit-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		f.Close()
		return err
	}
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

// saveAction is the Save button and Cmd/Ctrl+S. Raw edits are applied first.
// Library documents are written in place, files opened from disk are written
// back to that file, and new or pasted documents open the Library save
// dialog (name + folder) so nothing ever asks for an OS path.
func (t *Tool) saveAction(gtx layout.Context) {
	if t.Active() == nil {
		return
	}
	if !t.commitRaw() {
		return
	}
	d := t.Active()
	switch {
	case d.libraryPath != "":
		name := strings.TrimSuffix(filepath.Base(d.libraryPath), ".json")
		if err := t.saveActiveAs(d.libraryGroup, name); err != nil {
			t.notify("Save failed: "+err.Error(), ui.LevelError)
			return
		}
		t.notifySaved("Saved · " + d.libraryGroup + " / " + name)
	case d.diskPath != "":
		if !d.modified {
			t.notify("No changes to save", ui.LevelInfo)
			return
		}
		if err := writeAtomic(d.diskPath, d.Data()); err != nil {
			t.notify("Save failed: "+err.Error(), ui.LevelError)
			return
		}
		d.modified = false
		d.clearBase()
		d.Touch()
		t.notifySaved("Saved to " + filepath.Base(d.diskPath))
	default:
		t.startSave(gtx)
	}
	t.invalidate()
}

// notifySaved confirms a save, warning when the saved text is not valid JSON
// yet (saving is allowed so work in progress is never lost).
func (t *Tool) notifySaved(msg string) {
	if d := t.Active(); d != nil && d.Err() != nil {
		off, _ := parseOff(d.Err())
		line, _, _, _ := LineCol(d.Data(), off)
		t.notify(fmt.Sprintf("%s · not valid JSON yet (line %d)", msg, line), ui.LevelWarning)
		return
	}
	t.notify(msg, ui.LevelSuccess)
}

// gotoError puts the Raw caret on the reported error, turning editing on.
func (t *Tool) gotoError(gtx layout.Context, err error) {
	if err == nil {
		return
	}
	if !t.rawView || !t.editing {
		t.enterEdit(gtx)
	}
	if !t.editing {
		return
	}
	off, _ := parseOff(err)
	text := t.rawArea.Editor.Text()
	if off > len(text) {
		off = len(text)
	}
	if off < 0 {
		off = 0
	}
	r := utf8.RuneCountInString(text[:off])
	t.rawArea.Editor.SetCaret(r, r)
	gtx.Execute(key.FocusCmd{Tag: &t.rawArea.Editor})
}

// rawState describes the Raw view in one short chip.
func (t *Tool) rawState(d *Document) (string, ui.Level) {
	err := d.Err()
	if t.editing {
		err = t.editErr
	}
	switch {
	case err != nil:
		// Cache per error value: building it needs the editor text, which is
		// a full copy of the buffer.
		if t.errLabelFor != err {
			off, msg := parseOff(err)
			src := d.Data()
			if t.editing {
				src = []byte(t.rawArea.Editor.Text())
			}
			line, col, _, _ := LineCol(src, off)
			t.errLabelFor = err
			t.errLabel = fmt.Sprintf("Invalid · line %d, col %d · %s", line, col, msg)
		}
		return t.errLabel, ui.LevelError
	case t.rawEscaped:
		return "Original escaped text · read-only", ui.LevelWarning
	case t.editing && d.escapedView && t.editDirty:
		return "Edited JSON · escaped view stays on · applies on Tree, Save or transform", ui.LevelWarning
	case t.editing && d.escapedView:
		return "Editing JSON · escaped view stays on", ui.LevelSuccess
	case t.editing && t.editDirty:
		return "Edited · applies on Tree, Save or any transform", ui.LevelWarning
	case t.editing:
		return "Editing", ui.LevelSuccess
	case d.escapedView || (d.Size() > 0 && d.Data()[0] == '"'):
		return "Escaped JSON string · ready to copy", ui.LevelSuccess
	default:
		return "Read-only", ui.LevelInfo
	}
}

// rawPane draws the Raw view: a fixed-height status strip (so errors never
// push the text down) above the editor. The same editor is used read-only or
// editable so selection, scrolling and copy keep working in both modes.
func (t *Tool) rawPane(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	if env.Active && (t.editing || t.rawFocus) && !t.findOpen && !t.libraryOpen && !t.renameBar && !gtx.Focused(&t.rawArea.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.rawArea.Editor})
	}
	t.rawFocus = false
	stripH := gtx.Dp(unit.Dp(34))
	strip := image.Rect(0, 0, gtx.Constraints.Max.X, stripH)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, stripH-1, strip.Max.X, stripH))
	label, level := t.rawState(d)
	err := d.Err()
	if t.editing {
		err = t.editErr
	}
	for t.btn("raw.goto").Clicked(gtx) {
		t.gotoError(gtx, err)
	}
	ui.CenterRow(gtx, strip, unit.Dp(14), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return env.UI.Chip(gtx, label, level)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if err == nil {
					hint := ui.Key("E") + " edit   " + ui.Key("S") + " save"
					if t.editing {
						hint = ui.Key("Z") + " undo   " + ui.Key("1") + " tree"
					}
					if gtx.Constraints.Max.X < gtx.Dp(unit.Dp(200)) {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, hint, th.Type.Micro, th.Palette.Faint, false)
					})
				}
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Button(gtx, t.btn("raw.goto"), ui.ButtonStyle{Label: "Go to error", Compact: true, Variant: ui.BtnGhost})
				})
			}),
		)
	})
	body := image.Rect(0, stripH, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	// A selection made by search is drawn in the match colour so it stands
	// out; a selection the user drags stays normal.
	st := ui.CodeAreaStyle{LineNumbers: t.lineNums}
	if a, b := t.rawArea.Editor.Selection(); a != b && [2]int{min(a, b), max(a, b)} == t.matchSel {
		st.SelectionColor = th.Palette.MatchBg
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return env.UI.CodeArea(gtx, &t.rawArea, st)
	})
	t.rawContextArea(gtx, body)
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
	t.rawArea.Editor.ReadOnly = false
	if t.host != nil {
		t.host.CaptureKeyboard(true)
	}
	gtx.Execute(key.FocusCmd{Tag: &t.rawArea.Editor})
}

func (t *Tool) handleRawKeys(gtx layout.Context) {
	if t.editing {
		for {
			ev, ok := t.rawArea.Editor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				t.rawArea.TextChanged()
				t.rawEdited()
			}
		}
	}
	// Raw has no single-letter shortcuts, even read-only: letters always type
	// (or do nothing) and every command needs Cmd/Ctrl.
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if t.editing {
				t.exitEdit(gtx)
			} else {
				t.setRawView(gtx, false)
			}
		}
	}
}

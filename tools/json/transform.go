package json

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/ui"
)

// Transforms (unescape, escape, pretty, minify, value edits, applied Raw
// edits) replace the document's bytes instead of only the Raw buffer. Tree and
// Raw therefore always show the same content, and every step can be undone.
// The new bytes go to a temp file that is memory-mapped like any document, so
// large-file behaviour is unchanged.

const (
	// rawLimit is the largest document the Raw view loads: its text editor
	// holds and lays out the whole text. Tree, transforms, edits, search and
	// Undo work on documents of any size.
	rawLimit = 32 << 20
	// historyLimit is how many Undo steps are kept. Versions are files on
	// disk (versions.go), so size does not matter, only count and the disk
	// budget below.
	historyLimit = 100
	// historyDisk caps the disk the Undo history of one document uses. The
	// newest historyKeep steps are kept whatever their size.
	historyDisk = 2 << 30
	historyKeep = 5
)

// notify sends a toast through the shell. Tools never draw their own.
func (t *Tool) notify(msg string, level ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, level)
	}
}

// setNotice is the older success/error notice API, kept for call sites.
func (t *Tool) setNotice(msg string, isErr bool) {
	if isErr {
		t.notify(msg, ui.LevelError)
	} else {
		t.notify(msg, ui.LevelSuccess)
	}
	t.invalidate()
}

// errorSummary turns a validation error into "line 3, col 7: expected ','"
// using the bytes it was produced from.
func errorSummary(data []byte, err error) string {
	off, msg := parseOff(err)
	line, col, _, _ := LineCol(data, off)
	return fmt.Sprintf("line %d, col %d: %s", line, col, msg)
}

// replaceData swaps the active document's bytes for data. remap translates
// expanded-node offsets from the old bytes to the new ones; nil collapses to
// the root. escaped is kept as the "original escaped source" for Raw.
func (t *Tool) replaceData(data, escaped []byte, remap func(int) (int, bool), record bool) error {
	return t.replaceWith(func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, nil, escaped, remap, record)
}

// replaceWith is replaceData for output streamed by write straight into the
// new version file, so a transform's result never has to fit in memory.
// write may return errUnchanged to cancel (nothing is replaced). check, if
// set, vets the new bytes before they replace the document; its error is
// returned and nothing changes.
func (t *Tool) replaceWith(write func(io.Writer) error, check func([]byte) error, escaped []byte, remap func(int) (int, bool), record bool) error {
	old := t.Active()
	if old == nil {
		return fmt.Errorf("no document is open")
	}
	dir, err := cacheDir()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "edit-*.json")
	if err != nil {
		return err
	}
	path := f.Name()
	bw := bufio.NewWriterSize(f, 1<<20)
	if err := write(bw); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	var hist, future []*snapshot
	dropped := 0
	if record {
		s, err := takeSnapshot(old)
		if err != nil {
			os.Remove(path)
			return err
		}
		full := append(retainAll(old.history), s)
		hist = trimHistory(full)
		dropped = len(full) - len(hist)
	} else {
		hist, future = retainAll(old.history), retainAll(old.future)
	}
	var remapFor func([]byte) func(int) (int, bool)
	if remap != nil {
		remapFor = func([]byte) func(int) (int, bool) { return remap }
	}
	if err := t.installVersion(old, path, nil, escaped, remapFor, hist, future, check); err != nil {
		os.Remove(path)
		releaseAll(hist)
		releaseAll(future)
		return err
	}
	if nd := t.Active(); nd != nil && nd.escapedView {
		// Escape was turned on at history step escapeAt; trimmed steps
		// shift it.
		nd.escapeAt = max(0, nd.escapeAt-dropped)
	}
	return nil
}

// trimHistory drops the oldest Undo steps beyond historyLimit or the disk
// budget, always keeping the newest historyKeep.
func trimHistory(h []*snapshot) []*snapshot {
	for len(h) > historyLimit {
		h[0].release()
		h = h[1:]
	}
	total := int64(0)
	for i := len(h) - 1; i >= 0; i-- {
		if fi, err := os.Stat(h[i].path); err == nil {
			total += fi.Size()
		}
		if total > historyDisk && len(h)-i > historyKeep {
			releaseAll(h[:i+1])
			return h[i+1:]
		}
	}
	return h
}

// installVersion makes the file at path the active document in old's place.
// snap is set when path is a version file (Undo/Redo); otherwise the new
// document owns path as its temp file. hist and future are references the
// caller hands over. remapFor, given the new bytes, translates expanded
// nodes; nil collapses to the root.
func (t *Tool) installVersion(old *Document, path string, snap *snapshot, escaped []byte, remapFor func([]byte) func(int) (int, bool), hist, future []*snapshot, check func([]byte) error) error {
	nd, err := openDocument(old.ID, path)
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(nd.Data()); err != nil {
			nd.Close()
			return err
		}
	}
	if snap != nil {
		nd.snap = snap
	} else {
		nd.tempPath = path
	}
	nd.Name = old.Name
	nd.label = old.label
	nd.libraryPath = old.libraryPath
	nd.libraryGroup = old.libraryGroup
	nd.diskPath = old.diskPath
	nd.escapedSource = escaped
	nd.modified = true
	nd.history, nd.future = hist, future
	nd.escapedView, nd.escapeAt = old.escapedView, old.escapeAt
	// The Diff base: the clean version before the first unsaved change.
	if old.base != nil {
		nd.base = &lazyMap{snap: old.base.snap.retain()}
	} else if s, err := takeSnapshot(old); err == nil {
		nd.base = &lazyMap{snap: s}
	}
	if remapFor != nil {
		remap := remapFor(nd.Data())
		old.cacheMu.Lock()
		for k, on := range old.expanded {
			if !on {
				continue
			}
			if nk, ok := remap(k); ok {
				nd.expanded[nk] = true
			}
		}
		old.cacheMu.Unlock()
	}
	t.mu.Lock()
	for i, d := range t.docs {
		if d == old {
			t.docs[i] = nd
		}
	}
	t.mu.Unlock()
	t.retire(old)
	t.hlQuery = ""
	t.matchSel = [2]int{}
	t.dirty = true
	t.rebuild()
	// Reload Raw from the new bytes so the editor and the tree agree. When
	// Raw is not showing, only mark it stale: laying out a large document
	// in the hidden editor after every edit took seconds. Opening Raw
	// reloads it (rawDocID no longer matches).
	t.rawEscaped = false
	if t.rawView {
		t.loadRawBuffer(nd)
	} else {
		t.rawDocID = 0
	}
	t.rawArea.Editor.ReadOnly = !t.editing
	if t.findOpen && !t.rawView {
		// Tree find results hold byte offsets into the old bytes; jumping
		// to one after an edit would land on a non-node and mark the
		// document invalid. Search the new bytes again.
		t.startFind(layout.Context{})
	}
	t.invalidate()
	return nil
}

// retire closes a replaced document at the start of the next frame. The
// current frame may still be drawing from it (a toolbar click runs before the
// tree is laid out), so unmapping it immediately would fault.
func (t *Tool) retire(d *Document) {
	t.retired = append(t.retired, d)
	t.invalidate()
}

func (t *Tool) closeRetired() {
	for _, d := range t.retired {
		d.Close()
	}
	t.retired = t.retired[:0]
}

// sourceText is what a transform reads: the Raw buffer when it holds edits,
// otherwise the document bytes (mapped, never copied).
func (t *Tool) sourceText() ([]byte, bool) {
	d := t.Active()
	if d == nil {
		return nil, false
	}
	if t.rawView && t.editing && t.editDirty {
		return []byte(t.rawArea.Editor.Text()), true
	}
	return d.Data(), true
}

// commitRaw applies unsaved Raw edits to the document. It returns false and
// explains why when the buffer is not valid JSON.
func (t *Tool) commitRaw() bool {
	if !(t.rawView && t.editDirty) {
		return true
	}
	d := t.Active()
	if d == nil {
		return true
	}
	// Invalid text is applied too: the document keeps its error (shown in
	// the status bar and Raw strip) and can still be saved, searched and
	// fixed later. Transforms that need valid JSON check for themselves.
	text := []byte(t.rawArea.Editor.Text())
	editing := t.editing
	sel0, sel1 := t.rawArea.Editor.Selection()
	if err := t.replaceData(text, nil, nil, true); err != nil {
		t.notify("Could not apply edits: "+err.Error(), ui.LevelError)
		return false
	}
	t.editing = editing
	t.rawArea.Editor.ReadOnly = !editing
	t.rawArea.Editor.SetCaret(sel0, sel1)
	t.editErr = validate(text)
	return true
}

// unescapeInPlace decodes escaped JSON (a quoted JSON string, or log text with
// \" escapes) and shows the result as a tree.
func (t *Tool) unescapeInPlace(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.escapedView {
		// Transforms never switch between Tree and Raw: the user stays
		// where they are and sees the result there.
		t.setEscapedView(d, false)
		t.notify("Unescaped", ui.LevelSuccess)
		return
	}
	var src []byte
	if t.rawView && t.rawEscaped && d.EscapedSource() != nil {
		src = d.EscapedSource()
	} else {
		var ok bool
		if src, ok = t.sourceText(); !ok {
			return
		}
	}
	payload, _, was := normalizePaste(src)
	if !was {
		// Already valid JSON: never run the loose decoder over it, because
		// decoding \n inside a JSON string changes the document into
		// something that is no longer valid JSON.
		if validate(src) == nil {
			if d.EscapedSource() != nil {
				t.notify("Already unescaped · use Escape to turn it back into a string", ui.LevelInfo)
			} else {
				t.notify("Nothing to unescape · this is plain JSON", ui.LevelInfo)
			}
			return
		}
		// Not valid JSON; quotes or escapes can still be removed. Do it and
		// let the user finish the fix in Raw.
		if out, changed := unescapeLoose(src); changed && d.EscapedSource() == nil {
			orig := append([]byte(nil), src...)
			if err := t.replaceData(out, orig, nil, true); err != nil {
				t.notify("Unescape failed: "+err.Error(), ui.LevelError)
				return
			}
			verr := validate(out)
			if t.rawView {
				t.gotoError(gtx, verr)
			}
			if verr != nil {
				t.notify("Unescaped, but not valid JSON yet · "+errorSummary(out, verr)+" · Fix in Raw", ui.LevelWarning)
			} else {
				t.notify("Unescaped", ui.LevelSuccess)
			}
			return
		}
		if d.EscapedSource() != nil {
			t.notify("Already unescaped · use Escape to turn it back into a string", ui.LevelInfo)
		} else {
			t.notify("Nothing to unescape · this is plain JSON", ui.LevelInfo)
		}
		return
	}
	orig := append([]byte(nil), src...)
	if err := t.replaceData(payload, orig, nil, true); err != nil {
		t.notify("Unescape failed: "+err.Error(), ui.LevelError)
		return
	}
	t.notify(fmt.Sprintf("Unescaped · %s", formatBytes(len(payload))), ui.LevelSuccess)
}

// escapeInPlace shows the document as one JSON string literal (what logs and
// nested payloads expect) in Raw, ready to copy. The bytes stay JSON, so Tree,
// Pretty and Minify keep working and the output stays escaped.
func (t *Tool) escapeInPlace(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if t.rawView && t.rawEscaped {
		t.notify("This view is already the escaped source · Copy to use it", ui.LevelInfo)
		return
	}
	if d.escapedView {
		t.notify("Already escaped · Copy to use it, Unescape to turn it off", ui.LevelInfo)
		return
	}
	// Apply pending Raw edits first: Escape must never silently discard them.
	if !t.commitRaw() {
		return
	}
	d = t.Active()
	if err := d.Err(); err != nil {
		t.notify("Fix the JSON first · "+errorSummary(d.Data(), err), ui.LevelError)
		return
	}
	t.setEscapedView(d, true)
	if t.rawView {
		t.notify(fmt.Sprintf("Escaped · %s · Copy to use it · Tree, Pretty and Minify still work", formatBytes(t.rawArea.Editor.Len())), ui.LevelSuccess)
	} else {
		t.notify("Escaped · Copy gives the escaped string · Raw shows it", ui.LevelSuccess)
	}
}

// setEscapedView turns the escaped presentation on or off and reloads Raw.
func (t *Tool) setEscapedView(d *Document, on bool) {
	wasEditing := t.editing
	d.escapedView = on
	if on {
		d.escapeAt = len(d.history)
		// Escape is a presentation command: show the escaped string now.
		wasEditing = false
	}
	t.editing = wasEditing
	t.rawEscaped = false
	t.loadRawBuffer(d)
	t.rawArea.Editor.ReadOnly = !t.editing
	t.invalidate()
}

// escapeString encodes src as a JSON string without HTML escaping, so <, >
// and & stay readable.
func escapeString(src []byte) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(string(src)); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// formatJSON pretty-prints or minifies the document in place. The output is
// streamed into the new version file, so any size works.
func (t *Tool) formatJSON(pretty bool) {
	d := t.Active()
	if d == nil {
		return
	}
	src, ok := t.sourceText()
	if !ok {
		return
	}
	if err := validate(src); err != nil {
		t.notify("Invalid JSON · "+errorSummary(src, err), ui.LevelError)
		return
	}
	name := "Minified"
	if pretty {
		name = "Pretty-printed"
	}
	dirtyRaw := t.rawView && t.editDirty
	outLen := 0
	editing := t.editing
	err := t.replaceWith(func(w io.Writer) error {
		sw := newSameWriter(w, src)
		if err := formatTo(sw, src, pretty); err != nil {
			return err
		}
		outLen = sw.off
		if sw.equal() && !dirtyRaw {
			return errUnchanged
		}
		return nil
	}, nil, d.EscapedSource(), nil, true)
	if errors.Is(err, errUnchanged) {
		t.notify("Already "+strings.ToLower(name), ui.LevelInfo)
		return
	}
	if err != nil {
		t.notify(name+" failed: "+err.Error(), ui.LevelError)
		return
	}
	t.editing = editing
	t.rawArea.Editor.ReadOnly = !editing
	msg := fmt.Sprintf("%s · %s", name, formatBytes(outLen))
	if nd := t.Active(); nd != nil && nd.escapedView {
		name += " (still escaped)"
		msg = fmt.Sprintf("%s · %s", name, formatBytes(outLen))
	}
	if !pretty && len(src) > 0 {
		saved := 100 - outLen*100/len(src)
		if saved > 0 {
			msg += fmt.Sprintf(" (−%d%%)", saved)
		}
	}
	t.notify(msg, ui.LevelSuccess)
}

// undoTransform restores the previous version of the document.
func (t *Tool) undoTransform(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.escapedView && len(d.history) <= d.escapeAt {
		t.setEscapedView(d, false)
		t.notify("Undone · Escape", ui.LevelSuccess)
		return
	}
	if len(d.history) == 0 {
		t.notify("Nothing to undo", ui.LevelInfo)
		return
	}
	if err := t.stepVersion(d, true); err != nil {
		t.notify("Undo failed: "+err.Error(), ui.LevelError)
		return
	}
	if nd := t.Active(); nd != nil && len(nd.history) == 0 && nd.libraryPath == "" && nd.diskPath == "" {
		nd.modified = false
	}
	t.notify("Undone", ui.LevelSuccess)
}

// redoTransform restores a version that Undo moved to the future stack.
func (t *Tool) redoTransform(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if len(d.future) == 0 {
		t.notify("Nothing to redo", ui.LevelInfo)
		return
	}
	if err := t.stepVersion(d, false); err != nil {
		t.notify("Redo failed: "+err.Error(), ui.LevelError)
		return
	}
	t.notify("Redone", ui.LevelSuccess)
}

// stepVersion moves one version back (undo) or forward (redo). The version
// shown now becomes a version file on the other stack; the target version
// file becomes the document. Nothing is copied into memory.
func (t *Tool) stepVersion(d *Document, undo bool) error {
	from, to := d.history, d.future
	if !undo {
		from, to = d.future, d.history
	}
	target := from[len(from)-1]
	cur, err := takeSnapshot(d)
	if err != nil {
		return err
	}
	rest := retainAll(from[:len(from)-1])
	other := append(retainAll(to), cur)
	if len(other) > historyLimit {
		releaseAll(other[:len(other)-historyLimit])
		other = other[len(other)-historyLimit:]
	}
	hist, future := rest, other
	if !undo {
		hist, future = other, rest
	}
	// Keep folds open across the step: offsets outside the changed span
	// map straight across.
	remapFor := func(nb []byte) func(int) (int, bool) { return diffRemap(d.Data(), nb) }
	if err := t.installVersion(d, target.path, target.retain(), nil, remapFor, hist, future, nil); err != nil {
		target.release()
		cur.release()
		releaseAll(rest)
		releaseAll(other[:len(other)-1])
		return err
	}
	return nil
}

// applyValueEdit replaces the selected value in Tree mode. Strings are edited
// as plain text and re-encoded; other values must be valid JSON.
func (t *Tool) applyValueEdit(gtx layout.Context) {
	d := t.Active()
	row, ok := t.selectedRow()
	if d == nil || !ok || row.Kind != rowNode {
		return
	}
	n := row.Node
	if !n.Kind.container() && n.End-n.Start > valueEditLimit {
		// The field was left empty because the value is too long to load;
		// applying it would replace the value with "".
		t.valueErr = "This value is too long to edit here · use Raw"
		return
	}
	in := t.valueEd.Text()
	var lit []byte
	if n.Kind == String {
		out, err := escapeString([]byte(in))
		if err != nil {
			t.valueErr = err.Error()
			return
		}
		lit = out
	} else {
		lit = []byte(strings.TrimSpace(in))
		if err := validate(lit); err != nil {
			t.valueErr = "Not a JSON value · use quotes for text"
			return
		}
	}
	data := d.Data()
	if n.Start < 0 || n.End > len(data) || n.End < n.Start {
		return
	}
	if bytes.Equal(data[n.Start:n.End], lit) {
		t.valueErr = ""
		t.notify("No change", ui.LevelInfo)
		return
	}
	edit := spliceEdit{start: n.Start, end: n.End, ins: lit}
	delta := len(lit) - (n.End - n.Start)
	start, end := n.Start, n.End
	remap := func(k int) (int, bool) {
		switch {
		case k < start:
			return k, true
		case k >= end:
			return k + delta, true
		}
		return 0, false
	}
	label := t.rowKey(d, row)
	if err := t.replaceWith(edit.writeTo(data), nil, nil, remap, true); err != nil {
		t.valueErr = err.Error()
		return
	}
	t.valueErr = ""
	t.valueFor = -1
	t.valueDoc = nil
	if i := t.rowIndex(start); i >= 0 {
		t.selRow = i
	}
	gtx.Execute(key.FocusCmd{})
	if label == "" {
		label = "value"
	}
	t.notify("Updated "+label, ui.LevelSuccess)
}

// editInRaw opens Raw editing with the selected node's text selected, the
// bridge from Tree to text editing for objects and arrays.
func (t *Tool) editInRaw(gtx layout.Context) {
	d := t.Active()
	row, ok := t.selectedRow()
	if d == nil {
		return
	}
	t.enterEdit(gtx)
	if !t.editing || !ok || row.Kind != rowNode || t.rawEscaped {
		return
	}
	data := d.Data()
	n := row.Node
	if n.Start < 0 || n.End > len(data) || n.End < n.Start || t.editDirty {
		return
	}
	s := utf8.RuneCount(data[:n.Start])
	e := s + utf8.RuneCount(data[n.Start:n.End])
	t.rawArea.Editor.SetCaret(e, s)
}

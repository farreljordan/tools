package json

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/tool"
)

func pastedTool(t *testing.T, raw string) (*Tool, *fakeHost) {
	t.Helper()
	tl := New()
	h := &fakeHost{}
	tl.host = h
	d, err := openPasted(1, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	tl.addDocument(d)
	t.Cleanup(tl.closeAll)
	return tl, h
}

func lastNote(h *fakeHost) string {
	if len(h.notes) == 0 {
		return ""
	}
	return h.notes[len(h.notes)-1]
}

func TestEscapeIsAViewThatKeepsJSON(t *testing.T) {
	const src = `{"a":"<b>","n":[1,2]}`
	tl, h := pastedTool(t, src)
	gtx := layout.Context{}
	tl.escapeInPlace(gtx)
	d := tl.Active()
	if string(d.Data()) != src || !d.escapedView {
		t.Fatalf("escape must keep the JSON bytes and turn the view on: %s %v", d.Data(), d.escapedView)
	}
	if got := tl.rawArea.Editor.Text(); got != `"{\"a\":\"<b>\",\"n\":[1,2]}"` {
		t.Fatalf("Raw shows %s", got)
	}
	if tl.rawView {
		t.Fatal("escape from Tree switched to Raw; transforms must keep the view")
	}
	if !strings.HasPrefix(lastNote(h), "Escaped") {
		t.Fatalf("note = %q", lastNote(h))
	}
	// Pretty keeps the escaped view and formats the JSON inside it.
	tl.formatJSON(true)
	tl.closeRetired()
	if d := tl.Active(); !d.escapedView || !strings.Contains(string(d.Data()), "\n  ") {
		t.Fatalf("pretty while escaped: view=%v data=%s", d.escapedView, d.Data())
	}
	// Raw is refreshed when it is opened (it is not kept loaded in Tree).
	tl.setRawView(gtx, true)
	if got := tl.rawArea.Editor.Text(); !strings.HasPrefix(got, `"{\n  \"a\"`) {
		t.Fatalf("Raw after pretty = %s", got)
	}
	tl.setRawView(gtx, false)
	// Undo the pretty, then undo the escape itself.
	tl.undoTransform(gtx)
	tl.closeRetired()
	if d := tl.Active(); string(d.Data()) != src || !d.escapedView {
		t.Fatalf("undo pretty: %s %v", d.Data(), d.escapedView)
	}
	tl.undoTransform(gtx)
	if tl.Active().escapedView {
		t.Fatal("second undo should turn the escaped view off")
	}
	// Unescape turns the view off and shows the tree.
	tl.escapeInPlace(gtx)
	tl.unescapeInPlace(gtx)
	if tl.Active().escapedView || tl.rawView {
		t.Fatal("unescape should turn the view off and show the tree")
	}
}

func TestSearchJumpKeepsSiblings(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":{"x":{"deep":"needle"}},"c":{"d":1},"e":[1,2]}`)
	d := tl.Active()
	var hits []tool.Hit
	searchDocument(tl, context.Background(), d, "needle", new([]byte), new([]byte), func(h tool.Hit) bool {
		hits = append(hits, h)
		return true
	}, func(start int, segs []PathSeg, title string) tool.Hit { return tl.hit(d, start, segs, title) })
	if len(hits) != 1 {
		t.Fatalf("hits = %d", len(hits))
	}
	hits[0].Action(&fakeHost{})
	tl.rebuild()
	var keys []string
	for _, r := range tl.rows {
		if r.Hidden {
			t.Fatal("jump hid sibling branches")
		}
		if r.Kind == rowNode {
			keys = append(keys, tl.rowKey(d, r))
		}
	}
	got := strings.Join(keys, ",")
	for _, want := range []string{"a", "x", "deep", "c", "e"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rows %s lack %s", got, want)
		}
	}
}

func TestUnescapePlainJSONExplains(t *testing.T) {
	tl, h := pastedTool(t, `{"a":1}`)
	tl.unescapeInPlace(layout.Context{})
	if !strings.Contains(lastNote(h), "Nothing to unescape") {
		t.Fatalf("note = %q", lastNote(h))
	}
}

func TestPrettyMinify(t *testing.T) {
	tl, h := pastedTool(t, `{"a":1,"b":[true,null]}`)
	tl.formatJSON(true)
	if got := string(tl.Active().Data()); !strings.Contains(got, "\n  \"a\": 1") {
		t.Fatalf("pretty = %q", got)
	}
	tl.closeRetired()
	tl.formatJSON(false)
	if got := string(tl.Active().Data()); got != `{"a":1,"b":[true,null]}` {
		t.Fatalf("minify = %q", got)
	}
	if !strings.HasPrefix(lastNote(h), "Minified") {
		t.Fatalf("note = %q", lastNote(h))
	}
	tl.formatJSON(false)
	if !strings.Contains(lastNote(h), "Already minified") {
		t.Fatalf("note = %q", lastNote(h))
	}
}

func TestCommitRawKeepsInvalidText(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1}`)
	d := tl.Active()
	tl.rawView, tl.editing = true, true
	tl.loadRawBuffer(d)
	tl.rawArea.Editor.SetText(`{"a":1,,}`)
	tl.editDirty = true
	if !tl.commitRaw() {
		t.Fatal("invalid text must still be applied so it can be saved")
	}
	if got := string(tl.Active().Data()); got != `{"a":1,,}` {
		t.Fatalf("data = %q", got)
	}
	if tl.Active().Err() == nil || tl.editErr == nil {
		t.Fatal("document must stay marked invalid")
	}
	tl.rawArea.Editor.SetText(`{"a":2}`)
	tl.editDirty = true
	if !tl.commitRaw() || string(tl.Active().Data()) != `{"a":2}` || tl.Active().Err() != nil {
		t.Fatalf("valid edit not applied: %q", tl.Active().Data())
	}
}

func TestUnescapeLoose(t *testing.T) {
	cases := []struct{ in, want string }{
		{`'{\n  "a": 1\n}'`, "{\n  \"a\": 1\n}"},
		{`'{"a":"x\ny"}'`, `{"a":"x\ny"}`},
		{"`{\\\"a\\\":1}`", `{"a":1}`},
		{`{\"a\":\"\u00e9\ud83d\ude00\"}`, `{"a":"é😀"}`},
		{`"{\"a\":1}"`, `{"a":1}`},
	}
	for _, c := range cases {
		got, _, was := normalizePaste([]byte(c.in))
		if !was || string(got) != c.want {
			t.Errorf("normalizePaste(%s) = %q, %v; want %q", c.in, got, was, c.want)
		}
	}
	// Plain valid JSON is never touched.
	if got, _, was := normalizePaste([]byte(`{"a":"x\ny"}`)); was || string(got) != `{"a":"x\ny"}` {
		t.Errorf("valid JSON changed: %q %v", got, was)
	}
}

func TestUnescapeButtonOnBrokenText(t *testing.T) {
	tl, h := pastedTool(t, `'{\n  "a": 1,\n}'`)
	gtx := layout.Context{}
	tl.unescapeInPlace(gtx)
	if got := string(tl.Active().Data()); got != "{\n  \"a\": 1,\n}" {
		t.Fatalf("data = %q", got)
	}
	if !strings.Contains(lastNote(h), "not valid JSON yet") {
		t.Fatalf("note = %q", lastNote(h))
	}
}

func TestValueEditKeepsExpansion(t *testing.T) {
	tl, _ := pastedTool(t, `{"name":"x","deep":{"k":"v"},"z":3}`)
	tl.rebuild()
	// Expand "deep", then edit "name" (before it) to a longer value.
	deep := tl.rows[tl.findRow("deep")].Node
	tl.toggle(deep)
	tl.selRow = tl.findRow("name")
	tl.valueEd.SetText(`hello "world"`)
	tl.applyValueEdit(layout.Context{})
	got := string(tl.Active().Data())
	if got != `{"name":"hello \"world\"","deep":{"k":"v"},"z":3}` {
		t.Fatalf("data = %s", got)
	}
	tl.dirty = true
	tl.rebuild()
	if i := tl.findRow("deep"); i < 0 || !tl.rows[i].Expanded {
		t.Fatal("expanded container after the edit should stay expanded")
	}
	// Numbers must be valid JSON.
	tl.selRow = tl.findRow("z")
	tl.valueFor = -1
	tl.valueEd.SetText("not a number")
	tl.applyValueEdit(layout.Context{})
	if tl.valueErr == "" {
		t.Fatal("expected a value error")
	}
}

// findRow returns the row index of a key in the current tree.
func (t *Tool) findRow(key string) int {
	d := t.Active()
	for i, r := range t.rows {
		if r.Kind == rowNode && t.rowKey(d, r) == key {
			return i
		}
	}
	return -1
}

func TestSaveAsNameAndRename(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	tl, _ := pastedTool(t, `{"a":1}`)
	if err := tl.saveActiveAs("Root", "my booking"); err != nil {
		t.Fatal(err)
	}
	tl.closeRetired()
	d := tl.Active()
	want := filepath.Join(cfg, "library", "my-booking.json")
	if d.libraryPath != want || d.Label() != "my-booking" || d.modified {
		t.Fatalf("saved doc path=%q label=%q modified=%v", d.libraryPath, d.Label(), d.modified)
	}
	tl.renameEditor.SetText("renamed")
	tl.tryRename(layout.Context{})
	if _, err := os.Stat(filepath.Join(cfg, "library", "renamed.json")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if tl.Active().Label() != "renamed" {
		t.Fatalf("label = %q", tl.Active().Label())
	}
}

func TestDeleteNeverTouchesDiskFiles(t *testing.T) {
	p := tempJSON(t, `{"a":1}`)
	tl := New()
	tl.host = &fakeHost{}
	if err := tl.OpenFile(p); err != nil {
		t.Fatal(err)
	}
	defer tl.closeAll()
	tl.startDelete(layout.Context{})
	if tl.deleteConfirm {
		t.Fatal("delete must not be offered for a file opened from disk")
	}
	tl.confirmDelete(layout.Context{})
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("disk file removed: %v", err)
	}
}

func TestSearchSelectsOnlyTheMatchInRaw(t *testing.T) {
	src := `{"serviceName":"payment-gateway","port":8080}`
	tl, _ := pastedTool(t, src)
	d := tl.Active()
	tl.rawView = true
	tl.loadRawBuffer(d)
	for _, tc := range []struct{ q, want string }{
		{"gateway", "gateway"}, // inside a string value
		{"name", "Name"},       // inside a key, not the value
		{"808", "808"},         // inside a number
	} {
		var hits []tool.Hit
		searchDocument(tl, context.Background(), d, tc.q, new([]byte), new([]byte), func(h tool.Hit) bool {
			hits = append(hits, h)
			return true
		}, func(start int, segs []PathSeg, title string) tool.Hit { return tl.hit(d, start, segs, title) })
		if len(hits) != 1 {
			t.Fatalf("%s: hits = %d", tc.q, len(hits))
		}
		hits[0].Action(&fakeHost{})
		if got := tl.rawArea.Editor.SelectedText(); got != tc.want {
			t.Fatalf("%s: Raw selects %q, want %q", tc.q, got, tc.want)
		}
		if tl.hlQuery != tc.q {
			t.Fatalf("%s: tree query = %q", tc.q, tl.hlQuery)
		}
	}
}

func TestExpandAndCollapseAll(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":{"b":{"c":[1,{"d":2}]}},"e":{"f":3}}`)
	tl.collapseAll()
	if n := len(tl.rows); n != 4 { // { a e }
		t.Fatalf("collapsed rows = %d", n)
	}
	if _, all := tl.expandAll(); !all {
		t.Fatal("small document not fully expanded")
	}
	var keys []string
	for _, r := range tl.rows {
		if r.Kind == rowNode {
			keys = append(keys, tl.rowKey(tl.Active(), r))
		}
	}
	if got := strings.Join(keys, ","); !strings.Contains(got, "d") || !strings.Contains(got, "f") {
		t.Fatalf("expanded rows = %s", got)
	}
	tl.collapseAll()
	if n := len(tl.rows); n != 4 {
		t.Fatalf("collapsed again rows = %d", n)
	}
}

func TestUnescapeTwiceKeepsValidJSON(t *testing.T) {
	// Valid JSON with an escaped newline in a string. Loose unescaping this
	// used to turn \n into a literal newline and corrupt the document.
	tl, _ := pastedTool(t, `{"message":"line1\nline2"}`)
	gtx := layout.Context{}
	tl.unescapeInPlace(gtx)
	tl.unescapeInPlace(gtx)
	tl.closeRetired()
	d := tl.Active()
	if err := d.Err(); err != nil {
		t.Fatalf("unescape twice made JSON invalid: %v data=%q", err, d.Data())
	}
	if string(d.Data()) != `{"message":"line1\nline2"}` {
		t.Fatalf("document changed: %q", d.Data())
	}
}

func TestRedoTreeValueEdit(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1}`)
	gtx := layout.Context{}
	d := tl.Active()
	kids, _, err := d.EnsureChildren(d.Root(), 10)
	if err != nil || len(kids) == 0 {
		t.Fatalf("children: %v %d", err, len(kids))
	}
	tl.dirty = true
	tl.rebuild()
	tl.selRow = tl.rowIndex(kids[0].Start)
	tl.valueEd.SetText("2")
	tl.applyValueEdit(gtx)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != `{"a":2}` {
		t.Fatalf("edit: %s", got)
	}
	tl.undoTransform(gtx)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != `{"a":1}` {
		t.Fatalf("undo: %s", got)
	}
	tl.redoTransform(gtx)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != `{"a":2}` {
		t.Fatalf("redo: %s", got)
	}
}

func TestInspectorValueRefreshesAfterUndo(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1}`)
	gtx := layout.Context{}
	d := tl.Active()
	kids, _, _ := d.EnsureChildren(d.Root(), 10)
	tl.dirty = true
	tl.rebuild()
	tl.selRow = tl.rowIndex(kids[0].Start)
	tl.valueEd.SetText("2")
	tl.applyValueEdit(gtx)
	tl.closeRetired()
	row, ok := tl.selectedRow()
	if !ok {
		t.Fatal("no selected row")
	}
	tl.syncValueEditor(tl.Active(), row)
	if got := tl.valueEd.Text(); got != "2" {
		t.Fatalf("before undo value editor = %q", got)
	}
	tl.undoTransform(gtx)
	tl.closeRetired()
	row, ok = tl.selectedRow()
	if !ok {
		t.Fatal("no selected row after undo")
	}
	tl.syncValueEditor(tl.Active(), row)
	if got := tl.valueEd.Text(); got != "1" {
		t.Fatalf("after undo value editor = %q, tree has %s", got, tl.Active().Data())
	}
}

func TestEscapeViewSurvivesRawEditing(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":"x"}`)
	gtx := layout.Context{}
	tl.escapeInPlace(gtx)
	if !tl.Active().escapedView {
		t.Fatal("escape view did not turn on")
	}
	tl.setEditing(gtx, true)
	if !tl.Active().escapedView {
		t.Fatal("entering Raw editing turned the escaped view off")
	}
	if !tl.editing {
		t.Fatal("Raw is not editable")
	}
	tl.setEditing(gtx, false)
	if !tl.Active().escapedView {
		t.Fatal("leaving Raw editing turned the escaped view off")
	}
	if got := tl.rawArea.Editor.Text(); !strings.HasPrefix(got, `"{\"a\":\"x\"}"`) {
		t.Fatalf("Raw did not return to the escaped view: %s", got)
	}
}

func TestHighlightStateUpdatesAndClears(t *testing.T) {
	tl, _ := pastedTool(t, `{"name":"Ada"}`)
	tl.rawView = true
	tl.loadRawBuffer(tl.Active())
	tl.findEditor.SetText("Ada")
	tl.startFind(layout.Context{})
	if got := tl.rawArea.Editor.SelectedText(); got != "Ada" {
		t.Fatalf("Raw search selected %q", got)
	}
	if tl.matchSel == [2]int{} {
		t.Fatal("Raw search did not record the match span")
	}
	// A query with no match must clear the span immediately; otherwise the
	// old word keeps its match colour while the user is still typing.
	tl.findEditor.SetText("zzz")
	tl.startFind(layout.Context{})
	if tl.matchSel != [2]int{} {
		t.Fatalf("stale match span after no-match query: %v", tl.matchSel)
	}
	tl.findEditor.SetText("")
	tl.startFind(layout.Context{})
	if tl.matchSel != [2]int{} {
		t.Fatalf("stale match span after clearing the query: %v", tl.matchSel)
	}
	tl.hlQuery = "ada"
	tl.matchSel = [2]int{1, 4}
	if err := tl.replaceData([]byte(`{"name":"Grace"}`), nil, nil, true); err != nil {
		t.Fatal(err)
	}
	tl.closeRetired()
	if tl.hlQuery != "" || tl.matchSel != [2]int{} {
		t.Fatalf("stale highlight after edit: query=%q match=%v", tl.hlQuery, tl.matchSel)
	}
}

func TestDiffUsesSharedLinesAndCaches(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1,"b":2,"c":3}`)
	d := tl.Active()
	// Two changed lines plus an added line, in pretty-printed form. Assigning
	// the slices directly keeps the test independent of the Raw editor.
	base, err := writeSnapshot([]byte("{\n  \"a\": 1,\n  \"b\": 2\n}"))
	if err != nil {
		t.Fatal(err)
	}
	d.base = &lazyMap{snap: base}
	d.data = []byte("{\n  \"a\": 10,\n  \"b\": 2,\n  \"c\": 3\n}")
	d.Touch()
	lines := tl.computeDiff()
	if len(lines) < 4 {
		t.Fatalf("diff has %d lines, want a multi-line diff: %+v", len(lines), lines)
	}
	var del, ins bool
	for _, l := range lines {
		if l.Kind == textdiff.Delete && len(l.Del) > 0 {
			del = true
		}
		if l.Kind == textdiff.Insert && len(l.Ins) > 0 {
			ins = true
		}
	}
	if !del || !ins {
		t.Fatalf("diff has no per-character segments: %+v", lines)
	}
	again := tl.computeDiff()
	if len(again) == 0 || &again[0] != &lines[0] {
		t.Fatal("unchanged diff was recomputed instead of using the cache")
	}
}

// TestDiffCacheSurvivesDocumentReplace guards the Windows crash where the
// diff cache held slices into a retired mmap and bytes.Equal touched unmapped
// memory after an edit replaced the document.
func TestDiffCacheSurvivesDocumentReplace(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1}`)
	tl.computeDiff() // populate the cache from the first document
	if err := tl.replaceData([]byte("{\n  \"a\": 2\n}"), nil, nil, true); err != nil {
		t.Fatal(err)
	}
	tl.closeRetired() // unmap the old document
	lines := tl.computeDiff()
	var found bool
	for _, l := range lines {
		if strings.Contains(l.Text, "2") {
			found = true
		}
	}
	if !found {
		t.Fatalf("diff after replace = %+v", lines)
	}
}

func TestDiffAgainstBase(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":1}`)
	d := tl.Active()
	if got := string(d.Base()); got != `{"a":1}` {
		t.Fatalf("base before edit = %q", got)
	}
	kids, _, _ := d.EnsureChildren(d.Root(), 10)
	tl.dirty = true
	tl.rebuild()
	tl.selRow = tl.rowIndex(kids[0].Start)
	tl.valueEd.SetText("2")
	tl.applyValueEdit(layout.Context{})
	tl.closeRetired()
	d = tl.Active()
	if got := string(d.Base()); got != `{"a":1}` {
		t.Fatalf("base after edit = %q", got)
	}
	if got := string(d.Data()); got != `{"a":2}` {
		t.Fatalf("current after edit = %q", got)
	}
	// Escaped mode diffs the exact Copy output.
	tl.diffEscaped = true
	a, b := tl.diffBeforeAfter(d)
	if string(a) != `"{\"a\":1}"` || string(b) != `"{\"a\":2}"` {
		t.Fatalf("escaped diff sides: %q vs %q", a, b)
	}
	lines := tl.computeDiff()
	var added, removed int
	for _, l := range lines {
		if l.Kind == textdiff.Insert {
			added++
		}
		if l.Kind == textdiff.Delete {
			removed++
		}
	}
	if added != 1 || removed != 1 {
		t.Fatalf("escaped diff +%d -%d, want +1 -1", added, removed)
	}
	// Raw mode follows the document exactly, not a pretty-printed copy.
	tl.diffEscaped = false
	ja, jb := tl.diffBeforeAfter(d)
	if string(ja) != `{"a":1}` || string(jb) != `{"a":2}` {
		t.Fatalf("raw diff sides: %q vs %q", ja, jb)
	}
}

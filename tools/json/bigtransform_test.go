package json

import (
	"bytes"
	"strings"
	"testing"

	"gioui.org/layout"
)

// Transforms, tree edits and Replace/Redact work on documents over the old
// 32MB limit, and each one is a single Undo step.
func TestTransformsOnLargeDocument(t *testing.T) {
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	src := bigDoc(900_000)
	if len(src) <= 32<<20 {
		t.Fatalf("document is only %d bytes", len(src))
	}
	tl := New()
	h := &fakeHost{}
	tl.host = h
	defer tl.closeAll()
	d, err := openDocument(1, tempJSON(t, src))
	if err != nil {
		t.Fatal(err)
	}
	tl.addDocument(d)

	tl.formatJSON(false)
	tl.closeRetired()
	if got := tl.Active().Data(); bytes.Contains(got, []byte("\n")) || !bytes.HasPrefix(got, []byte(`[{"id":0,`)) {
		t.Fatalf("minify did not run: %q…", got[:40])
	}

	// Tree value edit on the first item's id.
	tl.rebuild()
	first := childOf(t, tl.Active(), tl.Active().Root(), 0)
	id := childOf(t, tl.Active(), first, 0)
	e, err := editValue(tl.Active().Data(), id, []byte(`"edited"`))
	if err != nil {
		t.Fatal(err)
	}
	if !tl.applyTreeEdit(e, nil, "Edited") {
		t.Fatalf("tree edit refused: %s", lastNote(h))
	}
	tl.closeRetired()
	if !bytes.HasPrefix(tl.Active().Data(), []byte(`[{"id":"edited",`)) {
		t.Fatal("tree edit not applied")
	}

	// Redact every name.
	res, err := rewrite(tl.Active().Data(), rewriteOpts{Mode: rewriteRedact, Keys: []string{"name"}})
	if err != nil || res.Count != 900_000 {
		t.Fatalf("redact: %v count=%d", err, res.Count)
	}
	if err := tl.replaceWith(res.writeTo, nil, nil, res.remap(), true); err != nil {
		t.Fatal(err)
	}
	tl.closeRetired()
	if strings.Contains(string(tl.Active().Data()[:200]), "item number") {
		t.Fatal("redact not applied")
	}
	if n := len(tl.Active().history); n != 3 {
		t.Fatalf("history has %d steps, want 3", n)
	}
	for i := 0; i < 3; i++ {
		tl.undoAction(layout.Context{}, false)
		tl.closeRetired()
	}
	if string(tl.Active().Data()) != src {
		t.Fatal("undo did not restore the original")
	}
}

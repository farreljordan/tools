package json

import (
	"strings"
	"testing"
	"time"
)

// Raw undo steps hold only the changed text, so a large buffer keeps every
// step, and undo/redo restore the exact text.
func TestRawUndoStoresChangesOnly(t *testing.T) {
	big := strings.Repeat(`{"k": "vvvvvvvvvvvvvvvv"},`+"\n", 200_000) // ~5MB
	src := "[" + big + "1]"
	tl, _ := pastedTool(t, src)
	tl.rawView, tl.editing = true, true
	tl.loadRawBuffer(tl.Active())

	steps := []string{
		strings.Replace(src, `"k"`, `"K"`, 1),
		strings.Replace(strings.Replace(src, `"k"`, `"K"`, 1), "1]", "2]", 1),
		"[" + `{"new": true},` + strings.Replace(strings.Replace(src, `"k"`, `"K"`, 1), "1]", "2]", 1)[1:],
	}
	for _, s := range steps {
		tl.rawArea.Editor.SetText(s)
		tl.lastSnapAt = time.Time{} // a pause: a new undo step
		tl.rawEdited()
	}
	if len(tl.undoStack) != 3 {
		t.Fatalf("undo steps = %d, want 3", len(tl.undoStack))
	}
	for _, e := range tl.undoStack {
		if e.size() > 64 {
			t.Fatalf("an undo step stores %d bytes; it should hold only the change", e.size())
		}
	}
	for i := len(steps) - 2; i >= -1; i-- {
		tl.undo()
		want := src
		if i >= 0 {
			want = steps[i]
		}
		if tl.rawArea.Editor.Text() != want {
			t.Fatalf("undo to step %d restored the wrong text", i)
		}
	}
	for i := range steps {
		tl.redo()
		if tl.rawArea.Editor.Text() != steps[i] {
			t.Fatalf("redo %d restored the wrong text", i)
		}
	}
}

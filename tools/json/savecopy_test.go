package json

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"
)

// A file opened from disk can be saved to the Library. From then on the tab
// edits the Library copy: later edits and saves never touch the original.
func TestOpenedFileSavedToLibraryLeavesOriginal(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("TOOLS_CONFIG_DIR", cfg)

	src := filepath.Join(t.TempDir(), "orders.json")
	const original = `{"id":1,"items":[1,2]}`
	if err := os.WriteFile(src, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	tl := New()
	h := &fakeHost{}
	tl.host = h
	defer tl.closeAll()
	if err := tl.OpenFile(src); err != nil {
		t.Fatal(err)
	}
	if tl.Active().diskPath != src {
		t.Fatalf("diskPath = %q", tl.Active().diskPath)
	}

	tl.formatJSON(true) // an edit before saving to the Library
	if err := tl.saveActiveAs("Default", "orders-copy"); err != nil {
		t.Fatal(err)
	}
	d := tl.Active()
	if d.diskPath != "" || d.libraryPath == "" || !strings.HasSuffix(d.libraryPath, "orders-copy.json") {
		t.Fatalf("after save to Library: disk=%q lib=%q", d.diskPath, d.libraryPath)
	}

	tl.formatJSON(false) // a later edit, then a plain Save
	tl.saveAction(layout.Context{})
	if b, _ := os.ReadFile(src); string(b) != original {
		t.Fatalf("original file changed: %q", b)
	}
	if b, _ := os.ReadFile(d.libraryPath); string(b) != `{"id":1,"items":[1,2]}` {
		t.Fatalf("library copy = %q, want the minified edit", b)
	}
}

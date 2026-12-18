package json

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"
)

func bigDoc(n int) string {
	var b strings.Builder
	b.WriteString("[\n")
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, `  {"id": %d, "name": "item number %d"}`, i, i)
	}
	b.WriteString("\n]")
	return b.String()
}

// Undo keeps every step of a document of any size (the old limit dropped
// the whole history for documents over 8MB), restores the exact bytes, and
// leaves no version files behind once the tab is closed.
func TestUndoLargeDocumentAndCleanup(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	src := bigDoc(250_000)
	if len(src) < 10<<20 {
		t.Fatalf("document is only %d bytes", len(src))
	}
	tl := New()
	h := &fakeHost{}
	tl.host = h
	d, err := openPasted(1, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	tl.addDocument(d)

	tl.formatJSON(false) // minify
	minified := append([]byte(nil), tl.Active().Data()...)
	tl.formatJSON(true) // pretty
	tl.formatJSON(false)
	tl.closeRetired()
	if n := len(tl.Active().history); n != 3 {
		t.Fatalf("history has %d steps, want 3", n)
	}

	for i := 0; i < 3; i++ {
		tl.undoAction(layout.Context{}, false)
		tl.closeRetired()
	}
	if got := tl.Active().Data(); string(got) != src {
		t.Fatalf("three undos did not restore the original (%d vs %d bytes)", len(got), len(src))
	}
	tl.undoAction(layout.Context{}, true) // redo
	tl.closeRetired()
	if !bytes.Equal(tl.Active().Data(), minified) {
		t.Fatal("redo did not restore the minified version")
	}
	if b := tl.Active().Base(); string(b) != src {
		t.Fatal("Diff base is not the original document")
	}

	files := func() []string {
		var out []string
		filepath.WalkDir(filepath.Join(cfg, "paste"), func(p string, e os.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				out = append(out, filepath.Base(p))
			}
			return nil
		})
		return out
	}
	if n := len(files()); n < 4 {
		t.Fatalf("want the current version plus 3 others on disk, found %d", n)
	}
	tl.closeAll()
	if left := files(); len(left) != 0 {
		t.Fatalf("files left after closing: %v", left)
	}
}

func TestTrimHistoryKeepsNewest(t *testing.T) {
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	var h []*snapshot
	for i := 0; i < historyLimit+7; i++ {
		s, err := writeSnapshot([]byte(fmt.Sprint(i)))
		if err != nil {
			t.Fatal(err)
		}
		h = append(h, s)
	}
	first := h[0].path
	h = trimHistory(h)
	if len(h) != historyLimit {
		t.Fatalf("kept %d steps, want %d", len(h), historyLimit)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("trimmed version file still on disk")
	}
	if b, _ := os.ReadFile(h[len(h)-1].path); string(b) != fmt.Sprint(historyLimit+6) {
		t.Fatalf("newest step lost: %q", b)
	}
	releaseAll(h)
}

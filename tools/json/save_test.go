package json

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSavePastedToLibrary(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	tl := New()
	defer tl.closeAll()
	d, err := openPasted(1, []byte(`{"z":1,"a":{"y":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	tl.addDocument(d)
	if err := tl.saveActive("Root"); err != nil {
		t.Fatal(err)
	}
	nd := tl.Active()
	if nd.Err() != nil {
		t.Fatalf("saved doc is invalid: %v data=%q", nd.Err(), nd.Data())
	}
	if nd.tempPath != "" {
		t.Fatalf("root save should clear the temp path: %q", nd.tempPath)
	}
	if nd.libraryPath == "" || nd.Path != nd.libraryPath {
		t.Fatalf("root save did not update paths: path=%q lib=%q", nd.Path, nd.libraryPath)
	}
}

func TestSaveEditedPastedDocThenLibrary(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	tl := New()
	defer tl.closeAll()
	d, err := openPasted(1, []byte(`{"z":1}`))
	if err != nil {
		t.Fatal(err)
	}
	tl.addDocument(d)
	tl.rawView = true
	tl.editing = true
	tl.rawDocID = d.ID
	tl.rawArea.Editor.SetText(`{"z":1,"a":{"y":2}}`)
	tl.editDirty = true
	if !tl.commitRaw() {
		t.Fatal("commitRaw rejected valid JSON")
	}
	if e := tl.Active().Err(); e != nil {
		t.Fatalf("after commitRaw: %v data=%q path=%q", e, tl.Active().Data(), tl.Active().Path)
	}
	if err := tl.saveActive("Root"); err != nil {
		t.Fatal(err)
	}
	if e := tl.Active().Err(); e != nil {
		t.Fatalf("after saveActive: %v data=%q path=%q", e, tl.Active().Data(), tl.Active().Path)
	}
	tl.dirty = true
	tl.rebuild()
	if len(tl.rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(tl.rows))
	}
}

func TestWriteAtomicKeepsModeAndSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions and symlinks differ on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(link, []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink replaced: %v %v", st.Mode(), err)
	}
	b, _ := os.ReadFile(target)
	if string(b) != `{"a":1}` {
		t.Fatalf("target = %s", b)
	}
	if st, _ := os.Stat(target); st.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}
}

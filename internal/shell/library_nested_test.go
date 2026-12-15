package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

// TestLibraryNestedFoldersFlow creates a folder inside a folder from the
// Library dialog and checks it shows indented under its parent.
func TestLibraryNestedFoldersFlow(t *testing.T) {
	runtime.LockOSThread()
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lib := filepath.Join(cfg, "library", "clients", "agoda")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "map.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "library-nested")
	d.clip = `{"x":1}`
	d.click("Paste from clipboard")
	d.key("L", key.ModShortcut)
	d.click("clients")
	d.click("clients/agoda")
	d.key("N", 0)
	d.typeText("v2")
	d.key(key.NameReturn, 0)
	if st, err := os.Stat(filepath.Join(lib, "v2")); err != nil || !st.IsDir() {
		t.Fatalf("nested folder not created: %v", err)
	}
	if !d.hasLabel("clients/agoda/v2") || !d.hasLabel("map.json") {
		t.Fatalf("nested rows missing: %s", d.labels())
	}
	d.shot("01-nested")
}

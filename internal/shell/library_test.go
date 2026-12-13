package shell

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/farreljordan/tools/internal/theme"
)

// TestLibraryFolderClicks guards the reentrant row mutation: a group click
// must not change libRows while the List is still iterating.
func TestLibraryFolderClicks(t *testing.T) {
	runtime.LockOSThread()
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	lib := filepath.Join(cfg, "library")
	if err := os.MkdirAll(filepath.Join(lib, "Work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "demo.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "library")
	d.click("Open Library")
	if !d.hasLabel("demo") {
		t.Fatalf("library did not show demo: %s", d.labels())
	}
	// Collapse Default. This used to mutate libRows inside List.
	d.clickTop("Default")
	if _, ok := d.find("Expand", 400); !ok {
		t.Fatalf("Default did not collapse: %s", d.labels())
	}
	// Expand again.
	d.clickTop("Default")
	if _, ok := d.find("Collapse", 400); !ok {
		t.Fatalf("Default did not expand: %s", d.labels())
	}
	// Work is an empty folder: expanding must show its empty state, not crash.
	d.clickTop("Work")
	if _, ok := d.find("Empty folder", 400); !ok {
		t.Fatalf("empty folder state missing: %s", d.labels())
	}
	// Clicking outside the panel dismisses it; clicking a row above did not.
	d.clickAt(image.Pt(220, 400), 1)
	if _, ok := d.find("New folder", 0); ok {
		t.Fatalf("outside click did not close Library: %s", d.labels())
	}
}

func TestCustomizeDismissOnSidebarClick(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "customize")
	d.click("Settings")
	d.click("Customize…")
	if _, ok := d.find("Sidebar", 0); !ok {
		t.Fatalf("customize did not open: %s", d.labels())
	}
	// Click the sidebar itself, outside the modal panel.
	d.clickAt(image.Pt(60, 400), 1)
	if _, ok := d.find("Sidebar", 0); ok {
		t.Fatalf("sidebar click did not dismiss customize: %s", d.labels())
	}
}

func TestDefaultFolderCanBeCleared(t *testing.T) {
	runtime.LockOSThread()
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	lib := filepath.Join(cfg, "library")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(lib, "demo.json")
	if err := os.WriteFile(path, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "libdelete")
	d.click("Open Library")
	d.clickTop("Default")
	d.clickTop("Delete all")
	d.clickTop("Confirm delete all")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Default file still exists after delete: %v", err)
	}
}

func TestSettingsExposeLogPath(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "logs")
	d.click("Settings")
	if _, ok := d.find("Log file", 0); !ok {
		t.Fatalf("Settings has no log section: %s", d.labels())
	}
	d.click("Copy path")
	if !strings.Contains(d.clip, "tools.log") {
		t.Fatalf("Copy path did not copy the log file: %q", d.clip)
	}
	d.click("Copy diagnostics")
	if !strings.Contains(d.clip, "PxPerDp") || !strings.Contains(d.clip, "Go:") {
		t.Fatalf("Copy diagnostics is incomplete: %q", d.clip)
	}
}

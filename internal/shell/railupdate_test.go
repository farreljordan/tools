package shell

import (
	"os"
	"runtime"
	"testing"

	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/update"
)

// The sidebar update button stays hidden until a newer release is found,
// then shows at the bottom left with what clicking it will do.
func TestRailUpdateButton(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "railupdate")
	d.frame()
	if d.hasLabel("Update to") || d.hasLabel("Download v") {
		t.Fatalf("update button shown with no release: %s", d.labels())
	}

	// A release without an asset for this platform cannot be installed in
	// place, so the button offers the download page instead.
	d.a.upd.mu.Lock()
	d.a.upd.state = updAvailable
	d.a.upd.rel = update.Release{Tag: "v9.9.9"}
	d.a.upd.mu.Unlock()
	d.frame()
	if !d.hasLabel("Download v9.9.9") {
		t.Fatalf("no update button for an available release: %s", d.labels())
	}
	d.shot("available")

	// It sits in the bottom-left corner of the window: in the rail, below
	// the tool list.
	d.a.upd.mu.Lock()
	d.a.upd.state = updDownloading
	d.a.upd.done, d.a.upd.total = 42, 100
	d.a.upd.mu.Unlock()
	d.frame()
	if !d.hasLabel("Downloading… 42%") {
		t.Fatalf("download progress not shown: %s", d.labels())
	}

	// Collapsed rail: still there, as an icon button named for screen readers.
	d.a.railCollapsed = true
	d.frame()
	if !d.hasLabel("Downloading… 42%") {
		t.Fatalf("update button missing from collapsed rail: %s", d.labels())
	}
	d.shot("collapsed")
}

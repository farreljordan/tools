package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

func TestQRFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	d := newDriver(t, 840, 560, theme.Dark, 1.25, t.TempDir(), "qr")
	status := func(want string) {
		t.Helper()
		if !d.hasLabel(want) {
			t.Fatalf("status is not %q: %s", want, d.labels())
		}
	}
	saved := func() int {
		files, _ := filepath.Glob(filepath.Join(home, "*.png"))
		return len(files)
	}
	d.click("QR code")
	status("Nothing to show yet")
	d.key("S", key.ModShortcut)
	d.expectToast("Nothing to save")

	d.typeText("https://example.com")
	status("QR code image")
	status("Point your phone's camera at the code to open the link")
	d.click("Save image")
	d.expectToast("Saved qr-")
	if saved() != 1 {
		t.Fatalf("%d images saved, want 1", saved())
	}
	// Paste replaces the text.
	d.clip = "http://localhost:8080\n"
	d.key("V", key.ModShortcut|key.ModShift)
	status("This link only opens on this computer")
	d.clip = strings.Repeat("a", 2900)
	d.click("Paste")
	status("Small dots")
	d.clip = strings.Repeat("a", 3000)
	d.click("Paste")
	status("Too long")
	d.key("S", key.ModShortcut)
	d.expectToast("too long")
	if saved() != 1 {
		t.Fatal("saved an image without a code")
	}
	d.click("Clear")
	status("Nothing to show yet")
	// The palette runs its commands.
	d.typeText("hello")
	d.key("K", key.ModShortcut)
	d.typeText("save image")
	d.key(key.NameReturn, 0)
	d.settle()
	if saved() != 2 {
		t.Fatalf("palette did not save: %s", d.toast())
	}
	if _, err := os.Stat(filepath.Join(home, "Downloads")); err == nil {
		t.Fatal("created a Downloads folder")
	}
}

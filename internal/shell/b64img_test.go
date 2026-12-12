package shell

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/filepick"
	"github.com/farreljordan/tools/internal/theme"
)

// TestBase64ImageBar covers closing the image bar (✕, Esc, the toolbar
// button) and choosing a file with the system picker (stubbed).
func TestBase64ImageBar(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
	}
	imgPath := filepath.Join(t.TempDir(), "dot.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	m.Set(1, 1, color.NRGBA{255, 0, 0, 255})
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
	f.Close()

	pick := make(chan string, 4)
	filepick.Override = func(string, filepick.Filter) (string, error) {
		p := <-pick
		if p == "" {
			return "", filepick.ErrCancelled
		}
		return p, nil
	}
	defer func() { filepick.Override = nil }()

	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "b64img")
	d.click("Base64")
	open := func() bool { return d.hasLabel("Enter load") }
	// waitFor runs frames until cond holds (the picker answers on another
	// goroutine).
	waitFor := func(cond func() bool) {
		for i := 0; i < 200 && !cond(); i++ {
			time.Sleep(2 * time.Millisecond)
			d.frame()
		}
	}

	// Cancelled picker with nothing typed closes the bar.
	d.click("Open image")
	pick <- ""
	waitFor(func() bool { return !open() })
	if open() {
		t.Fatal("bar still open after cancelling the picker")
	}

	// The ✕ button closes the bar.
	d.click("Open image")
	if !open() {
		t.Fatal("bar did not open")
	}
	d.shot("bar")
	d.click("Close")
	if open() {
		t.Fatal("✕ did not close the bar")
	}
	pick <- "" // finish the picker the click started

	// The toolbar button toggles it, Esc closes it.
	d.click("Open image")
	d.click("Open image")
	if open() {
		t.Fatal("Open image did not toggle the bar off")
	}
	pick <- ""
	d.click("Open image")
	d.key(key.NameEscape, 0)
	if open() {
		t.Fatal("Esc did not close the bar")
	}
	pick <- ""

	// Choosing a file loads it.
	d.click("Open image")
	pick <- imgPath
	waitFor(func() bool { return d.hasLabel("Image loaded") })
	if open() || !d.hasLabel("Image loaded") {
		t.Fatalf("picked image not loaded: %s", d.labels())
	}
	d.click("Encode")
	d.expectToast("Encoded")
	d.shot("loaded")
}

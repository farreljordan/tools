package shell

import (
	"runtime"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

func TestHighlightPaintsInChangeFrame(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1400, 900, theme.Dark, 1, t.TempDir(), "hlframe")
	d.pxPerDp = 1.25
	d.settle()
	d.clip = `{"note":"gold","other":"gold dust"}`
	d.click("Paste from clipboard")
	d.click("Raw")
	d.key("F", key.ModShortcut)
	d.router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: "gold"})
	d.router.Queue(key.SelectionEvent{Start: 4, End: 4})
	d.frame() // route
	d.frame() // drain + paint
	if n, _ := d.matchPixels(t); n < 100 {
		t.Fatalf("highlight did not paint in the change frame: %d pixels", n)
	}
}

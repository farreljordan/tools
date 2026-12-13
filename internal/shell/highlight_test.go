package shell

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

// TestFindHighlightPaintsAtDeviceScale covers the Windows high-DPI report that
// the search highlight did not paint (Raw) or stayed stale (Tree). The match
// colour is unique to search highlights, so counting its exact pixels is a
// direct assertion that the box is on screen.
func TestFindHighlightPaintsAtDeviceScale(t *testing.T) {
	for _, scale := range []float32{1.25, 1.5} {
		t.Run("raw-"+fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			runtime.LockOSThread()
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 1400, 900, theme.Dark, 1, t.TempDir(), "hlraw")
			d.pxPerDp = scale
			d.settle()
			d.clip = `{"note":"gold","other":"gold dust"}`
			d.click("Paste from clipboard")
			d.click("Raw")
			d.key("F", key.ModShortcut)
			d.typeText("gold")
			d.settle()
			if n, _ := d.matchPixels(t); n < 100 {
				t.Fatalf("Raw highlight painted %d match pixels while find was focused", n)
			}
			// A query with no match must clear the old span instead of
			// leaving the previous highlight behind.
			d.typeText("zzz")
			d.settle()
			if n, _ := d.matchPixels(t); n != 0 {
				t.Fatalf("Raw kept %d stale match pixels for a query with no matches", n)
			}
			for i := 0; i < 3; i++ {
				d.key(key.NameDeleteBackward, 0)
			}
			d.settle()
			if n, _ := d.matchPixels(t); n < 100 {
				t.Fatalf("Raw highlight did not return after fixing the query (%d pixels)", n)
			}
		})
		t.Run("tree-"+fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			runtime.LockOSThread()
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 1400, 900, theme.Light, 1, t.TempDir(), "hltree")
			d.pxPerDp = scale
			d.settle()
			d.clip = `{"note":"gold","other":"gold dust"}`
			d.click("Paste from clipboard")
			d.key("F", key.ModShortcut)
			d.typeText("gold")
			d.settle()
			n, box := d.matchPixels(t)
			if n < 100 {
				t.Fatalf("Tree highlight painted %d match pixels", n)
			}
			if box.Max.X > d.size.X*2/3 {
				t.Fatalf("Tree highlight at %v is not in the tree pane", box)
			}
			d.typeText("zzz")
			d.settle()
			if n, _ := d.matchPixels(t); n != 0 {
				t.Fatalf("Tree kept %d stale match pixels for a query with no matches", n)
			}
		})
	}
}

// matchPixels renders the current frame and counts pixels painted in the
// search-match colour.
func (d *driver) matchPixels(t *testing.T) (int, image.Rectangle) {
	t.Helper()
	d.win.Frame(&d.ops)
	img := image.NewRGBA(image.Rectangle{Max: d.size})
	if err := d.win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	want := d.a.th.Palette.MatchBg
	lo, hi := image.Pt(1<<30, 1<<30), image.Pt(-1, -1)
	count := 0
	for y := 0; y < d.size.Y; y++ {
		for x := 0; x < d.size.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c == want {
				count++
				lo.X, lo.Y = min(lo.X, x), min(lo.Y, y)
				hi.X, hi.Y = max(hi.X, x), max(hi.Y, y)
			}
		}
	}
	return count, image.Rect(lo.X, lo.Y, hi.X+1, hi.Y+1)
}

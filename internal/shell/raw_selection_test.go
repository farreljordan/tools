package shell

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/farreljordan/tools/internal/theme"
)

func TestRawSelectionPaintsDuringDrag(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			testRawSelection(t, scale)
		})
	}
}

func testRawSelection(t *testing.T, scale float32) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "rawsel")
	d.pxPerDp = scale
	d.settle()
	d.clip = `{"name":"hello world","x":1}`
	d.click("Paste from clipboard")
	d.click("Raw")
	// Focus the Raw editor.
	var ed image.Rectangle
	for _, n := range d.nodes() {
		if n.Desc.Class == semantic.Editor && n.Desc.Bounds.Dy() > 100 {
			ed = n.Desc.Bounds
			break
		}
	}
	if ed.Empty() {
		t.Fatalf("no raw editor: %s", d.labels())
	}
	d.clickAt(image.Pt(ed.Min.X+30, ed.Min.Y+10), 1)
	from := image.Pt(ed.Min.X+60, ed.Min.Y+10)
	to := image.Pt(ed.Min.X+220, ed.Min.Y+10)
	pt := func(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt(from)})
	d.settle()
	d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(from)})
	d.settle()
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(to)})
	d.settle()
	d.win.Frame(&d.ops)
	img := image.NewRGBA(image.Rectangle{Max: d.size})
	if err := d.win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	want := d.a.th.Palette.Selection
	count := 0
	for y := ed.Min.Y; y < ed.Max.Y; y++ {
		for x := ed.Min.X; x < ed.Max.X; x++ {
			if color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) == want {
				count++
			}
		}
	}
	t.Logf("raw selection pixels during drag=%d", count)
	if count == 0 {
		t.Fatal("raw selection did not paint during drag")
	}
}

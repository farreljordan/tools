package shell

import (
	"image"
	"image/color"
	"runtime"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/farreljordan/tools/internal/theme"
)

func TestSelectionPaintsDuringDrag(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "sel")
	d.click("Diff")
	d.selectAllAndType("hello world")
	// Find the first editor (pane A) and drag-select a word without releasing.
	var ed image.Rectangle
	for _, n := range d.nodes() {
		if n.Desc.Class == semantic.Editor && n.Desc.Bounds.Dy() > 100 {
			ed = n.Desc.Bounds
			break
		}
	}
	if ed.Empty() {
		t.Fatalf("no editor: %s", d.labels())
	}
	from := image.Pt(ed.Min.X+10, ed.Min.Y+10)
	to := image.Pt(ed.Min.X+120, ed.Min.Y+10)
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
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt(to)})
	d.settle()
	t.Logf("selection pixels during drag=%d", count)
	if count == 0 {
		t.Fatal("selection did not paint during drag")
	}
}

package shell

// End-to-end screenshot run. It drives the real shell and tools through Gio's
// input router (pointer clicks found by accessibility label, key and text
// events, a fake clipboard) and renders with gpu/headless, so it needs a GPU
// (Metal on macOS, EGL on Linux, D3D11 on Windows) but no window system.
//
//	TOOLS_SHOTS=docs/shots go test ./internal/shell -run TestScreenshots -v
//
// It also asserts the primary workflow: paste escaped JSON, tree, Raw, edit,
// minify, escape, copy, save, reopen from the Library, search.

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/io/system"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
	"github.com/farreljordan/tools/tools"
)

const escapedSample = `{\"orderId\":\"ORD-88412\",\"status\":\"CONFIRMED\",\"customer\":{\"name\":\"Ayu Lestari\",\"email\":\"ayu@example.com\",\"tier\":\"gold\"},\"items\":[{\"sku\":\"FL-CGK-DPS\",\"type\":\"flight\",\"qty\":2,\"price\":1850000},{\"sku\":\"HT-BALI-0921\",\"type\":\"hotel\",\"nights\":3,\"price\":2400000}],\"total\":6100000,\"currency\":\"IDR\",\"paid\":true,\"note\":\"Window seat\\nLate check-in\",\"coupon\":null}`

type driver struct {
	t      *testing.T
	a      *App
	router input.Router
	ops    op.Ops
	win    *headless.Window
	size   image.Point
	clip   string
	dir    string
	tag    string
	ptime  time.Duration
	// pxPerDp simulates a Windows/Retina device scale. Zero means 1.
	pxPerDp float32
}

func newDriver(t *testing.T, w, h int, mode theme.Mode, scale float64, dir, tag string) *driver {
	t.Helper()
	reg := tool.NewRegistry()
	for _, tl := range tools.All() {
		reg.Register(tl)
	}
	a := newApp(reg)
	a.mode = mode
	a.th = theme.Get(mode)
	a.ui.SetTheme(a.th)
	a.fontScale = scale
	a.railCollapsed = false
	a.railWidth = 200
	// Headless pointer events are synthetic; never read the desktop cursor.
	ui.SetScreenPointerEnabled(false)
	// Release mapped documents before the test removes its temp directory:
	// Windows cannot unlink a file that is still mapped.
	t.Cleanup(a.closeTools)
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("headless GPU unavailable: %v", err)
	}
	d := &driver{t: t, a: a, win: win, size: image.Pt(w, h), dir: dir, tag: tag}
	d.settle()
	return d
}

func (d *driver) frame() {
	d.ops.Reset()
	px := d.pxPerDp
	if px == 0 {
		px = 1
	}
	gtx := layout.Context{
		Ops:         &d.ops,
		Metric:      unit.Metric{PxPerDp: px, PxPerSp: px},
		Constraints: layout.Exact(d.size),
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Source:      d.router.Source(),
	}
	d.a.layout(gtx)
	d.router.Frame(&d.ops)
	if _, txt, ok := d.router.WriteClipboard(); ok {
		d.clip = string(txt)
	}
	if d.router.ClipboardRequested() {
		clip := d.clip
		d.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
			return io.NopCloser(strings.NewReader(clip))
		}})
	}
}

func (d *driver) settle() {
	for i := 0; i < 4; i++ {
		d.frame()
	}
}

func (d *driver) nodes() []input.SemanticNode {
	return d.router.AppendSemantics(nil)
}

func (d *driver) find(label string, minX int) (image.Rectangle, bool) {
	for _, n := range d.nodes() {
		if n.Desc.Label == label && n.Desc.Bounds.Min.X >= minX && !n.Desc.Bounds.Empty() {
			return n.Desc.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

func (d *driver) hasLabel(prefix string) bool {
	for _, n := range d.nodes() {
		if strings.HasPrefix(n.Desc.Label, prefix) {
			return true
		}
	}
	return false
}

func (d *driver) clickAt(p image.Point, count int) {
	pos := f32.Pt(float32(p.X), float32(p.Y))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos, Time: d.ptime})
	for i := 0; i < count; i++ {
		d.ptime += 30 * time.Millisecond
		d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos, Time: d.ptime})
		d.ptime += 30 * time.Millisecond
		d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos, Time: d.ptime})
	}
	d.ptime += time.Second
	d.settle()
}

// drag presses at from, moves to to in steps and releases.
func (d *driver) drag(from, to image.Point) {
	pt := func(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt(from), Time: d.ptime})
	d.settle()
	d.ptime += 30 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(from), Time: d.ptime})
	d.settle()
	for i := 1; i <= 6; i++ {
		p := from.Add(to.Sub(from).Mul(i).Div(6))
		d.ptime += 16 * time.Millisecond
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(p), Time: d.ptime})
		d.settle()
	}
	d.ptime += 16 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt(to), Time: d.ptime})
	d.ptime += time.Second
	d.settle()
}

// rightClickAt sends a secondary-button press and release at p.
func (d *driver) rightClickAt(p image.Point) {
	pos := f32.Pt(float32(p.X), float32(p.Y))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos, Time: d.ptime})
	d.ptime += 30 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: pos, Time: d.ptime})
	d.ptime += 30 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos, Time: d.ptime})
	d.ptime += time.Second
	d.settle()
}

// clickTop clicks the last (topmost-drawn) node with this label, e.g. a
// menu item that shares its name with a button under the menu.
func (d *driver) clickTop(label string) {
	d.t.Helper()
	var r image.Rectangle
	for _, n := range d.nodes() {
		if n.Desc.Label == label && !n.Desc.Bounds.Empty() {
			r = n.Desc.Bounds
		}
	}
	if r.Empty() {
		d.t.Fatalf("[%s] no clickable %q; have: %s", d.tag, label, d.labels())
	}
	d.clickAt(r.Min.Add(r.Size().Div(2)), 1)
}

// findPrefix returns the bounds of the first semantic node whose label
// starts with prefix.
func (d *driver) findPrefix(prefix string) (image.Rectangle, bool) {
	for _, n := range d.nodes() {
		if strings.HasPrefix(n.Desc.Label, prefix) && !n.Desc.Bounds.Empty() {
			return n.Desc.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

func (d *driver) click(label string) {
	d.t.Helper()
	d.clickMin(label, 0)
}

func (d *driver) clickMin(label string, minX int) {
	d.t.Helper()
	r, ok := d.find(label, minX)
	if !ok {
		d.t.Fatalf("[%s] no clickable %q; have: %s", d.tag, label, d.labels())
	}
	d.clickAt(r.Min.Add(r.Size().Div(2)), 1)
}

// clickAction clicks a toolbar button, falling back to the Actions panel when
// the toolbar has dropped it for space.
func (d *driver) clickAction(label string) {
	d.t.Helper()
	if _, ok := d.find(label, 0); !ok {
		d.click("Actions")
	}
	d.click(label)
}

func (d *driver) labels() string {
	var out []string
	for _, n := range d.nodes() {
		if n.Desc.Label != "" {
			out = append(out, n.Desc.Label)
		}
	}
	return strings.Join(out, " | ")
}

// clickEditor focuses the first text field whose left edge is at or right of minX.
func (d *driver) clickEditor(minX int) {
	d.t.Helper()
	for _, n := range d.nodes() {
		if n.Desc.Class == semantic.Editor && n.Desc.Bounds.Min.X >= minX {
			d.clickAt(n.Desc.Bounds.Min.Add(image.Pt(8, n.Desc.Bounds.Dy()/2)), 1)
			return
		}
	}
	d.t.Fatalf("[%s] no editor right of %d", d.tag, minX)
}

func (d *driver) key(name key.Name, mods key.Modifiers) {
	d.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	d.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Release})
	d.settle()
}

// typeText replaces the selection like an IME would, then moves the caret
// after the inserted text (Gio sends that as a separate selection event).
func (d *driver) typeText(s string) {
	st := d.router.EditorState()
	r := st.Selection.Range
	start := r.Start
	if r.End < start {
		start = r.End
	}
	d.router.Queue(key.EditEvent{Range: r, Text: s})
	end := start + len([]rune(s))
	d.router.Queue(key.SelectionEvent{Start: end, End: end})
	d.settle()
}

func (d *driver) selectAllAndType(s string) {
	d.key("A", key.ModShortcut)
	d.typeText(s)
}

func (d *driver) toast() string {
	msg, _ := d.a.lastToast()
	return msg
}

func (d *driver) expectToast(sub string) {
	d.t.Helper()
	if got := d.toast(); !strings.Contains(got, sub) {
		d.t.Errorf("[%s] toast = %q, want it to contain %q", d.tag, got, sub)
	}
}

func (d *driver) shot(name string) {
	d.t.Helper()
	// Let toasts finish fading in so the capture shows them fully.
	time.Sleep(180 * time.Millisecond)
	d.settle()
	if err := d.win.Frame(&d.ops); err != nil {
		d.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: d.size})
	if err := d.win.Screenshot(img); err != nil {
		d.t.Fatal(err)
	}
	path := filepath.Join(d.dir, fmt.Sprintf("%s-%s.png", d.tag, name))
	f, err := os.Create(path)
	if err != nil {
		d.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		d.t.Fatal(err)
	}
}

// clearToasts drops toasts so the next screenshot shows only what the next
// action produced.
func (d *driver) clearToasts() {
	d.a.toasts.mu.Lock()
	d.a.toasts.items = nil
	d.a.toasts.mu.Unlock()
}

func TestScreenshots(t *testing.T) {
	dir := os.Getenv("TOOLS_SHOTS")
	if dir == "" {
		t.Skip("set TOOLS_SHOTS=<dir> to render screenshots")
	}
	runtime.LockOSThread()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	type variant struct {
		w, h  int
		mode  theme.Mode
		scale float64
		full  bool
	}
	variants := []variant{
		{1600, 1000, theme.Dark, 1, true},
		{1600, 1000, theme.Light, 1, true},
		{840, 560, theme.Light, 1, true},
		{840, 560, theme.Dark, 1, false},
		{840, 560, theme.Light, 1.25, false},
		{1600, 1000, theme.Dark, 1.25, false},
	}
	for _, v := range variants {
		tag := fmt.Sprintf("%dx%d-%s-%d", v.w, v.h, v.mode, int(v.scale*100))
		t.Run(tag, func(t *testing.T) {
			cfg := t.TempDir()
			t.Setenv("TOOLS_CONFIG_DIR", cfg)
			workflow(t, newDriver(t, v.w, v.h, v.mode, v.scale, dir, tag), v.full)
		})
	}
}

func workflow(t *testing.T, d *driver, full bool) {
	panelX := d.size.X / 2

	// 1. New tab page, then paste escaped JSON from the clipboard.
	d.shot("01-start")
	d.clip = escapedSample
	d.click("Paste from clipboard")
	d.expectToast("Pasted escaped JSON")
	if !d.hasLabel("Tab Pasted") {
		t.Fatalf("[%s] paste did not open a tab: %s", d.tag, d.labels())
	}
	// 2. The tree is shown. Select a value and inspect it.
	for i := 0; i < 3; i++ {
		d.key(key.NameDownArrow, 0)
	}
	d.key(key.NameRightArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.clearToasts()
	d.shot("02-tree")

	// 3. Edit a value from the tree (Inspect panel).
	d.clickEditor(panelX)
	d.selectAllAndType("Ayu L.")
	d.key(key.NameReturn, 0)
	d.expectToast("Updated")
	d.shot("03-tree-edit")

	// 4. Raw, then edit text with a mistake: the error stays inline.
	d.clearToasts()
	d.click("Raw")
	d.shot("04-raw")
	d.key("E", key.ModShortcut)
	d.key(key.NameEnd, key.ModShortcut)
	d.typeText(",,")
	d.shot("05-raw-error")
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameDeleteBackward, 0)

	// 5. Pretty, Minify, then Escape and Copy the result. Narrow windows may
	// move a group out of the toolbar; the Actions panel always has them.
	d.clickAction("Pretty")
	d.expectToast("Pretty-printed")
	d.clickAction("Minify")
	d.expectToast("Minified")
	d.shot("06-minified")
	d.clickAction("Escape")
	d.expectToast("Escaped")
	d.click("Copy")
	if !strings.HasPrefix(d.clip, `"{\"orderId\"`) {
		t.Errorf("[%s] copied escaped text = %.60q", d.tag, d.clip)
	}
	d.expectToast("Copied")
	d.shot("07-escaped-copied")

	// 6. Unescape again and save into the Library.
	d.clickAction("Unescape")
	d.expectToast("Unescaped")
	d.key("S", key.ModShortcut)
	d.selectAllAndType("booking")
	d.shot("08-save-dialog")
	d.key(key.NameReturn, 0)
	d.expectToast("Saved")
	if !d.hasLabel("Tab booking") {
		t.Errorf("[%s] saved tab not renamed: %s", d.tag, d.labels())
	}

	// 7. Close it and reopen from the Library.
	d.key("W", key.ModShortcut)
	d.key("L", key.ModShortcut)
	d.shot("09-library")
	d.key(key.NameReturn, 0)
	d.expectToast("Opened booking")
	if !d.hasLabel("Tab booking") {
		t.Fatalf("[%s] reopen failed: %s", d.tag, d.labels())
	}
	d.clearToasts()

	// 8. Search all open documents and the Library.
	d.key("K", key.ModShortcut)
	d.typeText("Ayu")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !d.hasLabel("Ayu") {
		time.Sleep(20 * time.Millisecond)
		d.settle()
	}
	d.shot("10-search")
	d.key(key.NameEscape, 0)
	if !full {
		return
	}
	// 9. Extras for the README: the grouped Actions panel and the menu.
	d.click("Actions")
	d.shot("11-actions")
	d.click("More actions")
	d.shot("12-menu")
	d.key(key.NameEscape, 0)
	d.key("T", key.ModShortcut)
	d.shot("13-new-tab-with-recent")
	d.click("Tab booking")
	d.click("Inspect")
	d.key("F", key.ModShortcut)
	d.typeText("gold")
	time.Sleep(100 * time.Millisecond)
	d.shot("14-find")
	d.key(key.NameEscape, 0)
	d.click("Base64")
	d.shot("15-base64")
}

package ui

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/theme"
)

// TestScrollbarClickTracksCursor guards the Windows high-DPI behaviour: the
// scrollbar must map a click to the thumb position the reader sees, not to a
// point shifted by the track's top padding, and it must count lines rather than
// runes so long lines cannot make the thumb drift.
func TestScrollbarClickTracksCursor(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 800; i++ {
		fmt.Fprintf(&b, "%04d %s\n", i, strings.Repeat("x", 5+i%40))
	}
	text := b.String()
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			size := image.Pt(900, 700)
			var ops op.Ops
			var router input.Router
			gtx := layout.Context{
				Ops:         &ops,
				Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
				Constraints: layout.Exact(size),
				Now:         time.Now(),
				Locale:      system.Locale{Language: "en", Direction: system.LTR},
				Source:      router.Source(),
			}
			r := New(theme.Get(theme.Dark))
			ca := &CodeArea{}
			ca.SetText(text)
			frame := func() {
				ops.Reset()
				r.CodeArea(gtx, ca, CodeAreaStyle{LineNumbers: true})
				router.Frame(&ops)
			}
			for i := 0; i < 3; i++ {
				frame()
			}

			sbW := gtx.Dp(unit.Dp(12))
			track := image.Rect(size.X-sbW, gtx.Dp(unit.Dp(4)), size.X, size.Y-gtx.Dp(unit.Dp(4)))
			clickY := track.Min.Y + track.Dy()*3/4
			pos := f32.Pt(float32(track.Max.X-6), float32(clickY))
			var at time.Duration
			queue := func(kind pointer.Kind, buttons pointer.Buttons) {
				at += time.Millisecond
				router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Position: pos, Buttons: buttons, Time: at})
			}
			queue(pointer.Press, pointer.ButtonPrimary)
			queue(pointer.Move, pointer.ButtonPrimary) // becomes Drag
			queue(pointer.Release, 0)
			for i := 0; i < 4; i++ {
				frame()
			}

			first, _, span, total := ca.visibleLines()
			if total < 700 {
				t.Fatalf("line cache reports %d lines, want %d", total, 800)
			}
			h := track.Dy()
			thumbH := max(h*span/total, gtx.Dp(unit.Dp(28)))
			want := int(math.Round(float64(clickY-thumbH/2-track.Min.Y) / float64(h-thumbH) * float64(total-span)))
			if diff := absInt(first - want); diff > 3 {
				t.Fatalf("click at 75%% landed on line %d (want %d, diff %d; span=%d total=%d)", first, want, diff, span, total)
			}
			// Sanity: the click really scrolled away from the top.
			if first < total/2 {
				t.Fatalf("click at 75%% only reached line %d of %d", first, total)
			}
		})
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// TestScrollbarOneLongLine guards minified documents: one wrapped source line
// still needs a visible, draggable scrollbar.
func TestScrollbarOneLongLine(t *testing.T) {
	const scale = 1.25
	size := image.Pt(900, 700)
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Constraints: layout.Exact(size),
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Source:      router.Source(),
	}
	r := New(theme.Get(theme.Dark))
	ca := &CodeArea{}
	ca.Editor.WrapPolicy = text.WrapGraphemes
	ca.SetText(strings.Repeat("x", 5000))
	frame := func() {
		ops.Reset()
		r.CodeArea(gtx, ca, CodeAreaStyle{LineNumbers: true})
		router.Frame(&ops)
	}
	for i := 0; i < 3; i++ {
		frame()
	}
	if first, _, n := ca.Visible(); first != 0 || n != 5000 {
		t.Fatalf("initial visible = %d..%d", first, n)
	}
	first0, last0, n0 := ca.Visible()
	t.Logf("before: visible %d..%d of %d", first0, last0, n0)
	sbW := gtx.Dp(unit.Dp(12))
	track := image.Rect(size.X-sbW, gtx.Dp(unit.Dp(4)), size.X, size.Y-gtx.Dp(unit.Dp(4)))
	pos := f32.Pt(float32(track.Max.X-6), float32(track.Min.Y+track.Dy()*4/5))
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	for i := 0; i < 4; i++ {
		frame()
	}
	if first, _, _ := ca.Visible(); first == 0 {
		f, l, nn := ca.Visible()
		t.Fatalf("scrollbar did not scroll the one-line document (visible %d..%d of %d)", f, l, nn)
	}
}

// TestCodeAreaIndent covers Tab/Shift+Tab block indentation and the indent
// width setting.
func TestCodeAreaIndent(t *testing.T) {
	ca := &CodeArea{}
	set := func(s string, start, end int) {
		ca.SetText(s)
		ca.Editor.SetCaret(start, end)
	}
	sel := func() (int, int) {
		a, b := ca.Editor.Selection()
		return min(a, b), max(a, b)
	}

	set("a\nb\nc", 5, 0) // select everything
	if !ca.indent(false) {
		t.Fatal("indent reported no change")
	}
	want := "    a\n    b\n    c"
	if got := ca.Editor.Text(); got != want {
		t.Fatalf("indent = %q, want %q", got, want)
	}
	if a, b := sel(); a != 0 || b != len([]rune(want)) {
		t.Fatalf("selection after indent = %d..%d", a, b)
	}
	if !ca.indent(true) {
		t.Fatal("outdent reported no change")
	}
	if got := ca.Editor.Text(); got != "a\nb\nc" {
		t.Fatalf("outdent = %q", got)
	}

	SetIndentWidth(2)
	defer SetIndentWidth(4)
	set("x\ny", 3, 0)
	ca.indent(false)
	if got := ca.Editor.Text(); got != "  x\n  y" {
		t.Fatalf("width 2 indent = %q", got)
	}
	ca.indent(true)
	if got := ca.Editor.Text(); got != "x\ny" {
		t.Fatalf("width 2 outdent = %q", got)
	}
	SetIndentWidth(4)

	// No selection: Tab inserts at the caret and Shift+Tab removes it.
	set("abc", 0, 0)
	ca.indent(false)
	if got := ca.Editor.Text(); got != "    abc" {
		t.Fatalf("caret tab = %q", got)
	}
	if a, b := sel(); a != 4 || b != 4 {
		t.Fatalf("caret after tab = %d..%d", a, b)
	}
	ca.indent(true)
	if got := ca.Editor.Text(); got != "abc" {
		t.Fatalf("caret shift-tab = %q", got)
	}

	// A selection ending exactly at the next line's start must not indent that
	// line.
	set("a\nb", 2, 0)
	ca.indent(false)
	if got := ca.Editor.Text(); got != "    a\nb" {
		t.Fatalf("partial line indent = %q", got)
	}

	// Mixed indentation removes only what is there.
	set("    a\n  b\n\tc", 12, 0)
	ca.indent(true)
	if got := ca.Editor.Text(); got != "a\nb\nc" {
		t.Fatalf("mixed outdent = %q", got)
	}
}

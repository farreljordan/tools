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

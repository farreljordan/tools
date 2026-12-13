package ui

import (
	"image"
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

func splitterHarness(t *testing.T, s *Splitter, scale float32) (func(cur int) int, func(pointer.Kind, float32, pointer.Buttons)) {
	t.Helper()
	SetScreenPointerEnabled(false)
	screenPointerHook = nil
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Constraints: layout.Exact(image.Pt(1200, 800)),
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Source:      router.Source(),
	}
	r := New(theme.Get(theme.Dark))
	frame := func(cur int) int {
		ops.Reset()
		w, _, _ := s.Update(gtx, cur, +1)
		r.Splitter(gtx, s, int(float32(cur)*scale+0.5), 0, 800)
		router.Frame(&ops)
		return w
	}
	queue := func(kind pointer.Kind, x float32, buttons pointer.Buttons) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(x, 100), Buttons: buttons})
	}
	return frame, queue
}

// TestSplitterSoftClamp checks that dragging past a pane's minimum and then
// reversing moves the edge immediately. Without re-anchoring at the bound the
// cursor has to travel back through the overshoot, which readers see as the
// pane refusing to move.
func TestSplitterSoftClamp(t *testing.T) {
	const scale = 1.25
	s := &Splitter{Label: "test", Min: 170, Max: 360}
	frame, queue := splitterHarness(t, s, scale)
	frame(200)
	queue(pointer.Press, 250, pointer.ButtonPrimary)
	frame(200)
	// Drag far past the minimum: width clamps at 170.
	queue(pointer.Move, 50, pointer.ButtonPrimary)
	if w := frame(200); w != 170 {
		t.Fatalf("overshoot width = %d, want 170", w)
	}
	// Move back only 10 px: the edge must move with the cursor now.
	queue(pointer.Move, 60, pointer.ButtonPrimary)
	if w := frame(170); w <= 170 {
		t.Fatalf("width after reversing = %d, want > 170 (soft clamp missing)", w)
	}
}

// TestSplitterUsesScreenDelta guards the Windows first-move jump: the local
// input position can change space, but the physical cursor delta is stable.
func TestSplitterUsesScreenDelta(t *testing.T) {
	const scale = 1.25
	scr := float32(1000)
	old := screenPointerHook
	defer func() { screenPointerHook = old }()

	s := &Splitter{Label: "test", Min: 170, Max: 360}
	frame, queue := splitterHarness(t, s, scale)
	screenPointerHook = func() (float32, float32, bool) { return scr, 0, true }
	frame(250)
	queue(pointer.Press, 312, pointer.ButtonPrimary)
	frame(250)
	// The local event jumps 200 px, but the physical cursor moved only 5 px.
	scr = 1005
	queue(pointer.Move, 512, pointer.ButtonPrimary)
	if w := frame(250); w != 254 {
		t.Fatalf("width = %d, want 254 from the 5 px screen delta", w)
	}
}

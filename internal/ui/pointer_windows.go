//go:build windows

package ui

import (
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	pointerUser32 = syscall.NewLazyDLL("user32.dll")
	procCursorPos = pointerUser32.NewProc("GetCursorPos")

	screenPointerOn atomic.Bool
)

func init() { screenPointerOn.Store(true) }

// SetScreenPointerEnabled turns the physical-cursor probe on or off. It is
// disabled by headless tests, whose synthetic pointer positions are not the
// desktop cursor.
func SetScreenPointerEnabled(on bool) { screenPointerOn.Store(on) }

type screenPoint struct {
	X int32
	Y int32
}

// screenPointer returns the physical screen cursor. Splitter drags use the
// delta between two readings, so they never depend on the local transform of
// the input area (which can change when a pane is resized).
func screenPointer() (x, y float32, ok bool) {
	if !screenPointerOn.Load() {
		return 0, 0, false
	}
	var p screenPoint
	if r, _, _ := procCursorPos.Call(uintptr(unsafe.Pointer(&p))); r == 0 {
		return 0, 0, false
	}
	return float32(p.X), float32(p.Y), true
}

//go:build windows

package ui

import (
	"syscall"
	"unsafe"
)

var (
	debugUser32          = syscall.NewLazyDLL("user32.dll")
	procGetCursorPos     = debugUser32.NewProc("GetCursorPos")
	procClientToScreen   = debugUser32.NewProc("ClientToScreen")
	procGetForegroundWnd = debugUser32.NewProc("GetForegroundWindow")
)

type debugPoint struct {
	X int32
	Y int32
}

// debugCursor returns the physical cursor and the client-area origin of the
// foreground window. Comparing screen-client with the event's local X/Y shows
// immediately whether a pointer event is in the coordinate space the layout
// thinks it is.
func debugCursor() (screenX, screenY, clientX, clientY int, ok bool) {
	var p debugPoint
	if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); r == 0 {
		return 0, 0, 0, 0, false
	}
	hwnd, _, _ := procGetForegroundWnd.Call()
	if hwnd == 0 {
		return int(p.X), int(p.Y), 0, 0, true
	}
	var origin debugPoint
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); r == 0 {
		return int(p.X), int(p.Y), 0, 0, true
	}
	return int(p.X), int(p.Y), int(origin.X), int(origin.Y), true
}

//go:build !windows

package ui

func debugCursor() (screenX, screenY, clientX, clientY int, ok bool) {
	return 0, 0, 0, 0, false
}

//go:build !windows

package ui

// SetScreenPointerEnabled is a no-op without a native screen cursor probe.
func SetScreenPointerEnabled(bool) {}

func screenPointer() (x, y float32, ok bool) {
	return 0, 0, false
}

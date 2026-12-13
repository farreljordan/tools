package ui

import (
	"log/slog"
	"os"
	"sync/atomic"
)

// InputDebug enables verbose pointer/DPI tracing when TOOLS_INPUT_DEBUG=1.
// It is read once so the hot path is a single atomic load.
var inputDebug atomic.Bool

func init() {
	inputDebug.Store(os.Getenv("TOOLS_INPUT_DEBUG") == "1")
}

// DebugEnabled reports whether TOOLS_INPUT_DEBUG=1 is set.
func DebugEnabled() bool { return inputDebug.Load() }

// DebugPointer logs one pointer/DPI sample when input debugging is on.
func DebugPointer(where string, x, y float32, pxPerDp float32, extra ...any) {
	if !inputDebug.Load() {
		return
	}
	args := []any{"where", where, "x", x, "y", y, "pxPerDp", pxPerDp}
	if sx, sy, cx, cy, ok := debugCursor(); ok {
		args = append(args, "screenX", sx, "screenY", sy, "clientX", cx, "clientY", cy)
	}
	args = append(args, extra...)
	slog.Info("input", args...)
}

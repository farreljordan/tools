package shell

import (
	"image"
	"log/slog"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/ui"
)

// toast is one transient notification. Toasts are drawn by the shell over
// every tool, bottom-right, and register no input: they cannot take focus,
// swallow clicks or move the editor.
type toast struct {
	msg   string
	level ui.Level
	at    time.Time
	ttl   time.Duration
}

type toasts struct {
	mu    sync.Mutex
	items []toast
}

const maxToasts = 3

func toastTTL(l ui.Level) time.Duration {
	if l == ui.LevelError || l == ui.LevelWarning {
		return 4500 * time.Millisecond
	}
	return 2600 * time.Millisecond
}

// Notify implements tool.Host. Repeating the newest message refreshes it
// instead of stacking duplicates.
func (a *App) Notify(msg string, level ui.Level) {
	a.notifyFor(msg, level, toastTTL(level))
}

// notifyFor shows a toast for ttl (longer for messages worth reading, such
// as an available update).
func (a *App) notifyFor(msg string, level ui.Level, ttl time.Duration) {
	if msg == "" {
		return
	}
	switch level {
	case ui.LevelError:
		slog.Error("ui", "message", msg)
	case ui.LevelWarning:
		slog.Warn("ui", "message", msg)
	default:
		slog.Info("ui", "message", msg)
	}
	now := time.Now()
	a.toasts.mu.Lock()
	if n := len(a.toasts.items); n > 0 && a.toasts.items[n-1].msg == msg {
		a.toasts.items[n-1].at = now
		a.toasts.items[n-1].level = level
	} else {
		a.toasts.items = append(a.toasts.items, toast{msg: msg, level: level, at: now, ttl: ttl})
		if len(a.toasts.items) > maxToasts {
			a.toasts.items = a.toasts.items[len(a.toasts.items)-maxToasts:]
		}
	}
	a.toasts.mu.Unlock()
	a.Invalidate()
	// Wake once the toast should have faded so it disappears without input.
	time.AfterFunc(ttl-300*time.Millisecond, a.Invalidate)
	time.AfterFunc(ttl+50*time.Millisecond, a.Invalidate)
}

// lastToast returns the newest live toast (used by tests and screenshots).
func (a *App) lastToast() (string, bool) {
	a.toasts.mu.Lock()
	defer a.toasts.mu.Unlock()
	if n := len(a.toasts.items); n > 0 {
		return a.toasts.items[n-1].msg, true
	}
	return "", false
}

func (a *App) drawToasts(gtx layout.Context) {
	now := gtx.Now
	if now.IsZero() {
		now = time.Now()
	}
	a.toasts.mu.Lock()
	live := a.toasts.items[:0]
	for _, t := range a.toasts.items {
		if now.Sub(t.at) < t.ttl {
			live = append(live, t)
		}
	}
	a.toasts.items = live
	items := append([]toast(nil), live...)
	a.toasts.mu.Unlock()
	if len(items) == 0 {
		return
	}
	sz := gtx.Constraints.Max
	right := sz.X - gtx.Dp(unit.Dp(16))
	// Sit above the tools' 28dp status bar.
	y := sz.Y - gtx.Dp(unit.Dp(40))
	animating := false
	for i := len(items) - 1; i >= 0; i-- {
		t := items[i]
		alpha := float32(1)
		age := now.Sub(t.at)
		const fadeIn, fadeOut = 140 * time.Millisecond, 300 * time.Millisecond
		switch {
		case age < fadeIn:
			alpha = float32(age) / float32(fadeIn)
			animating = true
		case t.ttl-age < fadeOut:
			alpha = float32(t.ttl-age) / float32(fadeOut)
			animating = true
		}
		if alpha < 0.05 {
			alpha = 0.05
		}
		if a.motionOff {
			alpha = 1
		}
		ts := a.ui.ToastSize(gtx, t.msg)
		y -= ts.Y
		// Rise the last few pixels while fading in.
		rise := 0
		if age < fadeIn {
			rise = int(float32(gtx.Dp(8)) * (1 - alpha) * (1 - alpha))
		}
		off := op.Offset(image.Pt(right-ts.X, y+rise)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: ts}
		a.ui.Toast(cgtx, t.msg, t.level, alpha)
		off.Pop()
		y -= gtx.Dp(unit.Dp(8))
	}
	if animating && !a.motionOff {
		gtx.Execute(op.InvalidateCmd{})
	}
}

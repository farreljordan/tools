package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Motion explains a state change (which tab is active, what just opened, that
// Copy worked) and nothing else. Every transition is short, eases out, and
// only asks for frames while it runs, so an idle window still draws nothing.
// Hit areas never move: a click always lands on the final layout.
const (
	motionFast  = 130 * time.Millisecond
	confirmHold = 1100 * time.Millisecond
	// motionStale drops state of controls that are no longer drawn.
	motionStale = 600
)

type tween struct {
	from, to float32
	start    time.Time
	seen     uint64 // frame it was last drawn in
}

type motion struct {
	off    bool
	frame  uint64
	tweens map[any]*tween
	// confirms are buttons showing a check mark after their action worked.
	confirms map[*widget.Clickable]time.Time
}

// SetMotion turns transitions on or off (Settings → Animations).
func (r *Renderer) SetMotion(on bool) { r.motion.off = !on }

// BeginFrame must run once at the start of every frame.
func (r *Renderer) BeginFrame() {
	m := &r.motion
	m.frame++
	if m.frame%motionStale == 0 {
		for k, t := range m.tweens {
			if m.frame-t.seen > motionStale {
				delete(m.tweens, k)
			}
		}
	}
}

func easeOut(p float32) float32 {
	q := 1 - p
	return 1 - q*q*q
}

func (t *tween) at(now time.Time) (v float32, running bool) {
	p := float32(now.Sub(t.start)) / float32(motionFast)
	if p >= 1 || p < 0 {
		return t.to, false
	}
	return t.from + (t.to-t.from)*easeOut(p), true
}

// Tween moves the value stored under key toward target and returns where it
// is now. A control seen for the first time (or again after it was gone)
// starts at its target, so opening a page never plays its controls.
func (r *Renderer) Tween(gtx layout.Context, key any, target float32) float32 {
	return r.tween(gtx, key, target, target)
}

// Enter runs 0→1 when key appears: for menus, dialogs and the palette.
func (r *Renderer) Enter(gtx layout.Context, key any) float32 {
	return r.tween(gtx, key, 0, 1)
}

func (r *Renderer) tween(gtx layout.Context, key any, first, target float32) float32 {
	m := &r.motion
	if m.off {
		return target
	}
	if m.tweens == nil {
		m.tweens = map[any]*tween{}
	}
	t := m.tweens[key]
	if t == nil || m.frame-t.seen > 1 {
		t = &tween{from: first, to: target, start: gtx.Now}
		m.tweens[key] = t
	}
	t.seen = m.frame
	if t.to != target {
		from, _ := t.at(gtx.Now)
		t.from, t.to, t.start = from, target, gtx.Now
	}
	v, running := t.at(gtx.Now)
	if running && t.from != t.to {
		gtx.Execute(op.InvalidateCmd{})
	}
	return v
}

// FadeIn fades in whatever is drawn until the returned func is called, from
// the moment key appears: defer u.FadeIn(gtx, key)().
func (r *Renderer) FadeIn(gtx layout.Context, key any) (done func()) {
	v := r.Enter(gtx, key)
	if v >= 1 {
		return func() {}
	}
	o := paint.PushOpacity(gtx.Ops, v)
	return o.Pop
}

// Confirm shows a check mark in place of c's icon for a moment. Call it only
// once the action has really happened.
func (r *Renderer) Confirm(gtx layout.Context, c *widget.Clickable) {
	if r.motion.confirms == nil {
		r.motion.confirms = map[*widget.Clickable]time.Time{}
	}
	r.motion.confirms[c] = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
}

// confirmed reports whether c still shows its check mark, and how large the
// mark is (it grows in).
func (r *Renderer) confirmed(gtx layout.Context, c *widget.Clickable) (scale float32, on bool) {
	t0, ok := r.motion.confirms[c]
	if !ok {
		return 0, false
	}
	age := gtx.Now.Sub(t0)
	if age >= confirmHold {
		delete(r.motion.confirms, c)
		return 0, false
	}
	if age < motionFast && !r.motion.off {
		gtx.Execute(op.InvalidateCmd{})
		return 0.5 + 0.5*easeOut(float32(age)/float32(motionFast)), true
	}
	gtx.Execute(op.InvalidateCmd{At: t0.Add(confirmHold)})
	return 1, true
}

// CopyIcon is the copy icon, or a check mark just after c copied something.
func (r *Renderer) CopyIcon(gtx layout.Context, c *widget.Clickable) Icon {
	if _, ok := r.confirmed(gtx, c); ok {
		return IconCheck
	}
	return IconCopy
}

// Package ui contains small drawing helpers shared by the shell and tools.
// It knows nothing about the shell's state.
package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/theme"
)

// Renderer owns the text shaper and material theme for one window.
type Renderer struct {
	Material *material.Theme
	Theme    *theme.Theme
}

// New creates the renderer. Text is laid out with the bundled Go fonts so the
// app has no runtime font dependency.
func New(t *theme.Theme) *Renderer {
	mt := material.NewTheme()
	mt.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	mt.TextSize = t.Type.Body
	mt.Palette = material.Palette{
		Bg:         t.Palette.Bg,
		Fg:         t.Palette.Fg,
		ContrastBg: t.Palette.Accent,
		ContrastFg: t.Palette.AccentFg,
	}
	return &Renderer{Material: mt, Theme: t}
}

// SetTheme swaps the palette without rebuilding the shaper (and its cache).
func (r *Renderer) SetTheme(t *theme.Theme) {
	r.Theme = t
	r.Material.TextSize = t.Type.Body
	r.Material.Palette = material.Palette{
		Bg:         t.Palette.Bg,
		Fg:         t.Palette.Fg,
		ContrastBg: t.Palette.Accent,
		ContrastFg: t.Palette.AccentFg,
	}
}

// Face returns the proportional or monospaced Go face.
func Face(mono bool) font.Font {
	if mono {
		return font.Font{Typeface: "Go Mono"}
	}
	return font.Font{Typeface: "Go"}
}

// Label lays out one line of text, truncated rather than wrapped.
func (r *Renderer) Label(gtx layout.Context, txt string, size unit.Sp, col color.NRGBA, mono bool) layout.Dimensions {
	l := material.Label(r.Material, size, txt)
	l.Color = col
	l.Font = Face(mono)
	l.MaxLines = 1
	l.Truncator = "…"
	return l.Layout(gtx)
}

// LabelMax is Label with an explicit line limit. A limit of zero wraps freely.
func (r *Renderer) LabelMax(gtx layout.Context, txt string, size unit.Sp, col color.NRGBA, mono bool, max int) layout.Dimensions {
	l := material.Label(r.Material, size, txt)
	l.Color = col
	l.Font = Face(mono)
	l.MaxLines = max
	l.Truncator = "…"
	return l.Layout(gtx)
}

// Measure returns the width and height of one line of text without drawing it.
func (r *Renderer) Measure(gtx layout.Context, txt string, size unit.Sp, mono bool) image.Point {
	m := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	d := r.Label(gtx, txt, size, color.NRGBA{A: 0xff}, mono)
	_ = m.Stop()
	return d.Size
}

// Fill paints a rectangle.
func Fill(gtx layout.Context, col color.NRGBA, rect image.Rectangle) {
	paint.FillShape(gtx.Ops, col, clip.Rect(rect).Op())
}

// RRect fills a rounded rectangle.
func RRect(gtx layout.Context, col color.NRGBA, rect image.Rectangle, radius int) {
	if radius <= 0 {
		Fill(gtx, col, rect)
		return
	}
	paint.FillShape(gtx.Ops, col, clip.RRect{
		Rect: rect,
		NE:   radius, NW: radius, SE: radius, SW: radius,
	}.Op(gtx.Ops))
}

// Border draws a one-pixel rounded border.
func Border(gtx layout.Context, col color.NRGBA, rect image.Rectangle, radius, width int) {
	if width < 1 {
		width = 1
	}
	outline := clip.RRect{
		Rect: rect,
		NE:   radius, NW: radius, SE: radius, SW: radius,
	}.Path(gtx.Ops)
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: outline, Width: float32(width)}.Op())
}

// FocusRing is the single visible focus treatment used everywhere.
func FocusRing(gtx layout.Context, col color.NRGBA, rect image.Rectangle, radius int) {
	Border(gtx, col, rect.Inset(-2), radius+2, 2)
}

// PushClip confines drawing to rect.
func PushClip(gtx layout.Context, rect image.Rectangle) clip.Stack {
	return clip.Rect(rect).Push(gtx.Ops)
}

// Ellipsis shortens s to at most n runes, appending an ellipsis when cut.
func Ellipsis(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

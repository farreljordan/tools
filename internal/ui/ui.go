// Package ui contains small drawing helpers shared by the shell and tools.
// It knows nothing about the shell's state.
package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/theme"
)

// Renderer owns the text shaper and material theme for one window.
type Renderer struct {
	Material *material.Theme
	Theme    *theme.Theme
	hoverAt  map[*widget.Clickable]time.Time // tooltip hover start per button
	motion   motion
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

// Strong is Label in the medium weight: headings, the selected item, the
// text of a primary button. Weight carries hierarchy, not capitals or colour.
func (r *Renderer) Strong(gtx layout.Context, txt string, size unit.Sp, col color.NRGBA, mono bool) layout.Dimensions {
	l := material.Label(r.Material, size, txt)
	l.Color = col
	l.Font = Face(mono)
	l.Font.Weight = font.Medium
	if mono {
		l.Font.Weight = font.Bold // Go Mono has no medium
	}
	l.MaxLines = 1
	l.Truncator = "…"
	return l.Layout(gtx)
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

// Border draws a rounded border fully inside rect. The stroke is centred on a
// path inset by half its width, so 1px borders land on whole pixels and are
// never half-clipped by a parent clip (the source of "off by one" highlights).
func Border(gtx layout.Context, col color.NRGBA, rect image.Rectangle, radius, width int) {
	if width < 1 {
		width = 1
	}
	if rect.Dx() <= width || rect.Dy() <= width {
		return
	}
	h := float32(width) / 2
	r := frect{
		x0: float32(rect.Min.X) + h, y0: float32(rect.Min.Y) + h,
		x1: float32(rect.Max.X) - h, y1: float32(rect.Max.Y) - h,
	}
	rad := float32(radius) - h
	if rad < 0 {
		rad = 0
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: rrectPath(gtx.Ops, r, rad), Width: float32(width)}.Op())
}

// Box fills a rounded rectangle and, when border has alpha, outlines it.
func Box(gtx layout.Context, rect image.Rectangle, radius int, fill, border color.NRGBA) {
	if fill.A > 0 {
		RRect(gtx, fill, rect, radius)
	}
	if border.A > 0 {
		Border(gtx, border, rect, radius, 1)
	}
}

// rrectPath builds a rounded rectangle path with float coordinates.
type frect struct{ x0, y0, x1, y1 float32 }

func rrectPath(ops *op.Ops, r frect, rad float32) clip.PathSpec {
	w, h := r.x1-r.x0, r.y1-r.y0
	if rad > w/2 {
		rad = w / 2
	}
	if rad > h/2 {
		rad = h / 2
	}
	const k = 0.5523 // cubic approximation of a quarter circle
	c := rad * k
	var p clip.Path
	p.Begin(ops)
	x0, y0, x1, y1 := r.x0, r.y0, r.x1, r.y1
	p.MoveTo(f32.Pt(x0+rad, y0))
	p.LineTo(f32.Pt(x1-rad, y0))
	p.CubeTo(f32.Pt(x1-rad+c, y0), f32.Pt(x1, y0+rad-c), f32.Pt(x1, y0+rad))
	p.LineTo(f32.Pt(x1, y1-rad))
	p.CubeTo(f32.Pt(x1, y1-rad+c), f32.Pt(x1-rad+c, y1), f32.Pt(x1-rad, y1))
	p.LineTo(f32.Pt(x0+rad, y1))
	p.CubeTo(f32.Pt(x0+rad-c, y1), f32.Pt(x0, y1-rad+c), f32.Pt(x0, y1-rad))
	p.LineTo(f32.Pt(x0, y0+rad))
	p.CubeTo(f32.Pt(x0, y0+rad-c), f32.Pt(x0+rad-c, y0), f32.Pt(x0+rad, y0))
	p.Close()
	return p.End()
}

// Mix blends a toward b by t (0..1). Used for hover/pressed tints so every
// state is derived from the palette instead of new literals.
func Mix(a, b color.NRGBA, t float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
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

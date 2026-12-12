package ui

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// CodeArea is a multi-line text editor with what Gio's editor lacks on its
// own: a draggable scrollbar and an optional line-number gutter. Every tool
// that shows a block of text (JSON Raw, Base64 input and output) uses it so
// they look and behave the same.
//
// Gio keeps the editor's scroll offset private, so the visible range is found
// with Editor.Regions (which only reports visible text) and the scrollbar
// scrolls by moving the caret.
type CodeArea struct {
	Editor widget.Editor

	sbDragging bool
	sbGrab     int
	regionBuf  []widget.Region
	lineStarts []int
	linesLen   int
	linesDirty bool
}

// CodeAreaStyle configures one CodeArea frame.
type CodeAreaStyle struct {
	LineNumbers bool
	Hint        string
	// SelectionColor overrides the theme's selection colour (e.g. to mark a
	// search match).
	SelectionColor color.NRGBA
}

// TextChanged must be called after the text changes programmatically or
// through a ChangeEvent, so line numbers are recounted.
func (c *CodeArea) TextChanged() { c.linesDirty = true }

// SetText replaces the text and resets the caret.
func (c *CodeArea) SetText(s string) {
	c.Editor.SetText(s)
	c.linesDirty = true
}

// LineStarts returns the rune offset of every line start, cached until the
// text changes.
func (c *CodeArea) LineStarts() []int {
	n := c.Editor.Len()
	if !c.linesDirty && n == c.linesLen && len(c.lineStarts) > 0 {
		return c.lineStarts
	}
	text := c.Editor.Text()
	starts := append(c.lineStarts[:0], 0)
	r := 0
	for _, ch := range text {
		r++
		if ch == '\n' {
			starts = append(starts, r)
		}
	}
	c.lineStarts, c.linesLen, c.linesDirty = starts, n, false
	return starts
}

// Visible returns the first and last visible rune and the rune count.
func (c *CodeArea) Visible() (first, last, n int) {
	n = c.Editor.Len()
	if n == 0 {
		return 0, 0, 0
	}
	buf := c.regionBuf[:0]
	// Empty ranges still report a caret-sized region, so every probe covers
	// at least one rune. first: smallest i with a visible rune in [0,i].
	first = sort.Search(n, func(i int) bool {
		buf = c.Editor.Regions(0, i+1, buf[:0])
		return len(buf) > 0
	})
	if first >= n {
		c.regionBuf = buf
		return 0, n - 1, n
	}
	// last: the rune before the smallest i > first with nothing visible in [i,n).
	i := sort.Search(n, func(i int) bool {
		if i <= first {
			return false
		}
		buf = c.Editor.Regions(i, n, buf[:0])
		return len(buf) == 0
	})
	c.regionBuf = buf
	return first, max(i-1, first), n
}

// GutterWidth fits the widest line number for lines lines.
func (r *Renderer) GutterWidth(gtx layout.Context, lines int) int {
	digits := len(strconv.Itoa(max(lines, 1)))
	w := r.Measure(gtx, strings.Repeat("0", max(digits, 2)), r.Theme.Type.Code, true).X
	return w + gtx.Dp(unit.Dp(20))
}

// CodeArea draws c filling the constraints: gutter, padded editor, scrollbar.
func (r *Renderer) CodeArea(gtx layout.Context, c *CodeArea, st CodeAreaStyle) layout.Dimensions {
	th := r.Theme
	size := gtx.Constraints.Max
	body := image.Rectangle{Max: size}
	padTop := gtx.Dp(unit.Dp(10))
	gw := 0
	left := unit.Dp(16)
	if st.LineNumbers {
		gw = r.GutterWidth(gtx, len(c.LineStarts()))
		left = unit.Dp(float32(gw)/gtx.Metric.PxPerDp + 10)
	}
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		cgtx := gtx
		cgtx.Constraints = layout.Exact(size)
		layout.Inset{Left: left, Right: unit.Dp(16), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(r.Material, &c.Editor, st.Hint)
			ed.Color = th.Palette.Fg
			ed.HintColor = th.Palette.Faint
			ed.SelectionColor = th.Palette.Selection
			if st.SelectionColor.A != 0 {
				ed.SelectionColor = st.SelectionColor
			}
			ed.TextSize = th.Type.Code
			ed.Font = Face(true)
			return ed.Layout(gtx)
		})
	}()
	if gw > 0 {
		r.codeGutter(gtx, c, body, gw, padTop)
	}
	sbW := gtx.Dp(unit.Dp(12))
	track := image.Rect(body.Max.X-sbW, gtx.Dp(unit.Dp(4)), body.Max.X, body.Max.Y-gtx.Dp(unit.Dp(4)))
	r.codeScrollbar(gtx, c, track)
	return layout.Dimensions{Size: size}
}

func (r *Renderer) codeGutter(gtx layout.Context, c *CodeArea, body image.Rectangle, gw, top int) {
	p := r.Theme.Palette
	Fill(gtx, p.BorderSoft, image.Rect(gw-1, 0, gw, body.Max.Y))
	starts := c.LineStarts()
	first, last, n := c.Visible()
	caret, _ := c.Editor.Selection()
	caretLine := sort.Search(len(starts), func(i int) bool { return starts[i] > caret }) - 1
	defer clip.Rect(body).Push(gtx.Ops).Pop()
	for k := sort.SearchInts(starts, first); k < len(starts) && starts[k] <= last+1; k++ {
		s := starts[k]
		buf := c.regionBuf[:0]
		if s < n {
			buf = c.Editor.Regions(s, s+1, buf)
		} else {
			buf = c.Editor.Regions(s, s, buf)
		}
		c.regionBuf = buf
		if len(buf) == 0 {
			continue
		}
		y := top + buf[0].Bounds.Min.Y
		if y > body.Max.Y {
			break
		}
		col := p.Faint
		if k == caretLine {
			col = p.Muted
		}
		num := strconv.Itoa(k + 1)
		w := r.Measure(gtx, num, r.Theme.Type.Code, true).X
		off := op.Offset(image.Pt(gw-gtx.Dp(unit.Dp(10))-w, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(w+1, gtx.Dp(unit.Dp(18)))}
		r.Label(lgtx, num, r.Theme.Type.Code, col, true)
		off.Pop()
	}
}

// codeScrollbar draws a draggable scrollbar. Dragging or clicking the track
// moves the caret to the matching place, which scrolls the editor there (the
// mouse wheel and trackpad scroll it directly).
func (r *Renderer) codeScrollbar(gtx layout.Context, c *CodeArea, track image.Rectangle) {
	first, last, n := c.Visible()
	if n == 0 || track.Dy() < gtx.Dp(unit.Dp(24)) || (first == 0 && last >= n-1) {
		c.sbDragging = false
		return
	}
	span := last - first + 1
	h := track.Dy()
	thumbH := max(h*span/n, gtx.Dp(unit.Dp(28)))
	thumbY := track.Min.Y + (h-thumbH)*first/max(n-span, 1)
	if thumbY+thumbH > track.Max.Y {
		thumbY = track.Max.Y - thumbH
	}
	thumb := image.Rect(track.Min.X+gtx.Dp(unit.Dp(3)), thumbY, track.Max.X-gtx.Dp(unit.Dp(3)), thumbY+thumbH)
	scrollTo := func(y int) {
		frac := float64(y-track.Min.Y) / float64(max(h-thumbH, 1))
		frac = math.Max(0, math.Min(1, frac))
		target := int(frac * float64(n-span))
		caret := target
		if target > first {
			// Moving down: put the caret at the bottom edge so the view's
			// top lands near target.
			caret = min(target+span-1, n)
		}
		c.Editor.SetCaret(caret, caret)
		gtx.Execute(op.InvalidateCmd{})
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.sbDragging, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		y := int(e.Position.Y) + track.Min.Y
		DebugPointer("scroll."+e.Kind.String(), e.Position.X, e.Position.Y, gtx.Metric.PxPerDp, "track", track, "thumb", thumb)
		switch e.Kind {
		case pointer.Press:
			c.sbDragging = true
			if y >= thumb.Min.Y && y < thumb.Max.Y {
				c.sbGrab = y - thumb.Min.Y
			} else {
				c.sbGrab = thumbH / 2
				scrollTo(y - c.sbGrab)
			}
		case pointer.Drag:
			if c.sbDragging {
				scrollTo(y - c.sbGrab)
			}
		case pointer.Release, pointer.Cancel:
			c.sbDragging = false
		}
	}
	p := r.Theme.Palette
	col := Mix(p.Border, p.Muted, 0.45)
	if c.sbDragging {
		col = p.Muted
	}
	RRect(gtx, col, thumb, thumb.Dx()/2)
	area := clip.Rect(track).Push(gtx.Ops)
	off := op.Offset(track.Min).Push(gtx.Ops)
	event.Op(gtx.Ops, &c.sbDragging)
	pointer.CursorDefault.Add(gtx.Ops)
	off.Pop()
	area.Pop()
}

package ui

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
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

	// OnChange is called after an indent/outdent changes the text
	// programmatically, so the owning tool can mark itself dirty and validate.
	OnChange func()
}

var indentWidth = 4

// SetIndentWidth configures how many spaces Tab inserts. It is global because
// every text editor in the app should indent the same way.
func SetIndentWidth(n int) {
	if n < 1 {
		n = 1
	}
	if n > 16 {
		n = 16
	}
	indentWidth = n
}

// IndentWidth reports the configured number of spaces per indent.
func IndentWidth() int { return indentWidth }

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

// handleIndent consumes Tab/Shift+Tab for the focused editor. The shell yields
// Tab to tools that call Host.CaptureTab, so this runs before the editor's own
// key handling.
func (c *CodeArea) handleIndent(gtx layout.Context) {
	if c.Editor.ReadOnly {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &c.Editor, Name: key.NameTab, Optional: key.ModShift})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if c.indent(e.Modifiers.Contain(key.ModShift)) {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

// indent adds one indent level to every selected line, or removes one with
// outdent. With no selection it edits the current line at the caret.
func (c *CodeArea) indent(outdent bool) bool {
	text := c.Editor.Text()
	start, end := c.Editor.Selection()
	reversed := start > end
	if reversed {
		start, end = end, start
	}
	startOff, endOff := runeOffset(text, start), runeOffset(text, end)
	width := indentWidth
	if width < 1 {
		width = 1
	}
	spaces := strings.Repeat(" ", width)
	apply := func(newText string, newStart, newEnd int) {
		c.Editor.SetText(newText)
		ns := utf8.RuneCountInString(newText[:newStart])
		ne := utf8.RuneCountInString(newText[:newEnd])
		if reversed {
			c.Editor.SetCaret(ne, ns)
		} else {
			c.Editor.SetCaret(ns, ne)
		}
		c.TextChanged()
		if c.OnChange != nil {
			c.OnChange()
		}
	}

	if start == end {
		if !outdent {
			apply(text[:startOff]+spaces+text[startOff:], startOff+width, startOff+width)
			return true
		}
		ls := lineStartByte(text, startOff)
		remove := leadingIndent(text, ls, width)
		if remove == 0 {
			return false
		}
		caret := start - utf8.RuneCountInString(text[ls:ls+remove])
		if lineStartRune := utf8.RuneCountInString(text[:ls]); caret < lineStartRune {
			caret = lineStartRune
		}
		newText := text[:ls] + text[ls+remove:]
		newCaret := runeOffset(newText, caret)
		apply(newText, newCaret, newCaret)
		return true
	}

	first := lineStartByte(text, startOff)
	lastByte := endOff
	// A selection that ends exactly at a line start does not include that new
	// line; this matches every normal editor.
	if lastByte > startOff && lastByte > 0 && text[lastByte-1] == '\n' {
		lastByte--
	}
	lastEnd := lineEndByte(text, lastByte)
	var starts []int
	for pos := first; ; {
		starts = append(starts, pos)
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			break
		}
		pos += nl + 1
		if pos > lastEnd {
			break
		}
	}
	type edit struct {
		pos, del int
		ins      string
	}
	var edits []edit
	for _, pos := range starts {
		if outdent {
			remove := leadingIndent(text, pos, width)
			if remove > 0 {
				edits = append(edits, edit{pos: pos, del: remove})
			}
		} else {
			edits = append(edits, edit{pos: pos, ins: spaces})
		}
	}
	if len(edits) == 0 {
		return false
	}
	mapOff := func(off int) int {
		shift := 0
		for _, e := range edits {
			if e.pos >= off {
				break
			}
			if off < e.pos+e.del {
				return e.pos + shift
			}
			shift += len(e.ins) - e.del
		}
		return off + shift
	}
	newStart, newEnd := mapOff(startOff), mapOff(endOff)
	var b strings.Builder
	b.Grow(len(text) + len(edits)*width)
	last := 0
	for _, e := range edits {
		b.WriteString(text[last:e.pos])
		b.WriteString(e.ins)
		last = e.pos + e.del
	}
	b.WriteString(text[last:])
	newText := b.String()
	newStart = min(newStart, len(newText))
	newEnd = min(newEnd, len(newText))
	apply(newText, newStart, newEnd)
	return true
}

func runeOffset(s string, r int) int {
	for i := range s {
		if r == 0 {
			return i
		}
		r--
	}
	return len(s)
}

func lineStartByte(s string, off int) int {
	if off > len(s) {
		off = len(s)
	}
	for off > 0 && s[off-1] != '\n' {
		off--
	}
	return off
}

func lineEndByte(s string, off int) int {
	if off > len(s) {
		off = len(s)
	}
	for off < len(s) && s[off] != '\n' {
		off++
	}
	return off
}

// leadingIndent reports how many bytes of one indent level start at pos.
func leadingIndent(s string, pos, width int) int {
	n := 0
	for n < width && pos+n < len(s) && s[pos+n] == ' ' {
		n++
	}
	if n == 0 && pos < len(s) && s[pos] == '\t' {
		return 1
	}
	return n
}

// CodeArea draws c filling the constraints: gutter, padded editor, scrollbar.
func (r *Renderer) CodeArea(gtx layout.Context, c *CodeArea, st CodeAreaStyle) layout.Dimensions {
	c.handleIndent(gtx)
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

// visibleLines reports the zero-based first and last line that have at least
// one visible rune, the number of lines in that span, and the total line
// count. A scrollbar measured in runes drifts on documents with long lines;
// lines are the unit a reader perceives.
func (c *CodeArea) visibleLines() (first, last, span, total int) {
	starts := c.LineStarts()
	total = len(starts)
	firstRune, lastRune, n := c.Visible()
	if n == 0 || total == 0 {
		return 0, 0, 0, total
	}
	first = sort.Search(total, func(i int) bool { return starts[i] > firstRune }) - 1
	if first < 0 {
		first = 0
	}
	last = sort.Search(total, func(i int) bool { return starts[i] > lastRune }) - 1
	last = min(max(last, first), total-1)
	return first, last, last - first + 1, total
}

// codeScrollbar draws a draggable scrollbar. Dragging or clicking the track
// moves the caret to the matching place, which scrolls the editor there (the
// mouse wheel and trackpad scroll it directly).
//
// Gio delivers pointer events in the coordinate space of the clip area that
// registered the tag, which here is exactly track's space. Do not add
// track.Min: doing that shifts every click by the top padding and the thumb
// visibly lags the cursor.
func (r *Renderer) codeScrollbar(gtx layout.Context, c *CodeArea, track image.Rectangle) {
	starts := c.LineStarts()
	firstLine, lastLine, lineSpan, total := c.visibleLines()
	firstRune, lastRune, n := c.Visible()
	if n == 0 || total == 0 || track.Dy() < gtx.Dp(unit.Dp(24)) {
		c.sbDragging = false
		return
	}
	if firstRune == 0 && lastRune >= n-1 {
		c.sbDragging = false
		return
	}
	// Line-based geometry is the readable unit for normal files. A minified
	// document (or one very long wrapped line) has almost no source lines, so
	// fall back to runes: otherwise the scrollbar is hidden even though the
	// wrapped text spans many screens.
	useRunes := total <= 1 || (firstLine == 0 && lastLine >= total-1)
	units, firstUnit, span := total, firstLine, lineSpan
	if useRunes {
		units, firstUnit, span = n, firstRune, lastRune-firstRune+1
	}
	h := track.Dy()
	thumbH := max(h*span/units, gtx.Dp(unit.Dp(28)))
	thumbY := track.Min.Y
	if scrollable := units - span; scrollable > 0 {
		thumbY += (h - thumbH) * firstUnit / scrollable
	}
	if thumbY+thumbH > track.Max.Y {
		thumbY = track.Max.Y - thumbH
	}
	thumb := image.Rect(track.Min.X+gtx.Dp(unit.Dp(3)), thumbY, track.Max.X-gtx.Dp(unit.Dp(3)), thumbY+thumbH)
	scrollTo := func(thumbTop int) {
		frac := float64(thumbTop-track.Min.Y) / float64(max(h-thumbH, 1))
		frac = math.Max(0, math.Min(1, frac))
		scrollable := max(units-span, 1)
		target := int(math.Round(frac * float64(scrollable)))
		target = min(max(target, 0), max(units-span, 0))
		caret := target
		if target > firstUnit {
			// Moving down: put the caret on the bottom visible unit so the
			// view's top lands near target.
			caret = min(target+span-1, units-1)
		}
		if useRunes {
			c.Editor.SetCaret(caret, caret)
		} else {
			c.Editor.SetCaret(starts[caret], starts[caret])
		}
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
		y := int(e.Position.Y)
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
	event.Op(gtx.Ops, &c.sbDragging)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()
}

// Package diffview renders the unified diff used by both the standalone Diff
// tool and the JSON Diff view. Keeping one renderer is deliberate: line kinds,
// per-character inline segments, whole-line tinting and wrapping must look and
// behave the same in both places.
package diffview

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/ui"
)

// View caches the wrapped visual rows. Long lines are split into one list row
// per visual line, so the list's scrollbar can reach the whole diff instead of
// treating a 40KB minified document as one giant, unscrollable item.
type View struct {
	rows         []visualRow
	width, charW int
	valid        bool
}

type visualRow struct {
	kind   textdiff.Kind
	lineNo int
	segs   []rseg
	first  bool
}

// Invalidate forces the next Layout to rebuild the wrapped rows. Callers call
// it when the diff lines change.
func (v *View) Invalidate() { v.valid = false }

// Layout draws lines in list. width is the full row width including the
// gutter. Only the caller decides which lines to show (context and hunks);
// this package never filters them.
func (v *View) Layout(gtx layout.Context, r *ui.Renderer, th *theme.Theme, list *widget.List, lines []textdiff.Line, width int) layout.Dimensions {
	charW := r.Measure(gtx, "0", th.Type.Code, true).X
	if charW <= 0 {
		charW = gtx.Dp(unit.Dp(8))
	}
	if !v.valid || v.width != width || v.charW != charW {
		v.build(gtx, th, lines, width, charW)
		v.width, v.charW, v.valid = width, charW, true
	}
	return r.List(gtx, list, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
		return drawRow(gtx, r, th, v.rows[i], width)
	})
}

func (v *View) build(gtx layout.Context, th *theme.Theme, lines []textdiff.Line, width, charW int) {
	numW := gtx.Dp(unit.Dp(34))
	markW := gtx.Dp(unit.Dp(18))
	bodyW := max(width-numW-markW, 1)
	v.rows = v.rows[:0]
	oldNo, newNo := 0, 0
	for _, l := range lines {
		lineNo := newNo
		switch l.Kind {
		case textdiff.Delete:
			oldNo++
			lineNo = oldNo
		case textdiff.Insert:
			newNo++
			lineNo = newNo
		default:
			oldNo++
			newNo++
			lineNo = newNo
		}
		segs := lineSegments(l)
		wrapped := wrapSegs(gtx, segs, bodyW, charW)
		if len(wrapped) == 0 {
			wrapped = [][]rseg{{{text: " "}}}
		}
		for i, row := range wrapped {
			v.rows = append(v.rows, visualRow{kind: l.Kind, lineNo: lineNo, segs: row, first: i == 0})
		}
	}
}

func drawRow(gtx layout.Context, r *ui.Renderer, th *theme.Theme, row visualRow, width int) layout.Dimensions {
	numW := gtx.Dp(unit.Dp(34))
	markW := gtx.Dp(unit.Dp(18))
	gutter := numW + markW
	lineH := gtx.Dp(unit.Dp(19))
	bg, mark, glyph := lineStyle(th, row.kind)
	if bg.A != 0 {
		ui.Fill(gtx, bg, image.Rect(0, 0, width, lineH))
	}
	// The line number and +/- marker are only on the first visual row of a
	// logical line; continuation rows stay blank in the gutter.
	if row.first {
		rectLayout(gtx, image.Rect(0, 0, numW, lineH), func(gtx layout.Context) layout.Dimensions {
			if row.lineNo <= 0 {
				return layout.Dimensions{Size: image.Pt(numW, lineH)}
			}
			return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
				return r.Label(gtx, strconv.Itoa(row.lineNo), th.Type.Micro, th.Palette.Faint, true)
			})
		})
		rectLayout(gtx, image.Rect(numW, 0, gutter, lineH), func(gtx layout.Context) layout.Dimensions {
			return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
				return r.Label(gtx, glyph, th.Type.Code, mark, true)
			})
		})
	}
	// The body starts after the gutter; drawing it from 0 painted text and
	// change highlights over the line numbers and +/- marks.
	x := gutter
	for _, seg := range row.segs {
		if seg.changed && bg.A != 0 {
			ui.Fill(gtx, ui.Mix(bg, mark, 0.22), image.Rect(x, 0, x+seg.w, lineH))
		}
		fg := th.Palette.Fg
		if seg.changed {
			fg = mark
		}
		if seg.text != "" {
			off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Constraints{Max: image.Pt(max(seg.w, 1), lineH)}
			r.Label(cgtx, seg.text, th.Type.Code, fg, true)
			off.Pop()
		}
		x += seg.w
	}
	return layout.Dimensions{Size: image.Pt(width, lineH)}
}

func lineSegments(l textdiff.Line) []textdiff.Seg {
	var segs []textdiff.Seg
	switch l.Kind {
	case textdiff.Delete:
		segs = l.Del
	case textdiff.Insert:
		segs = l.Ins
	default:
		segs = []textdiff.Seg{{Text: l.Text}}
	}
	// A changed line without an inline pair (e.g. a block replaced after the
	// diff algorithm gives up) is still meaningful: tint all of it.
	if l.Kind != textdiff.Context && len(segs) == 0 {
		segs = []textdiff.Seg{{Text: l.Text, Changed: true}}
	}
	return segs
}

func lineStyle(th *theme.Theme, kind textdiff.Kind) (bg, mark color.NRGBA, glyph string) {
	switch kind {
	case textdiff.Delete:
		return th.Palette.ErrorSoft, th.Palette.Error, "−"
	case textdiff.Insert:
		return th.Palette.SuccessSoft, th.Palette.Success, "+"
	default:
		return color.NRGBA{}, th.Palette.Faint, " "
	}
}

type rseg struct {
	text    string
	changed bool
	w       int
}

// wrapSegs splits aligned segments into rows that fit bodyW, on rune
// boundaries, so per-character changes are visible even on long lines.
func wrapSegs(gtx layout.Context, segs []textdiff.Seg, bodyW, charW int) [][]rseg {
	if bodyW <= 0 {
		return nil
	}
	if charW <= 0 {
		charW = gtx.Dp(unit.Dp(8))
	}
	var rows [][]rseg
	cur := 0
	var row []rseg
	flush := func() {
		if len(row) > 0 {
			rows = append(rows, row)
			row = nil
		}
	}
	for _, seg := range segs {
		rs := []rune(seg.Text)
		for len(rs) > 0 {
			avail := (bodyW - cur) / charW
			if avail < 1 {
				if cur > 0 {
					flush()
					cur = 0
					continue
				}
				avail = 1 // a pane narrower than one character still progresses
			}
			n := min(len(rs), avail)
			chunk := string(rs[:n])
			rs = rs[n:]
			w := n * charW
			row = append(row, rseg{chunk, seg.Changed, w})
			cur += w
			if cur >= bodyW {
				flush()
				cur = 0
			}
		}
	}
	flush()
	return rows
}

func rectLayout(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	return w(gtx)
}

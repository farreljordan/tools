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

// Layout draws lines in list. width is the full row width including the
// gutter. Only the caller decides which lines to show (context and hunks);
// this package never filters them.
func Layout(gtx layout.Context, r *ui.Renderer, th *theme.Theme, list *widget.List, lines []textdiff.Line, width int) layout.Dimensions {
	// Measure the monospace advance once per frame, not once per visible row;
	// dragging a splitter re-lays out the diff continuously.
	charW := r.Measure(gtx, "0", th.Type.Code, true).X
	if charW <= 0 {
		charW = gtx.Dp(unit.Dp(8))
	}
	nums := make([]int, len(lines))
	oldNo, newNo := 0, 0
	for i, l := range lines {
		switch l.Kind {
		case textdiff.Delete:
			oldNo++
			nums[i] = oldNo
		case textdiff.Insert:
			newNo++
			nums[i] = newNo
		default:
			oldNo++
			newNo++
			nums[i] = newNo
		}
	}
	return r.List(gtx, list, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
		return row(gtx, r, th, lines[i], nums[i], width, charW)
	})
}

// Row draws one diff line. Delete/Insert lines are tinted end to end and their
// changed characters get a stronger tint, so a one-character edit is visible
// without losing the line-level red/green cue.
func Row(gtx layout.Context, r *ui.Renderer, th *theme.Theme, l textdiff.Line, width int) layout.Dimensions {
	charW := r.Measure(gtx, "0", th.Type.Code, true).X
	if charW <= 0 {
		charW = gtx.Dp(unit.Dp(8))
	}
	return row(gtx, r, th, l, 0, width, charW)
}

func row(gtx layout.Context, r *ui.Renderer, th *theme.Theme, l textdiff.Line, lineNo, width, charW int) layout.Dimensions {
	numW := gtx.Dp(unit.Dp(34))
	markW := gtx.Dp(unit.Dp(18))
	gutter := numW + markW
	bodyW := max(width-gutter, 1)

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
	rows := wrapSegs(gtx, segs, bodyW, charW)
	if len(rows) == 0 {
		rows = [][]rseg{{{text: " "}}}
	}
	lineH := gtx.Dp(unit.Dp(19))
	rowH := lineH * len(rows)

	bg, mark, glyph := lineStyle(th, l.Kind)
	if bg.A != 0 {
		ui.Fill(gtx, bg, image.Rect(0, 0, width, rowH))
	}
	// Line number, then the +/- marker. Keeping them separate makes the
	// number easy to scan while the marker still reads like a unified diff.
	rectLayout(gtx, image.Rect(0, 0, numW, lineH), func(gtx layout.Context) layout.Dimensions {
		if lineNo <= 0 {
			return layout.Dimensions{Size: image.Pt(numW, lineH)}
		}
		return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
			return r.Label(gtx, strconv.Itoa(lineNo), th.Type.Micro, th.Palette.Faint, true)
		})
	})
	rectLayout(gtx, image.Rect(numW, 0, gutter, lineH), func(gtx layout.Context) layout.Dimensions {
		return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
			return r.Label(gtx, glyph, th.Type.Code, mark, true)
		})
	})
	rectLayout(gtx, image.Rect(gutter, 0, width, rowH), func(gtx layout.Context) layout.Dimensions {
		for ri, row := range rows {
			y := ri * lineH
			x := 0
			for _, seg := range row {
				w := seg.w
				if seg.changed && bg.A != 0 {
					// Stronger tint over the line tint: the character is the
					// thing that actually changed.
					ui.Fill(gtx, ui.Mix(bg, mark, 0.22), image.Rect(x, y, x+w, y+lineH))
				}
				fg := th.Palette.Fg
				if seg.changed {
					fg = mark
				}
				if seg.text != "" {
					off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					cgtx := gtx
					cgtx.Constraints = layout.Constraints{Max: image.Pt(max(w, 1), lineH)}
					r.Label(cgtx, seg.text, th.Type.Code, fg, true)
					off.Pop()
				}
				x += w
			}
		}
		return layout.Dimensions{Size: image.Pt(bodyW, rowH)}
	})
	return layout.Dimensions{Size: image.Pt(width, rowH)}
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

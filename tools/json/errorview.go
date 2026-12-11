package json

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

func (t *Tool) errorBanner(gtx layout.Context, env tool.Env, d *Document, err error) {
	th := env.Theme
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Error, image.Rect(0, 0, gtx.Dp(3), rect.Max.Y))
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, rect.Max.Y-1, rect.Max.X, rect.Max.Y))

	off, msg := parseOff(err)
	data := d.Data()
	line, col, start, end := LineCol(data, off)
	if col < 1 {
		col = 1
	}
	lineText, prefix := windowLine(data, start, end, col)

	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(14), Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("Invalid JSON  ·  line %d, column %d", line, col), th.Type.Body, th.Palette.Error, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, msg, th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.codeLine(gtx, env, line, lineText, prefix, th.Palette.Error)
			}),
		)
	})
}

// windowLine bounds the excerpt and returns the text before the bad column.
func windowLine(data []byte, start, end, col int) (line, prefix string) {
	if start < 0 || start > len(data) {
		return "", ""
	}
	if end > len(data) {
		end = len(data)
	}
	raw := string(data[start:end])
	idx := col - 1
	if idx < 0 {
		idx = 0
	}
	if idx > len(raw) {
		idx = len(raw)
	}
	if idx > 90 {
		skip := idx - 60
		raw = "…" + raw[skip:]
		idx -= skip
	}
	if len(raw) > 120 {
		raw = raw[:120]
	}
	if idx > len(raw) {
		idx = len(raw)
	}
	raw = string(bytes.ReplaceAll([]byte(raw), []byte("\t"), []byte("    ")))
	return raw, raw[:min(idx, len(raw))]
}

func (t *Tool) codeLine(gtx layout.Context, env tool.Env, line int, text, prefix string, col color.NRGBA) layout.Dimensions {
	th := env.Theme
	num := strconv.Itoa(line)
	numW := env.UI.Measure(gtx, "000", th.Type.Code, true).X
	px := numW + gtx.Dp(10) + env.UI.Measure(gtx, prefix, th.Type.Code, true).X
	cw := env.UI.Measure(gtx, "M", th.Type.Code, true).X
	ui.Fill(gtx, color.NRGBA{R: col.R, G: col.G, B: col.B, A: 0x55}, image.Rect(px, 0, px+cw+1, gtx.Dp(18)))

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = numW
			gtx.Constraints.Max.X = numW
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, num, th.Type.Code, th.Palette.Faint, true)
			})
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, text, th.Type.Code, th.Palette.String, true)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, "  ┃", th.Type.Code, col, true)
		}),
	)
}

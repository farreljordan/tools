package json

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// Diff shows the exact change between the document as it was (the saved /
// pasted base) and now, as a git-review-style unified diff. It can show the
// pretty-printed JSON or, more usefully for escaped config, the escaped string
// that Copy will actually produce.

const maxDiffBytes = 8 << 20

type diffKind int8

const (
	diffCtx diffKind = iota
	diffDel
	diffAdd
)

type diffLine struct {
	kind diffKind
	text string
}

func (t *Tool) diffBeforeAfter(d *Document) ([]byte, []byte) {
	base := d.Base()
	cur := d.Data()
	if len(base) > maxDiffBytes || len(cur) > maxDiffBytes {
		return base, cur
	}
	if t.diffEscaped {
		a, err := escapeString(base)
		if err != nil {
			a = base
		}
		b, err := escapeString(cur)
		if err != nil {
			b = cur
		}
		return a, b
	}
	var a, b bytes.Buffer
	if json.Indent(&a, base, "", "  ") != nil {
		a.Reset()
		a.Write(base)
	}
	if json.Indent(&b, cur, "", "  ") != nil {
		b.Reset()
		b.Write(cur)
	}
	return a.Bytes(), b.Bytes()
}

func splitLines(s string) []string {
	lines := strings.Split(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

func unifiedDiff(a, b []byte) []diffLine {
	al, bl := splitLines(string(a)), splitLines(string(b))
	pre := 0
	for pre < len(al) && pre < len(bl) && al[pre] == bl[pre] {
		pre++
	}
	suf := 0
	for suf < len(al)-pre && suf < len(bl)-pre && al[len(al)-1-suf] == bl[len(bl)-1-suf] {
		suf++
	}
	midA := al[pre : len(al)-suf]
	midB := bl[pre : len(bl)-suf]

	var out []diffLine
	for i := 0; i < pre; i++ {
		out = append(out, diffLine{diffCtx, al[i]})
	}
	out = append(out, diffMiddle(midA, midB)...)
	for i := len(al) - suf; i < len(al); i++ {
		out = append(out, diffLine{diffCtx, al[i]})
	}
	return out
}

// diffMiddle is a longest-common-subsequence diff. It gives up on pathological
// inputs and emits a whole-block replace instead.
func diffMiddle(a, b []string) []diffLine {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	if len(a) == 0 {
		out := make([]diffLine, 0, len(b))
		for _, s := range b {
			out = append(out, diffLine{diffAdd, s})
		}
		return out
	}
	if len(b) == 0 {
		out := make([]diffLine, 0, len(a))
		for _, s := range a {
			out = append(out, diffLine{diffDel, s})
		}
		return out
	}
	if len(a)*len(b) > 1_000_000 {
		out := make([]diffLine, 0, len(a)+len(b))
		for _, s := range a {
			out = append(out, diffLine{diffDel, s})
		}
		for _, s := range b {
			out = append(out, diffLine{diffAdd, s})
		}
		return out
	}
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	var rev []diffLine
	i, j := len(a), len(b)
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && a[i-1] == b[j-1]:
			rev = append(rev, diffLine{diffCtx, a[i-1]})
			i--
			j--
		case i > 0 && (j == 0 || dp[i-1][j] >= dp[i][j-1]):
			rev = append(rev, diffLine{diffDel, a[i-1]})
			i--
		default:
			rev = append(rev, diffLine{diffAdd, b[j-1]})
			j--
		}
	}
	out := make([]diffLine, 0, len(rev))
	for k := len(rev) - 1; k >= 0; k-- {
		out = append(out, rev[k])
	}
	return out
}

func (t *Tool) computeDiff() []diffLine {
	d := t.Active()
	if d == nil {
		return nil
	}
	a, b := t.diffBeforeAfter(d)
	if len(a) > maxDiffBytes || len(b) > maxDiffBytes {
		return []diffLine{{diffCtx, "Diff is limited to 8MB per side."}}
	}
	return unifiedDiff(a, b)
}

func (t *Tool) diffPane(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	lines := t.computeDiff()
	headH := gtx.Dp(unit.Dp(42))
	ui.Fill(gtx, th.Palette.Panel, image.Rect(0, 0, gtx.Constraints.Max.X, headH))
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, headH-1, gtx.Constraints.Max.X, headH))
	ui.CenterRow(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, headH), unit.Dp(14), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				added, removed := 0, 0
				for _, l := range lines {
					switch l.kind {
					case diffAdd:
						added++
					case diffDel:
						removed++
					}
				}
				return env.UI.Label(gtx, fmt.Sprintf("Diff · vs saved · +%d −%d", added, removed), th.Type.Body, th.Palette.Fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.btn("diff.json").Clicked(gtx) {
					t.diffEscaped = false
				}
				for t.btn("diff.escaped").Clicked(gtx) {
					t.diffEscaped = true
				}
				active := 1
				if !t.diffEscaped {
					active = 0
				}
				return env.UI.Segmented(gtx, ui.ControlCompactH, 0, active,
					ui.Segment{Label: "JSON", Click: t.btn("diff.json")},
					ui.Segment{Label: "Escaped", Click: t.btn("diff.escaped")},
				)
			}),
		)
	})
	body := image.Rect(0, headH, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if len(lines) == 0 {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "No changes since the last save or paste.", th.Type.Body, th.Palette.Muted, false)
			})
		})
		return
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return env.UI.List(gtx, &t.diffList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
			return t.diffRow(gtx, env, lines[i], body.Dx())
		})
	})
}

func (t *Tool) diffRow(gtx layout.Context, env tool.Env, l diffLine, width int) layout.Dimensions {
	th := env.Theme
	gutter := gtx.Dp(unit.Dp(30))
	bg := color.NRGBA{}
	fg := th.Palette.Fg
	mark := th.Palette.Faint
	switch l.kind {
	case diffDel:
		bg, mark = th.Palette.ErrorSoft, th.Palette.Error
	case diffAdd:
		bg, mark = th.Palette.SuccessSoft, th.Palette.Success
	}
	glyph := " "
	if l.kind == diffDel {
		glyph = "−"
	} else if l.kind == diffAdd {
		glyph = "+"
	}
	text := l.text
	if text == "" {
		text = " "
	}
	bodyW := width - gutter
	meas := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(bodyW, 1<<24)}
	bd := env.UI.LabelMax(cgtx, text, th.Type.Code, fg, true, 0)
	call := meas.Stop()
	h := max(bd.Size.Y, gtx.Dp(unit.Dp(18)))
	rowH := h + gtx.Dp(unit.Dp(2))
	if bg.A != 0 {
		ui.Fill(gtx, bg, image.Rect(0, 0, width, rowH))
	}
	rectLayout(gtx, image.Rect(0, 0, gutter, rowH), func(gtx layout.Context) layout.Dimensions {
		return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, glyph, th.Type.Code, mark, true)
		})
	})
	rectLayout(gtx, image.Rect(gutter, 0, width, rowH), func(gtx layout.Context) layout.Dimensions {
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(bodyW, rowH)}
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(bodyW, rowH)}
	})
	return layout.Dimensions{Size: image.Pt(width, rowH)}
}

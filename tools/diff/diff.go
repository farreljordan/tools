// Package diff is the standalone text diff tool: two panes and a unified,
// git-review style diff of their contents.
package diff

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type Tool struct {
	a ui.CodeArea
	b ui.CodeArea

	clicks map[string]*widget.Clickable
	host   tool.Host

	lineNums bool

	cacheA, cacheB string
	lines          []textdiff.Line
	diffList       widget.List
}

func New() *Tool {
	t := &Tool{}
	t.a.TextChanged()
	t.b.TextChanged()
	return t
}

func (t *Tool) ID() string   { return "diff" }
func (t *Tool) Name() string { return "Diff" }
func (t *Tool) Hint() string { return "Compare two texts line by line" }
func (t *Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "≠"}
}

func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return t.layout(gtx, env) }
}

func (t *Tool) btn(id string) *widget.Clickable {
	if t.clicks == nil {
		t.clicks = map[string]*widget.Clickable{}
	}
	c, ok := t.clicks[id]
	if !ok {
		c = new(widget.Clickable)
		t.clicks[id] = c
	}
	return c
}

func (t *Tool) notify(msg string, l ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, l)
	}
}

func (t *Tool) refresh() {
	a, b := t.a.Editor.Text(), t.b.Editor.Text()
	if a == t.cacheA && b == t.cacheB {
		return
	}
	t.cacheA, t.cacheB = a, b
	t.lines = textdiff.UnifiedInline(a, b)
	t.diffList.Position = layout.Position{}
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if env.Active && !gtx.Focused(&t.a.Editor) && !gtx.Focused(&t.b.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.a.Editor})
	}
	t.refresh()
	th := env.Theme
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})

	barH := gtx.Dp(ui.ToolbarH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	sH := gtx.Dp(ui.StatusH)
	body := image.Rect(0, barH, W, H-sH)
	if body.Dy() > 0 {
		inputsH := body.Dy() / 2
		if inputsH > gtx.Dp(unit.Dp(120)) {
			half := W / 2
			t.pane(gtx, env, image.Rect(0, body.Min.Y, half, body.Min.Y+inputsH), &t.a, "A", "First text")
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(half, body.Min.Y, half+1, body.Min.Y+inputsH))
			t.pane(gtx, env, image.Rect(half, body.Min.Y, W, body.Min.Y+inputsH), &t.b, "B", "Second text")
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, body.Min.Y+inputsH, W, body.Min.Y+inputsH+1))
			t.diffPane(gtx, env, image.Rect(0, body.Min.Y+inputsH+1, W, body.Max.Y))
		} else {
			t.diffPane(gtx, env, body)
		}
	}
	t.statusBar(gtx, env, image.Rect(0, H-sH, W, H))
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (t *Tool) pane(gtx layout.Context, env tool.Env, rect image.Rectangle, area *ui.CodeArea, label, hint string) {
	th := env.Theme
	stripH := gtx.Dp(ui.StripH)
	env.UI.Strip(gtx, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+stripH), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("%d chars", area.Editor.Len()), th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
	body := image.Rect(rect.Min.X, rect.Min.Y+stripH, rect.Max.X, rect.Max.Y)
	if body.Dy() <= 0 {
		return
	}
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		return env.UI.CodeArea(gtx, area, ui.CodeAreaStyle{LineNumbers: t.lineNums, Hint: hint})
	})
}

func (t *Tool) diffPane(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	added, removed := 0, 0
	for _, l := range t.lines {
		switch l.Kind {
		case textdiff.Insert:
			added++
		case textdiff.Delete:
			removed++
		}
	}
	headH := gtx.Dp(unit.Dp(34))
	env.UI.Strip(gtx, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+headH), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "Diff", th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("+%d −%d", added, removed), th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
	body := image.Rect(rect.Min.X, rect.Min.Y+headH, rect.Max.X, rect.Max.Y)
	if body.Dy() <= 0 {
		return
	}
	if len(t.lines) == 0 {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "The two texts are identical.", th.Type.Body, th.Palette.Muted, false)
			})
		})
		return
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return env.UI.List(gtx, &t.diffList, len(t.lines), func(gtx layout.Context, i int) layout.Dimensions {
			return t.diffRow(gtx, env, t.lines[i], body.Dx())
		})
	})
}

func (t *Tool) diffRow(gtx layout.Context, env tool.Env, l textdiff.Line, width int) layout.Dimensions {
	th := env.Theme
	gutter := gtx.Dp(unit.Dp(30))
	bodyW := width - gutter

	var segs []textdiff.Seg
	kind := textdiff.Context
	switch l.Kind {
	case textdiff.Delete:
		kind = textdiff.Delete
		segs = l.Del
	case textdiff.Insert:
		kind = textdiff.Insert
		segs = l.Ins
	default:
		segs = []textdiff.Seg{{Text: l.Text}}
	}
	// Fallback when the line had no inline pairing.
	if l.Kind != textdiff.Context && len(segs) == 0 {
		segs = []textdiff.Seg{{Text: l.Text, Changed: true}}
	}
	rows := t.wrapSegs(gtx, env, segs, bodyW)
	if len(rows) == 0 {
		rows = [][]rseg{{{text: " "}}}
	}
	lineH := gtx.Dp(unit.Dp(19))
	rowH := lineH * len(rows)

	glyph := " "
	switch l.Kind {
	case textdiff.Delete:
		glyph = "−"
	case textdiff.Insert:
		glyph = "+"
	}
	mark := th.Palette.Faint
	if l.Kind == textdiff.Delete {
		mark = th.Palette.Error
	} else if l.Kind == textdiff.Insert {
		mark = th.Palette.Success
	}
	rectLayout(gtx, image.Rect(0, 0, gutter, rowH), func(gtx layout.Context) layout.Dimensions {
		return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, glyph, th.Type.Code, mark, true)
		})
	})
	body := image.Rect(gutter, 0, width, rowH)
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		for ri, row := range rows {
			y := ri * lineH
			x := 0
			for _, seg := range row {
				w := seg.w
				// Background for changed text and for whole removed/added lines.
				bg := color.NRGBA{}
				switch {
				case seg.changed && kind == textdiff.Delete:
					bg = th.Palette.ErrorSoft
				case seg.changed && kind == textdiff.Insert:
					bg = th.Palette.SuccessSoft
				}
				if bg.A != 0 {
					ui.Fill(gtx, bg, image.Rect(x, y+1, x+w, y+lineH-1))
				}
				fg := th.Palette.Fg
				if seg.changed {
					if kind == textdiff.Delete {
						fg = th.Palette.Error
					} else if kind == textdiff.Insert {
						fg = th.Palette.Success
					}
				}
				if seg.text != "" {
					off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					cgtx := gtx
					cgtx.Constraints = layout.Constraints{Max: image.Pt(w, lineH)}
					env.UI.Label(cgtx, seg.text, th.Type.Code, fg, true)
					off.Pop()
				}
				x += w
			}
		}
		return layout.Dimensions{Size: image.Pt(bodyW, rowH)}
	})
	return layout.Dimensions{Size: image.Pt(width, rowH)}
}

type rseg struct {
	text    string
	changed bool
	w       int
}

// wrapSegs splits aligned segments into rows that fit bodyW, on rune
// boundaries, so per-character changes are visible even on long lines.
func (t *Tool) wrapSegs(gtx layout.Context, env tool.Env, segs []textdiff.Seg, bodyW int) [][]rseg {
	th := env.Theme
	charW := env.UI.Measure(gtx, "0", th.Type.Code, true).X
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
			if avail <= 0 {
				flush()
				cur = 0
				continue
			}
			n := len(rs)
			if n > avail {
				n = avail
			}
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

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u := env.UI
	for t.btn("swap").Clicked(gtx) {
		t.swap()
	}
	for t.btn("clear").Clicked(gtx) {
		t.clear()
	}
	for t.btn("copy").Clicked(gtx) {
		t.copyDiff(gtx)
	}
	for t.btn("nums").Clicked(gtx) {
		t.lineNums = !t.lineNums
	}
	compact := true
	gap := gtx.Dp(6)
	left := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, t.btn("swap"), ui.ButtonStyle{Label: "Swap", Shortcut: ui.Key("Shift+X"), Compact: compact, Icon: ui.IconSwap}),
		u.ButtonItem(gtx, 0, gap, t.btn("clear"), ui.ButtonStyle{Label: "Clear", Compact: compact, Variant: ui.BtnGhost, Icon: ui.IconClear}),
		u.ButtonItem(gtx, 0, gap, t.btn("nums"), ui.ButtonStyle{Label: "Line numbers", Compact: compact, Variant: ui.BtnGhost, Active: t.lineNums}),
	}
	right := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, t.btn("copy"), ui.ButtonStyle{Label: "Copy diff", Compact: compact, Variant: ui.BtnPrimary, Icon: ui.IconCopy}),
	}
	u.Toolbar(gtx, rect, left, right)
}

func (t *Tool) swap() {
	a := t.a.Editor.Text()
	t.a.Editor.SetText(t.b.Editor.Text())
	t.b.Editor.SetText(a)
	t.a.TextChanged()
	t.b.TextChanged()
	t.cacheA, t.cacheB = "", ""
	t.hostInvalidate()
}

func (t *Tool) clear() {
	t.a.Editor.SetText("")
	t.b.Editor.SetText("")
	t.a.TextChanged()
	t.b.TextChanged()
	t.cacheA, t.cacheB = "", ""
	t.hostInvalidate()
}

func (t *Tool) copyDiff(gtx layout.Context) {
	var sb strings.Builder
	for _, l := range t.lines {
		switch l.Kind {
		case textdiff.Delete:
			sb.WriteString("- ")
		case textdiff.Insert:
			sb.WriteString("+ ")
		default:
			sb.WriteString("  ")
		}
		sb.WriteString(l.Text)
		sb.WriteByte('\n')
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(sb.String()))})
	t.notify(fmt.Sprintf("Copied diff · %d lines", len(t.lines)), ui.LevelSuccess)
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	added, removed := 0, 0
	for _, l := range t.lines {
		switch l.Kind {
		case textdiff.Insert:
			added++
		case textdiff.Delete:
			removed++
		}
	}
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Chip(gtx, "ready", ui.LevelInfo)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("%d lines · +%d −%d", len(t.lines), added, removed), th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
}

func (t *Tool) hostInvalidate() {
	if t.host != nil {
		t.host.Invalidate()
	}
}

func rectLayout(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	return w(gtx)
}

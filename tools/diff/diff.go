// Package diff is the standalone text diff tool: two panes and a unified,
// git-review style diff of their contents.
package diff

import (
	"fmt"
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/diffview"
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
	diffView       diffview.View
}

func New() *Tool {
	t := &Tool{}
	t.a.Editor.WrapPolicy = text.WrapGraphemes
	t.b.Editor.WrapPolicy = text.WrapGraphemes
	t.a.TextChanged()
	t.b.TextChanged()
	return t
}

func (t *Tool) ID() string   { return "diff" }
func (t *Tool) Name() string { return "Diff" }
func (t *Tool) Hint() string { return "Compare two texts line by line" }
func (t *Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "±"}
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
	t.diffView.Invalidate()
	t.diffList.Position = layout.Position{}
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if t.host != nil {
		t.host.CaptureTab(env.Active)
	}
	if env.Active && !gtx.Focused(&t.a.Editor) && !gtx.Focused(&t.b.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.a.Editor})
	}
	for env.Active {
		ev, ok := gtx.Event(key.Filter{Name: "X", Required: key.ModShortcut | key.ModShift})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			t.swap()
		}
	}
	th := env.Theme
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})

	barH := gtx.Dp(ui.ToolbarH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	sH := gtx.Dp(ui.StatusH)
	body := image.Rect(0, barH, W, H-sH)
	if body.Dy() > 0 {
		inputsH := body.Dy() / 2
		diffRect := body
		if inputsH > gtx.Dp(unit.Dp(120)) {
			half := W / 2
			t.pane(gtx, env, image.Rect(0, body.Min.Y, half, body.Min.Y+inputsH), &t.a, "A", "First text")
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(half, body.Min.Y, half+1, body.Min.Y+inputsH))
			t.pane(gtx, env, image.Rect(half, body.Min.Y, W, body.Min.Y+inputsH), &t.b, "B", "Second text")
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, body.Min.Y+inputsH, W, body.Min.Y+inputsH+1))
			diffRect = image.Rect(0, body.Min.Y+inputsH+1, W, body.Max.Y)
		}
		// The panes process the current key/paste events while they lay out.
		// Refresh after them so the diff below reflects the text in this very
		// frame instead of waiting for the next input event or caret blink.
		t.refresh()
		t.diffPane(gtx, env, diffRect)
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
				if added+removed == 0 {
					return layout.Dimensions{}
				}
				return layout.Flex{Gap: gtx.Dp(8)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, fmt.Sprintf("+%d", added), th.Type.Small, th.Palette.Success, true)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, fmt.Sprintf("−%d", removed), th.Type.Small, th.Palette.Error, true)
					}),
				)
			}),
		)
	})
	body := image.Rect(rect.Min.X, rect.Min.Y+headH, rect.Max.X, rect.Max.Y)
	if body.Dy() <= 0 {
		return
	}
	if added+removed == 0 {
		msg := "The two texts are identical."
		if t.empty() {
			msg = "Type or paste into A and B. The differences show up here as you type."
		}
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, msg, th.Type.Body, th.Palette.Muted, false)
			})
		})
		return
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return t.diffView.Layout(gtx, env.UI, th, &t.diffList, t.lines, body.Dx())
	})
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
		u.Confirm(gtx, t.btn("copy"))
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
		u.ButtonItem(gtx, 0, gap, t.btn("nums"), ui.ButtonStyle{Label: "Line numbers", Compact: compact, Variant: ui.BtnGhost, Active: t.lineNums, Icon: ui.IconNumbers}),
	}
	right := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, t.btn("copy"), ui.ButtonStyle{Label: "Copy diff", Compact: compact, Variant: ui.BtnPrimary, Icon: ui.IconCopy, Disabled: t.empty()}),
	}
	u.Toolbar(gtx, rect, left, right)
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	empty := t.empty()
	return []tool.Command{
		{Label: "Copy diff", Icon: ui.IconCopy, Disabled: empty, Run: t.copyDiff},
		{Label: "Swap A and B", Shortcut: ui.Key("Shift+X"), Icon: ui.IconSwap, Disabled: empty, Run: func(layout.Context) { t.swap() }},
		{Label: "Clear both texts", Icon: ui.IconClear, Disabled: empty, Run: func(layout.Context) { t.clear() }},
		{Label: "Line numbers", Icon: ui.IconNumbers, Run: func(layout.Context) { t.lineNums = !t.lineNums }},
	}
}

// empty reports whether there is nothing to compare yet.
func (t *Tool) empty() bool { return t.a.Editor.Len() == 0 && t.b.Editor.Len() == 0 }

func (t *Tool) swap() {
	a := t.a.Editor.Text()
	t.a.Editor.SetText(t.b.Editor.Text())
	t.b.Editor.SetText(a)
	t.a.TextChanged()
	t.b.TextChanged()
	t.hostInvalidate()
}

func (t *Tool) clear() {
	t.a.Editor.SetText("")
	t.b.Editor.SetText("")
	t.a.TextChanged()
	t.b.TextChanged()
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
	same := true
	for _, l := range t.lines {
		same = same && l.Kind == textdiff.Context
	}
	label, level := "Different", ui.LevelInfo
	switch {
	case t.empty():
		label = "Nothing to compare yet"
	case same:
		label, level = "Identical", ui.LevelSuccess
	}
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Chip(gtx, label, level)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.empty() {
					return layout.Dimensions{}
				}
				return env.UI.Label(gtx, fmt.Sprintf("%d lines", len(t.lines)), th.Type.Micro, th.Palette.Faint, false)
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

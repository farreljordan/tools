package json

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/diffview"
	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// Diff shows the exact change between the document as it was (the saved /
// pasted base) and now, as a git-review-style unified diff. It can show the
// pretty-printed JSON or, more usefully for escaped config, the escaped string
// that Copy will actually produce.
//
// The line diff and the per-character inline segments come from
// internal/textdiff, and the rows are drawn by internal/diffview, the same
// renderer the standalone Diff tool uses.

const maxDiffBytes = 8 << 20

// diffCache keeps the last diff so the Diff view can be dragged/resized
// without recomputing it every frame. It keys off Document.Serial/Revision
// (never slices) because a replaced document's mmap may be unmapped while the
// view is still alive.
type diffCache struct {
	serial, revision uint64
	escaped          bool
	limited          bool
	lines            []textdiff.Line
	valid            bool
}

// diffBeforeAfter returns the bytes the diff compares. JSON mode follows the
// document exactly as it is (the Raw value), never a pretty-printed copy:
// minified input diffs as one line, multi-line input diffs line by line.
// Escaped mode is the explicit "what Copy produces" view.
func (t *Tool) diffBeforeAfter(d *Document) ([]byte, []byte) {
	base := d.Base()
	cur := d.Data()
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
	return base, cur
}

func (t *Tool) computeDiff() []textdiff.Line {
	d := t.Active()
	if d == nil {
		return nil
	}
	serial, revision := d.Serial(), d.Revision()
	if t.diffCache.valid &&
		t.diffCache.escaped == t.diffEscaped &&
		t.diffCache.serial == serial &&
		t.diffCache.revision == revision {
		return t.diffCache.lines
	}
	a, b := t.diffBeforeAfter(d)
	limited := len(a) > maxDiffBytes || len(b) > maxDiffBytes
	var lines []textdiff.Line
	if limited {
		lines = []textdiff.Line{{Kind: textdiff.Context, Text: "Diff is limited to 8MB per side."}}
	} else {
		lines = textdiff.UnifiedInline(string(a), string(b))
	}
	t.diffCache = diffCache{serial: serial, revision: revision, escaped: t.diffEscaped, limited: limited, lines: lines, valid: true}
	return lines
}

func (t *Tool) diffPane(gtx layout.Context, env tool.Env) {
	th := env.Theme
	lines := t.computeDiff()
	added, removed := 0, 0
	for _, l := range lines {
		switch l.Kind {
		case textdiff.Insert:
			added++
		case textdiff.Delete:
			removed++
		}
	}
	headH := gtx.Dp(unit.Dp(42))
	ui.Fill(gtx, th.Palette.Panel, image.Rect(0, 0, gtx.Constraints.Max.X, headH))
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, headH-1, gtx.Constraints.Max.X, headH))
	ui.CenterRow(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, headH), unit.Dp(14), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, fmt.Sprintf("Diff · vs saved · +%d -%d", added, removed), th.Type.Body, th.Palette.Fg, false)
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
					ui.Segment{Label: "Raw", Click: t.btn("diff.json")},
					ui.Segment{Label: "Escaped", Click: t.btn("diff.escaped")},
				)
			}),
		)
	})
	body := image.Rect(0, headH, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if !t.diffCache.limited && added+removed == 0 {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "No changes since the last save or paste.", th.Type.Body, th.Palette.Muted, false)
			})
		})
		return
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return diffview.Layout(gtx, env.UI, th, &t.diffList, lines, body.Dx())
	})
}

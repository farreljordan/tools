package json

import (
	"fmt"
	"image"
	"sync"

	"gioui.org/layout"
	"gioui.org/unit"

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

// diffSyncBytes is the most (both sides together) diffed on the spot. Larger
// documents are diffed on a background goroutine while the view says so, so
// any size works without freezing the window.
const diffSyncBytes = 1 << 20

// diffKey names one diff: a document version and the mode. It never holds
// slices, because a replaced document's mmap may be unmapped while the view
// is still alive.
type diffKey struct {
	serial, revision uint64
	escaped          bool
}

// diffCache keeps the last diff so the Diff view can be dragged/resized
// without recomputing it every frame.
type diffCache struct {
	diffKey
	pending bool // lines is a placeholder; the real diff is being computed
	lines   []textdiff.Line
	valid   bool
}

// diffJob is a background diff. Its goroutine fills lines/done under mu; the
// UI goroutine moves a finished job into diffCache.
type diffJob struct {
	mu    sync.Mutex
	key   diffKey
	lines []textdiff.Line
	done  bool
	live  bool
}

// diffBeforeAfter returns the bytes the diff compares. JSON mode follows the
// document exactly as it is (the Raw value), never a pretty-printed copy:
// minified input diffs as one line, multi-line input diffs line by line.
// Escaped mode is the explicit "what Copy produces" view.
func (t *Tool) diffBeforeAfter(d *Document) ([]byte, []byte) {
	return diffSides(d, t.diffEscaped)
}

func diffSides(d *Document, escaped bool) ([]byte, []byte) {
	base := d.Base()
	cur := d.Data()
	if escaped {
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
	key := diffKey{serial: d.Serial(), revision: d.Revision(), escaped: t.diffEscaped}
	if t.diffCache.valid && t.diffCache.diffKey == key && !t.diffCache.pending {
		return t.diffCache.lines
	}
	// A background diff for this version finished: show it.
	j := &t.diffJob
	j.mu.Lock()
	if j.live && j.done && j.key == key {
		t.diffCache = diffCache{diffKey: key, lines: j.lines, valid: true}
		j.live, j.lines = false, nil
		j.mu.Unlock()
		t.diffPanel.Invalidate()
		return t.diffCache.lines
	}
	running := j.live && !j.done && j.key == key
	j.mu.Unlock()

	if len(d.Base())+d.Size() <= diffSyncBytes {
		a, b := diffSides(d, key.escaped)
		t.diffCache = diffCache{diffKey: key, lines: textdiff.UnifiedInline(string(a), string(b)), valid: true}
		t.diffPanel.Invalidate()
		return t.diffCache.lines
	}
	placeholder := []textdiff.Line{{Kind: textdiff.Context, Text: "Computing diff…"}}
	if !t.diffCache.pending || t.diffCache.diffKey != key {
		t.diffCache = diffCache{diffKey: key, pending: true, lines: placeholder, valid: true}
		t.diffPanel.Invalidate()
	}
	if running || !d.retain() {
		return t.diffCache.lines
	}
	j.mu.Lock()
	j.key, j.live, j.done, j.lines = key, true, false, nil
	j.mu.Unlock()
	go func() {
		defer d.release()
		a, b := diffSides(d, key.escaped)
		lines := textdiff.UnifiedInline(string(a), string(b))
		j.mu.Lock()
		if j.live && j.key == key {
			j.lines, j.done = lines, true
		}
		j.mu.Unlock()
		t.invalidate()
	}()
	return t.diffCache.lines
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
	if !t.diffCache.pending && added+removed == 0 {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "No changes since the last save or paste.", th.Type.Body, th.Palette.Muted, false)
			})
		})
		return
	}
	rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return t.diffPanel.Layout(gtx, env.UI, th, &t.diffList, lines, body.Dx())
	})
}

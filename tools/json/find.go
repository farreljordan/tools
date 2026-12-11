package json

import (
	"context"
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

func (t *Tool) openFind(gtx layout.Context) {
	t.findOpen = true
	t.findFocus = true
	t.findEditor.SetCaret(0, t.findEditor.Len())
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeFind(gtx layout.Context) {
	t.findOpen = false
	t.findFocus = false
	t.cancelFind()
	t.findMu.Lock()
	t.findHits = nil
	t.findRender = nil
	t.findQuery = ""
	t.findDone = true
	t.findMu.Unlock()
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(t.editing)
		t.host.Invalidate()
	}
}

func (t *Tool) cancelFind() {
	t.findMu.Lock()
	if t.findCancel != nil {
		t.findCancel()
		t.findCancel = nil
	}
	t.findSeq++
	t.findMu.Unlock()
}

func (t *Tool) startFind(gtx layout.Context) {
	q := t.findEditor.Text()
	t.findMu.Lock()
	t.findQuery = q
	t.findSel = 0
	t.findDone = false
	t.findHits = nil
	t.findSeq++
	seq := t.findSeq
	t.findMu.Unlock()
	t.cancelFind()
	if q == "" {
		t.findMu.Lock()
		t.findDone = true
		t.findMu.Unlock()
		return
	}
	if t.editing {
		t.findMu.Lock()
		t.findDone = true
		t.findMu.Unlock()
		return
	}
	d := t.Active()
	if d == nil || !d.retain() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.findMu.Lock()
	t.findCancel = cancel
	seq = t.findSeq
	t.findMu.Unlock()
	lower := strings.ToLower(q)
	go func() {
		defer d.release()
		var scratch, lowerBuf []byte
		searchDocument(t, ctx, d, lower, &scratch, &lowerBuf, func(h tool.Hit) bool {
			t.findMu.Lock()
			if t.findSeq != seq || ctx.Err() != nil || len(t.findHits) >= 200 {
				t.findMu.Unlock()
				return false
			}
			t.findHits = append(t.findHits, h)
			n := len(t.findHits)
			t.findMu.Unlock()
			if t.host != nil {
				t.host.Invalidate()
			}
			return n < 200
		})
		t.findMu.Lock()
		if t.findSeq == seq {
			t.findDone = true
		}
		t.findMu.Unlock()
		if t.host != nil {
			t.host.Invalidate()
		}
	}()
}

func (t *Tool) findSnapshot() (hits []tool.Hit, sel int, done bool, query string) {
	t.findMu.Lock()
	defer t.findMu.Unlock()
	return append([]tool.Hit(nil), t.findHits...), t.findSel, t.findDone, t.findQuery
}

func (t *Tool) findHighlight() map[int]bool {
	t.findMu.Lock()
	defer t.findMu.Unlock()
	m := make(map[int]bool, len(t.findHits))
	for _, h := range t.findHits {
		m[h.Target] = true
	}
	return m
}

func (t *Tool) activateFind(h tool.Host) {
	if t.editing {
		t.findInEditorText(true)
		return
	}
	t.findMu.Lock()
	if len(t.findHits) == 0 {
		t.findMu.Unlock()
		return
	}
	if t.findSel >= len(t.findHits) {
		t.findSel = 0
	}
	h0 := t.findHits[t.findSel]
	t.findSel = (t.findSel + 1) % len(t.findHits)
	t.findMu.Unlock()
	h0.Action(h)
}

func (t *Tool) prevFind(h tool.Host) {
	if t.editing {
		t.findInEditorText(false)
		return
	}
	t.findMu.Lock()
	if len(t.findHits) > 0 {
		t.findSel = (t.findSel - 2 + len(t.findHits)) % len(t.findHits)
	}
	t.findMu.Unlock()
	t.activateFind(h)
}

func (t *Tool) findBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	hits, _, done, query := t.findSnapshot()
	count := ""
	if query != "" {
		if done {
			count = fmt.Sprintf("%d matches", len(hits))
		} else {
			count = fmt.Sprintf("%d+ …", len(hits))
		}
	}
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = rect.Dy()
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SearchIcon(gtx, th.Palette.Faint, 15)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := materialEditor(env, &t.findEditor, "Find in this file…")
				return ed.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, count, th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findPrev.Clicked(gtx) {
					t.prevFind(env.Host)
				}
				return t.findButton(gtx, env, &t.findPrev, "↑")
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findNext.Clicked(gtx) {
					t.activateFind(env.Host)
				}
				return t.findButton(gtx, env, &t.findNext, "↓")
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findClose.Clicked(gtx) {
					t.closeFind(gtx)
				}
				return t.findButton(gtx, env, &t.findClose, "×")
			}),
		)
	})
}

func (t *Tool) findButton(gtx layout.Context, env tool.Env, c *widget.Clickable, label string) layout.Dimensions {
	th := env.Theme
	sz := gtx.Dp(unit.Dp(24))
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	rect := image.Rectangle{Max: image.Pt(sz, sz)}
	if c.Hovered() {
		ui.RRect(gtx, th.Palette.PanelRaised, rect, gtx.Dp(5))
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, label, unit.Sp(14), th.Palette.Muted, false)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) handleFindKeys(gtx layout.Context) {
	if t.findFocus {
		t.findFocus = false
		gtx.Execute(key.FocusCmd{Tag: &t.findEditor})
	}
	for {
		ev, ok := t.findEditor.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			t.startFind(gtx)
		case widget.SubmitEvent:
			t.activateFind(t.host)
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: "F", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			t.closeFind(gtx)
		}
	}
}

// findInEditorText uses the editor's own text for Ctrl+F while editing.
func (t *Tool) findInEditorText(forward bool) bool {
	q := strings.ToLower(t.findEditor.Text())
	if q == "" {
		return false
	}
	text := t.editEditor.Text()
	start, _ := t.editEditor.Selection()
	hay := strings.ToLower(text)
	var idx int
	if forward {
		idx = strings.Index(hay[start:], q)
		if idx < 0 {
			idx = strings.Index(hay, q)
		}
		if idx >= 0 {
			idx += start
		}
	} else {
		idx = strings.LastIndex(hay[:start], q)
		if idx < 0 {
			idx = strings.LastIndex(hay, q)
		}
	}
	if idx < 0 {
		return false
	}
	t.editEditor.SetCaret(idx, idx+len(q))
	return true
}

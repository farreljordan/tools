package json

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// findTab is one tab's find bar.
type findTab struct {
	open  bool
	query string
}

// syncFindTab swaps the find bar when the active tab changes, whatever
// changed it (tab click, Cmd+1…9, a search jump, closing a tab): the old tab's
// bar is remembered and the new tab gets its own, searched again on its own
// bytes. A tab that never searched starts with the bar closed and empty.
func (t *Tool) syncFindTab(gtx layout.Context) {
	var id uint64
	d := t.Active()
	if d != nil && !t.startOpen {
		id = d.ID
	}
	if id == t.findTabID {
		return
	}
	if t.findTabs == nil {
		t.findTabs = map[uint64]findTab{}
	}
	if _, _, open := t.docByID(t.findTabID); open && t.findTabID != 0 {
		t.findTabs[t.findTabID] = findTab{open: t.findOpen, query: t.findEditor.Text()}
	}
	t.findTabID = id
	st := t.findTabs[id]
	wasOpen := t.findOpen
	t.cancelFind()
	t.findMu.Lock()
	t.findHits = nil
	t.findQuery = ""
	t.findSel, t.findCur, t.findTextCount = 0, 0, 0
	t.findDone = true
	t.findMu.Unlock()
	t.hlQuery = ""
	t.matchSel = [2]int{}
	t.findEditor.SetText(st.query)
	t.findOpen = id != 0 && st.open
	t.findFocus = false
	if t.findOpen && st.query != "" {
		if t.rawView && t.rawDocID != d.ID {
			t.loadRawBuffer(d)
		}
		t.startFind(gtx)
	}
	if wasOpen != t.findOpen && t.host != nil {
		t.host.CaptureKeyboard(t.findOpen || t.rawView && t.editing)
	}
	if !t.findOpen && wasOpen {
		gtx.Execute(key.FocusCmd{})
	}
	t.invalidate()
}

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
	t.hlQuery = ""
	t.findQuery = ""
	t.findDone = true
	t.findMu.Unlock()
	t.matchSel = [2]int{}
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
	t.findPaused = false
	t.findMore.Broadcast()
	t.findMu.Unlock()
}

// findPage is how many Find hits are kept before the collector pauses.
const findPage = 500

// findWantMore resumes a paused collector once the selection nears the end
// of the hits it has. Call it with findMu held.
func (t *Tool) findWantMore() {
	if !t.findPaused || t.findSel < len(t.findHits)-50 {
		return
	}
	t.findLimit = len(t.findHits) + findPage
	t.findPaused = false
	t.findMore.Broadcast()
}

func (t *Tool) startFind(gtx layout.Context) {
	q := t.findEditor.Text()
	t.findMu.Lock()
	t.findQuery = q
	t.findSel = 0
	t.findCur = 0
	t.findDone = false
	t.findHits = nil
	t.findLimit = findPage
	t.findPaused = false
	t.findTotal, t.findCounted = 0, false
	t.findSeq++
	seq := t.findSeq
	t.findMu.Unlock()
	t.cancelFind()
	if q == "" {
		t.findMu.Lock()
		t.findDone = true
		t.findMu.Unlock()
		// Drop the previous match colour immediately: an empty query has no
		// matches, and leaving the old span highlighted reads as lag.
		t.matchSel = [2]int{}
		t.invalidate()
		return
	}
	if t.rawView {
		// Raw searches the text on screen (edited, escaped or not), so the
		// count and the selection always match what is visible.
		n := strings.Count(asciiLower(t.rawArea.Editor.Text()), strings.ToLower(q))
		t.findMu.Lock()
		t.findDone = true
		t.findTextCount = n
		t.findMu.Unlock()
		// Typing more of the query keeps the current match if it still fits.
		a, b := t.rawArea.Editor.Selection()
		a = min(a, b)
		t.rawArea.Editor.SetCaret(a, a)
		t.findInEditorText(true)
		if ui.DebugEnabled() {
			slog.Info("highlight", "view", "raw", "query", q, "count", n, "selection", t.matchSel)
		}
		t.invalidate()
		return
	}
	d := t.Active()
	if d == nil || !d.retain() {
		return
	}
	if !d.retain() { // a second pin for the counting pass
		d.release()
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
		mkHit := func(start int, segs []PathSeg, title string) tool.Hit {
			return t.hit(d, start, segs, title)
		}
		searchDocument(t, ctx, d, lower, &scratch, &lowerBuf, func(h tool.Hit) bool {
			t.findMu.Lock()
			for t.findSeq == seq && ctx.Err() == nil && len(t.findHits) >= t.findLimit {
				t.findPaused = true
				t.findMore.Wait()
			}
			if t.findSeq != seq || ctx.Err() != nil {
				t.findMu.Unlock()
				return false
			}
			t.findHits = append(t.findHits, h)
			t.findMu.Unlock()
			if t.host != nil {
				t.host.Invalidate()
			}
			return true
		}, mkHit)
		t.findMu.Lock()
		if t.findSeq == seq {
			t.findDone = true
		}
		t.findMu.Unlock()
		if t.host != nil {
			t.host.Invalidate()
		}
	}()
	// Count every match without keeping them, for "3 / 14,382".
	go func() {
		defer d.release()
		var scratch, lowerBuf []byte
		n := 0
		last := time.Now()
		ok := searchDocument(t, ctx, d, lower, &scratch, &lowerBuf, func(tool.Hit) bool {
			n++
			if n%1024 == 0 && time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				t.findMu.Lock()
				live := t.findSeq == seq
				if live {
					t.findTotal = n
				}
				t.findMu.Unlock()
				if !live {
					return false
				}
				if t.host != nil {
					t.host.Invalidate()
				}
			}
			return ctx.Err() == nil
		}, func(start int, segs []PathSeg, title string) tool.Hit { return tool.Hit{} })
		t.findMu.Lock()
		if t.findSeq == seq && ok && ctx.Err() == nil {
			t.findTotal, t.findCounted = n, true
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

func (t *Tool) activateFind(h tool.Host) {
	if t.rawView {
		t.findInEditorText(true)
		return
	}
	t.findMu.Lock()
	if len(t.findHits) == 0 {
		t.findMu.Unlock()
		return
	}
	if t.findSel >= len(t.findHits) {
		if !t.findDone {
			// Past the hits collected so far: the next page is on its way.
			t.findWantMore()
			t.findMu.Unlock()
			return
		}
		t.findSel = 0
	}
	h0 := t.findHits[t.findSel]
	t.findCur = t.findSel + 1
	t.findSel++
	if t.findSel >= len(t.findHits) && t.findDone {
		t.findSel = 0 // wrap only once every match has been collected
	}
	t.findWantMore()
	t.findMu.Unlock()
	h0.Action(h)
}

func (t *Tool) prevFind(h tool.Host) {
	if t.rawView {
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
	nHits := len(hits)
	t.findMu.Lock()
	cur := t.findCur
	if t.findCounted {
		// Every match counted, even those not collected yet.
		nHits, done = t.findTotal, true
	} else if t.findTotal > nHits {
		nHits = t.findTotal
	}
	if t.rawView {
		nHits = t.findTextCount
	}
	t.findMu.Unlock()
	count := ""
	if query != "" {
		if done && cur > 0 && cur <= nHits {
			// Which match is on screen, e.g. "2 / 15".
			count = fmt.Sprintf("%d / %d", cur, nHits)
		} else if done {
			count = fmt.Sprintf("%d matches", nHits)
			if nHits == 1 {
				count = "1 match"
			}
		} else {
			count = fmt.Sprintf("%d+ …", nHits)
		}
	}
	ui.CenterRow(gtx, rect, unit.Dp(12), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SearchIcon(gtx, th.Palette.Faint, 15)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				inH := gtx.Dp(unit.Dp(26))
				inRect := image.Rect(0, 0, gtx.Constraints.Max.X, inH)
				ui.RRect(gtx, th.Palette.Bg, inRect, gtx.Dp(5))
				bc := th.Palette.Border
				if gtx.Focused(&t.findEditor) {
					bc = th.Palette.AccentText
				}
				ui.Border(gtx, bc, inRect, gtx.Dp(5), 1)
				return ui.CenterRow(gtx, inRect, unit.Dp(8), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
					ed := materialEditor(env, &t.findEditor, "Find in this file…")
					return ed.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, count, th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findPrev.Clicked(gtx) {
					t.prevFind(env.Host)
				}
				return env.UI.IconBtn(gtx, &t.findPrev, ui.IconUp, "Previous match", "", 24, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findNext.Clicked(gtx) {
					t.activateFind(env.Host)
				}
				return env.UI.IconBtn(gtx, &t.findNext, ui.IconDown, "Next match", "Enter", 24, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.findClose.Clicked(gtx) {
					t.closeFind(gtx)
				}
				return env.UI.IconBtn(gtx, &t.findClose, ui.IconClose, "Close find", "Esc", 24, false)
			}),
		)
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
	q := asciiLower(t.findEditor.Text())
	if q == "" {
		return false
	}
	// The editor speaks runes, strings speak bytes: convert both ways. ASCII
	// lowering keeps byte offsets identical between text and hay.
	text := t.rawArea.Editor.Text()
	hay := asciiLower(text)
	selStart, selEnd := t.rawArea.Editor.Selection()
	if selEnd < selStart {
		selStart, selEnd = selEnd, selStart
	}
	from := runeToByte(text, selStart)
	var idx int
	if forward {
		if selEnd > selStart {
			from = runeToByte(text, selStart+1)
		}
		idx = strings.Index(hay[from:], q)
		if idx >= 0 {
			idx += from
		} else {
			idx = strings.Index(hay, q)
		}
	} else {
		idx = strings.LastIndex(hay[:from], q)
		if idx < 0 {
			idx = strings.LastIndex(hay, q)
		}
	}
	if idx < 0 {
		// No match: clear the old span so a stale highlight cannot linger
		// while the user edits the query.
		t.matchSel = [2]int{}
		t.invalidate()
		return false
	}
	s := utf8.RuneCountInString(text[:idx])
	e := s + utf8.RuneCountInString(text[idx:idx+len(q)])
	t.rawArea.Editor.SetCaret(e, s)
	t.matchSel = [2]int{s, e}
	if ui.DebugEnabled() {
		slog.Info("highlight", "view", "raw", "query", q, "selection", t.matchSel)
	}
	n := strings.Count(hay[:idx], q) + 1
	t.findMu.Lock()
	t.findCur = n
	t.findMu.Unlock()
	// Repaint even if the selection did not move (a repeated match or a
	// programmatic SetCaret): the match colour is derived from state set in
	// this same frame, and Windows can otherwise show the old selection until
	// the next pointer/key event.
	t.invalidate()
	return true
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		b[i] = lowerByte(c)
	}
	return string(b)
}

func runeToByte(s string, r int) int {
	for i := range s {
		if r == 0 {
			return i
		}
		r--
	}
	return len(s)
}

package shell

import (
	"context"
	"fmt"
	"image"
	"log"
	"sync"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// searchPage is how many results are gathered before the search pauses.
// Scrolling (or moving the selection) near the end of the list asks for the
// next page, so every match is reachable without holding them all at once.
const searchPage = 200

type result struct {
	Tool string
	Hit  tool.Hit
}

// searchState is owned by the shell. Tools only ever see a Searcher callback.
type searchState struct {
	open bool

	editor     widget.Editor
	fieldClick widget.Clickable
	list       widget.List
	rows       []widget.Clickable
	needFocus  bool

	mu sync.Mutex
	// more wakes searchers paused at limit (a page was requested, or the
	// search was replaced or closed).
	more    *sync.Cond
	limit   int
	paused  bool
	query   string
	results []result
	done    bool
	sel     int
	// cmds are the commands matching the query, listed above the results.
	// sel counts through both. Only the UI goroutine writes it.
	cmds     []command
	cmdRows  []widget.Clickable
	seq      int
	cancel   context.CancelFunc
	started  time.Time
	firstHit time.Duration
}

func (s *searchState) init() {
	s.editor.SingleLine = true
	s.editor.Submit = true
	s.editor.InputHint = key.HintText
	s.list.Axis = layout.Vertical
	s.list.Gap = 0
	s.list.Position = layout.Position{}
	s.more = sync.NewCond(&s.mu)
}

func (a *App) openSearch(gtx layout.Context) {
	s := &a.search
	if s.open {
		return
	}
	s.open = true
	s.needFocus = true
	s.editor.SetText("")
	a.focus = focusSearch
	s.start(a, "")
}

func (a *App) closeSearch(gtx layout.Context) {
	s := &a.search
	if !s.open {
		return
	}
	s.open = false
	s.cancelLocked()
	s.mu.Lock()
	s.results = nil
	s.done = true
	s.sel = 0
	s.mu.Unlock()
	a.focus = focusContent
	a.requestContentFocus = true
	a.clearFocus = true
	a.Invalidate()
}

func (s *searchState) cancelLocked() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.seq++
	s.paused = false
	s.more.Broadcast()
	s.mu.Unlock()
}

// wantMore asks paused searchers for the next page when the list shows its
// last rows. It runs on the UI goroutine after the list is laid out.
func (s *searchState) wantMore(a *App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done || !s.paused {
		return
	}
	last := s.list.Position.First + s.list.Position.Count - len(s.cmds)
	if last < len(s.results)-20 && s.sel-len(s.cmds) < len(s.results)-20 {
		return
	}
	s.limit = len(s.results) + searchPage
	s.paused = false
	s.more.Broadcast()
	a.Invalidate()
}

// start cancels any in-flight search and fans the query out to every tool.
// It never runs a tool's work on the UI goroutine.
func (s *searchState) start(a *App, q string) {
	s.cancelLocked()
	s.mu.Lock()
	s.query = q
	s.results = nil
	s.done = false
	s.limit = searchPage
	s.paused = false
	s.sel = 0
	s.cmds = a.commands(q)
	s.started = time.Now()
	s.firstHit = 0
	s.mu.Unlock()
	a.Invalidate()

	if q == "" {
		s.mu.Lock()
		s.done = true
		s.mu.Unlock()
		return
	}

	var searchers []struct {
		name string
		s    tool.Searcher
	}
	for _, t := range a.reg.Tools() {
		if sp := t.Search(); sp != nil {
			searchers = append(searchers, struct {
				name string
				s    tool.Searcher
			}{t.Name(), sp})
		}
	}
	if len(searchers) == 0 {
		s.mu.Lock()
		s.done = true
		s.mu.Unlock()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.seq++
	seq := s.seq
	s.mu.Unlock()

	var wg sync.WaitGroup
	for _, entry := range searchers {
		entry := entry
		wg.Add(1)
		go func() {
			defer wg.Done()
			entry.s.Search(ctx, q, func(h tool.Hit) bool {
				s.mu.Lock()
				for s.seq == seq && ctx.Err() == nil && len(s.results) >= s.limit {
					// A full page is showing: wait until the user scrolls
					// to the end, or the search is replaced or closed.
					if !s.paused {
						s.paused = true
						a.Invalidate()
					}
					s.more.Wait()
				}
				if s.seq != seq || ctx.Err() != nil {
					s.mu.Unlock()
					return false
				}
				s.results = append(s.results, result{Tool: entry.name, Hit: h})
				first := s.firstHit == 0
				if first {
					s.firstHit = time.Since(s.started)
				}
				elapsed := s.firstHit
				s.mu.Unlock()
				if first && a.debug {
					log.Printf("search: %q first result in %s: %s", q, elapsed.Round(time.Microsecond), h.Detail)
				}
				a.Invalidate()
				return true
			})
		}()
	}
	go func() {
		wg.Wait()
		s.mu.Lock()
		if s.seq == seq {
			s.done = true
			if s.firstHit > 0 && a.debug {
				log.Printf("search: %q first hit in %s (%d results)", q, s.firstHit.Round(time.Microsecond), len(s.results))
			} else if s.firstHit == 0 && a.debug {
				log.Printf("search: %q no hits in %s", q, time.Since(s.started).Round(time.Millisecond))
			}
		}
		s.mu.Unlock()
		a.Invalidate()
	}()
}

func (s *searchState) snapshot() (results []result, done, paused bool, sel int, query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	results = append([]result(nil), s.results...)
	return results, s.done, s.paused, s.sel, s.query
}

func (s *searchState) move(delta int, a *App) {
	s.mu.Lock()
	n := len(s.cmds) + len(s.results)
	if n == 0 {
		s.mu.Unlock()
		return
	}
	s.sel = (s.sel + delta + n) % n
	sel := s.sel
	s.mu.Unlock()
	s.list.ScrollTo(sel)
	a.Invalidate()
}

func (s *searchState) selectTo(i int, a *App) {
	s.mu.Lock()
	n := len(s.cmds) + len(s.results)
	if n == 0 {
		s.mu.Unlock()
		return
	}
	if i >= n {
		i = n - 1
	}
	if i < 0 {
		i = 0
	}
	s.sel = i
	s.mu.Unlock()
	s.list.ScrollTo(i)
	a.Invalidate()
}

func (s *searchState) activate(a *App) {
	s.mu.Lock()
	if s.sel < 0 || s.sel >= len(s.cmds)+len(s.results) {
		s.mu.Unlock()
		return
	}
	if s.sel < len(s.cmds) {
		c := s.cmds[s.sel]
		s.mu.Unlock()
		if c.Disabled {
			return
		}
		a.closeSearch(layout.Context{})
		a.pendingRun = c.Run
		a.Invalidate()
		return
	}
	r := s.results[s.sel-len(s.cmds)].Hit
	s.mu.Unlock()
	a.closeSearch(layout.Context{})
	if r.Action != nil {
		r.Action(a)
	}
	a.focus = focusContent
	a.requestContentFocus = true
	a.Invalidate()
}

// update drains the editor and reacts to text changes. It runs on the UI
// goroutine; only result ingestion is concurrent.
func (s *searchState) update(gtx layout.Context, a *App) {
	if !s.open {
		return
	}
	if s.needFocus {
		s.needFocus = false
		gtx.Execute(key.FocusCmd{Tag: &s.editor})
	}
	for {
		ev, ok := s.editor.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			q := s.editor.Text()
			if q != s.query {
				s.start(a, q)
			}
		case widget.SubmitEvent:
			s.activate(a)
		}
	}
}

func (a *App) paletteWidth(gtx layout.Context) int {
	w := gtx.Dp(a.th.SearchWidth)
	if max := gtx.Constraints.Max.X - gtx.Dp(unit.Dp(40)); w > max {
		w = max
	}
	if w < gtx.Dp(unit.Dp(360)) {
		w = gtx.Dp(unit.Dp(360))
	}
	return w
}

// palette draws the only search UI in the app.
func (s *searchState) palette(gtx layout.Context, a *App) {
	// Scrim: dismiss only outside the palette, so result clicks stay result clicks.
	w := a.paletteWidth(gtx)
	availH := gtx.Constraints.Max.Y - gtx.Dp(unit.Dp(120))
	h := gtx.Dp(a.th.SearchHeight)
	if h > availH {
		h = availH
	}
	if h < gtx.Dp(unit.Dp(280)) {
		h = gtx.Dp(unit.Dp(280))
	}
	x := (gtx.Constraints.Max.X - w) / 2
	y := gtx.Dp(unit.Dp(72))
	panel := image.Rect(x, y, x+w, y+h)
	if a.scrimClick.Clicked(gtx, panel) {
		a.closeSearch(gtx)
		return
	}
	defer a.ui.FadeIn(gtx, s)()
	ui.Fill(gtx, a.th.Palette.Scrim, image.Rectangle{Max: gtx.Constraints.Max})

	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints.Min = image.Pt(w, h)
	gtx.Constraints.Max = image.Pt(w, h)

	box := image.Rectangle{Max: image.Pt(w, h)}
	ui.RRect(gtx, a.th.Palette.Panel, box, gtx.Dp(12))
	ui.Border(gtx, a.th.Palette.Border, box, gtx.Dp(12), 1)

	// Field.
	fieldH := gtx.Dp(unit.Dp(54))
	field := image.Rect(1, 1, w-1, fieldH)
	for s.fieldClick.Clicked(gtx) {
		s.needFocus = true
	}
	func() {
		defer clip.Rect(field).Push(gtx.Ops).Pop()
		ui.CenterRow(gtx, field, unit.Dp(16), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.SearchIcon(gtx, a.th.Palette.Muted, 19)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					ed := material.Editor(a.ui.Material, &s.editor, "Run a command, or search documents and the Library…")
					ed.Color = a.th.Palette.Fg
					ed.HintColor = a.th.Palette.Faint
					ed.SelectionColor = a.th.Palette.Selection
					ed.TextSize = a.th.Type.Medium
					ed.Font = ui.Face(false)
					return ed.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return shortcut(gtx, a.ui, a.th, "Esc")
				}),
			)
		})
	}()
	ui.Fill(gtx, a.th.Palette.BorderSoft, image.Rect(1, fieldH, w-1, fieldH+1))

	results, done, paused, sel, query := s.snapshot()

	footerH := gtx.Dp(unit.Dp(38))
	listRect := image.Rect(1, fieldH+1, w-1, h-footerH)

	// Results.
	func() {
		defer clip.Rect(listRect).Push(gtx.Ops).Pop()
		off := op.Offset(listRect.Min).Push(gtx.Ops)
		defer off.Pop()
		gtx.Constraints.Min = listRect.Size()
		gtx.Constraints.Max = listRect.Size()
		nc := len(s.cmds)
		if nc+len(results) == 0 {
			s.empty(gtx, a, done, query)
			return
		}
		if len(s.cmdRows) < nc {
			s.cmdRows = make([]widget.Clickable, nc)
		}
		if len(s.rows) < len(results) {
			s.rows = append(s.rows, make([]widget.Clickable, len(results)-len(s.rows))...)
		}
		a.ui.List(gtx, &s.list, nc+len(results), func(gtx layout.Context, i int) layout.Dimensions {
			if i < nc {
				return s.cmdRow(gtx, a, i, i == sel)
			}
			return s.row(gtx, a, results[i-nc], i-nc, i == sel)
		})
		s.wantMore(a)
	}()

	// Footer.
	footer := image.Rect(1, h-footerH, w-1, h-1)
	func() {
		defer clip.Rect(footer).Push(gtx.Ops).Pop()
		off := op.Offset(footer.Min).Push(gtx.Ops)
		defer off.Pop()
		ui.CenterRow(gtx, image.Rectangle{Max: footer.Size()}, unit.Dp(14), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
			status := ""
			if query != "" {
				if len(results) == 0 && !done {
					status = "searching…"
				} else if done {
					status = fmt.Sprintf("%d result", len(results))
					if len(results) != 1 {
						status += "s"
					}
				} else if paused {
					status = fmt.Sprintf("%d+ · scroll for more", len(results))
				} else {
					status = fmt.Sprintf("%d+ · searching…", len(results))
				}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, "↑↓ move   Enter run or open   Esc close", a.th.Type.Micro, a.th.Palette.Faint, false)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, status, a.th.Type.Micro, a.th.Palette.Faint, false)
				}),
			)
		})
	}()
}

func (s *searchState) empty(gtx layout.Context, a *App, done bool, query string) {
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = gtx.Constraints.Max.X - gtx.Dp(unit.Dp(40))
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if query == "" {
					return a.ui.SearchIcon(gtx, a.th.Palette.Faint, 28)
				}
				return a.ui.Label(gtx, "·", unit.Sp(28), a.th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				msg := "Type to find a command or search every document"
				if query != "" {
					if done {
						msg = fmt.Sprintf("No results for %q", query)
					} else {
						msg = fmt.Sprintf("Searching %q…", query)
					}
				}
				return a.ui.Label(gtx, msg, a.th.Type.Body, a.th.Palette.Muted, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if query != "" {
					return layout.Dimensions{}
				}
				names := ""
				for i, t := range a.reg.Tools() {
					if i > 0 {
						names += "  ·  "
					}
					names += t.Name()
				}
				return a.ui.Label(gtx, names, a.th.Type.Small, a.th.Palette.Faint, false)
			}),
		)
	})
}

func (s *searchState) row(gtx layout.Context, a *App, r result, i int, selected bool) layout.Dimensions {
	for s.rows[i].Clicked(gtx) {
		s.selectTo(len(s.cmds)+i, a)
		s.activate(a)
	}
	d := s.rows[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		rowH := gtx.Dp(unit.Dp(50))
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, rowH)}
		if selected {
			ui.RRect(gtx, a.th.Palette.Selection, rect, gtx.Dp(6))
		} else if s.rows[i].Hovered() {
			ui.RRect(gtx, a.th.Palette.PanelRaised, rect, gtx.Dp(6))
		}
		layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, r.Hit.Title, a.th.Type.Body, a.th.Palette.Fg, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, r.Hit.Detail, a.th.Type.Small, a.th.Palette.Muted, false)
				}),
			)
		})
		// Tool badge, right aligned.
		func() {
			ui.Region(gtx, image.Rect(0, 0, rect.Max.X-gtx.Dp(unit.Dp(14)), rowH), func(gtx layout.Context) layout.Dimensions {
				return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, r.Tool, a.th.Type.Micro, a.th.Palette.Faint, false)
				})
			})
		}()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(r.Hit.Title).Add(gtx.Ops)
		semantic.DescriptionOp(r.Tool + " · " + r.Hit.Detail).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
	return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return d
	})
}

// cmdRow draws a command: the same icon, name and shortcut as in the menus.
func (s *searchState) cmdRow(gtx layout.Context, a *App, i int, selected bool) layout.Dimensions {
	c := &s.cmdRows[i]
	cmd := s.cmds[i]
	for c.Clicked(gtx) {
		s.selectTo(i, a)
		s.activate(a)
	}
	return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(34))
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			hot := selected || c.Hovered()
			if hot && !cmd.Disabled {
				pointer.CursorPointer.Add(gtx.Ops)
			}
			a.ui.ActionLine(gtx, rect, ui.GridItem{Label: cmd.Label, Shortcut: cmd.Shortcut, Icon: cmd.Icon, Disabled: cmd.Disabled}, hot)
			semantic.ClassOp(semantic.Button).Add(gtx.Ops)
			semantic.LabelOp(cmd.Label).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			return layout.Dimensions{Size: rect.Size()}
		})
	})
}

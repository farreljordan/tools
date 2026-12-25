package json

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// Frame metrics. Every bar has a fixed height so nothing below it moves when
// state changes (errors, edits, toasts).
const (
	tabBarH  unit.Dp = 40
	toolbarH unit.Dp = 46
	statusH  unit.Dp = 28
	findH    unit.Dp = 42
	promptH  unit.Dp = 52
)

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.applyRawCheck()
	t.continueExpand()
	t.host = env.Host
	if t.host != nil {
		t.host.CaptureTab(env.Active && t.rawView && t.editing)
	}
	t.closeRetired()
	defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
	t.trackPointer(gtx)
	event.Op(gtx.Ops, &t.pasteTag)
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	// Start the drag from the edge that is actually drawn. detailW can be
	// clamped by the available width, and using the unclamped value would make
	// the first drag jump (or appear not to move at all).
	px := gtx.Metric.PxPerDp
	if px <= 0 {
		px = 1
	}
	panelNow := t.panelWidth(gtx, W)
	curDp := t.detailW
	if panelNow > 0 {
		curDp = int(float32(panelNow)/px + 0.5)
	}
	minW, maxW := t.panelBounds(gtx, W)
	t.detailSplit.Min = int(float32(minW)/px + 0.5)
	t.detailSplit.Max = min(720, int(float32(maxW)/px+0.5))
	if w, changed, ended := t.detailSplit.Update(gtx, curDp, -1); changed || ended {
		if changed {
			t.detailW = min(max(w, 200), 720)
		}
		if ended {
			if p, err := prefs.Load(); err == nil {
				p.DetailWidth = t.detailW
				_ = prefs.Save(p)
			}
		}
	}
	if env.Active {
		t.handleKeys(gtx)
	}
	t.rebuild()
	t.syncFindTab(gtx)
	d := t.Active()
	if d != nil {
		t.escapedSrc = d.EscapedSource() != nil
	}
	tabH := gtx.Dp(tabBarH)
	rectLayout(gtx, image.Rect(0, 0, W, tabH), func(gtx layout.Context) layout.Dimensions {
		t.tabsBar(gtx, env, image.Rect(0, 0, W, tabH))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	y := tabH

	if d == nil || t.startOpen {
		if t.openBar {
			barH := gtx.Dp(promptH)
			rectLayout(gtx, image.Rect(0, y, W, y+barH), func(gtx layout.Context) layout.Dimensions {
				t.pathBar(gtx, env, image.Rect(0, 0, W, barH))
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			y += barH
			if env.Active && !gtx.Focused(&t.pathEd) {
				t.pathFocus = true
			}
		}
		if body := image.Rect(0, y, W, H); body.Dy() > 0 {
			rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
				t.startPage(gtx, env)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		}
		t.pendingClose = -1
		if t.libraryOpen {
			t.libraryOverlay(gtx, env)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	if t.openBar && env.Active && !gtx.Focused(&t.pathEd) {
		t.pathFocus = true
	}
	bar := func(h unit.Dp, draw func(gtx layout.Context, rect image.Rectangle)) {
		px := gtx.Dp(h)
		rectLayout(gtx, image.Rect(0, y, W, y+px), func(gtx layout.Context) layout.Dimensions {
			draw(gtx, image.Rect(0, 0, W, px))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += px
	}
	bar(toolbarH, func(gtx layout.Context, r image.Rectangle) { t.toolbar(gtx, env, d, r) })
	if t.findOpen {
		bar(findH, func(gtx layout.Context, r image.Rectangle) { t.findBar(gtx, env, r) })
	}
	if t.renameBar {
		bar(promptH, func(gtx layout.Context, r image.Rectangle) { t.renameBarView(gtx, env, r) })
	}
	if t.deleteConfirm {
		bar(promptH, func(gtx layout.Context, r image.Rectangle) { t.deleteBarView(gtx, env, r) })
	}
	if t.openBar {
		bar(promptH, func(gtx layout.Context, r image.Rectangle) { t.pathBar(gtx, env, r) })
	}

	// A toolbar or bar click may have replaced the document (transforms swap
	// in new bytes); draw the rest of the frame from the current one.
	if nd := t.Active(); nd != nil && nd != d {
		d = nd
		t.rebuild()
	}
	sH := gtx.Dp(statusH)
	body := image.Rect(0, y, W, H-sH)
	panelW := t.panelWidth(gtx, W)
	split := W - panelW
	main := image.Rect(0, body.Min.Y, split, body.Max.Y)
	if body.Dy() > 0 {
		rectLayout(gtx, main, func(gtx layout.Context) layout.Dimensions {
			switch {
			case t.diffView:
				t.diffPane(gtx, env)
			case t.rawView:
				if t.rawDocID != d.ID {
					t.loadRawBuffer(d)
				}
				t.rawPane(gtx, env, d)
			case d.Err() != nil:
				t.invalidPane(gtx, env, d)
			default:
				ui.Fill(gtx, env.Theme.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
				layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					t.tree(gtx, env, d)
					return layout.Dimensions{Size: gtx.Constraints.Max}
				})
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		// The main pane may have applied an edit (inline tree editing
		// commits after the list is laid out): draw the rest from the new
		// document, never the retired one.
		if nd := t.Active(); nd != nil && nd != d {
			d = nd
			t.rebuild()
		}
		if panelW > 0 {
			rectLayout(gtx, image.Rect(split, body.Min.Y, W, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
				t.detail(gtx, env, d)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			ui.Fill(gtx, env.Theme.Palette.BorderSoft, image.Rect(split, body.Min.Y, split+1, body.Max.Y))
			env.UI.Splitter(gtx, &t.detailSplit, split, body.Min.Y, body.Max.Y)
		}
	}
	rectLayout(gtx, image.Rect(0, H-sH, W, H), func(gtx layout.Context) layout.Dimensions {
		t.statusBar(gtx, env, d, image.Rect(0, 0, W, sH))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	if t.pendingClose >= 0 {
		i := t.pendingClose
		t.pendingClose = -1
		t.closeDoc(i)
	}
	if t.menuOpen {
		t.menuOverlay(gtx, env)
	}
	if t.libraryOpen {
		t.libraryOverlay(gtx, env)
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// panelBounds keeps both panes usable at high device scales. The panel gets at
// most a third, and the main pane always keeps at least half the content.
func (t *Tool) panelBounds(gtx layout.Context, W int) (minW, maxW int) {
	minW = min(gtx.Dp(unit.Dp(204)), W/3)
	minMain := min(gtx.Dp(unit.Dp(300)), W/2)
	maxW = max(minW, W-minMain)
	return minW, maxW
}

func (t *Tool) panelWidth(gtx layout.Context, W int) int {
	if !t.rightOpen {
		return 0
	}
	minW, maxW := t.panelBounds(gtx, W)
	w := gtx.Dp(unit.Dp(t.detailW))
	return min(max(w, minW), maxW)
}

// ---------------------------------------------------------------------------
// Tab strip

func (t *Tool) tabsBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	p := th.Palette
	ui.Fill(gtx, p.Rail, rect)
	ui.Fill(gtx, p.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))

	t.mu.RLock()
	docs := append([]*Document(nil), t.docs...)
	active := t.active
	t.mu.RUnlock()
	if len(t.tabs) < len(docs) {
		t.tabs = append(t.tabs, make([]widget.Clickable, len(docs)-len(t.tabs))...)
		t.tabClose = append(t.tabClose, make([]widget.Clickable, len(docs)-len(t.tabClose))...)
	}
	defer clip.Rect(rect).Push(gtx.Ops).Pop()

	// Right-hand controls: Library and the panel toggle.
	right := rect.Max.X - gtx.Dp(8)
	ctrlH := gtx.Dp(ui.ControlCompactH)
	ctrlY := (rect.Dy() - ctrlH) / 2
	place := func(c *widget.Clickable, st ui.ButtonStyle) {
		w := env.UI.ButtonWidth(gtx, st)
		right -= w
		r := image.Rect(right, ctrlY, right+w, ctrlY+ctrlH)
		rectLayout(gtx, r, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return env.UI.Button(gtx, c, st)
		})
		right -= gtx.Dp(6)
	}
	for t.btn("tab.panel").Clicked(gtx) {
		t.togglePanel()
	}
	for t.btn("tab.library").Clicked(gtx) {
		t.openLibrary(gtx)
	}
	if len(docs) > 0 && !t.startOpen {
		panelIcon := ui.IconPanelRight
		if t.rightOpen {
			panelIcon = ui.IconPanelRightOn
		}
		place(t.btn("tab.panel"), ui.ButtonStyle{Label: "Panel", Shortcut: ui.Key("\\"), Compact: true, Variant: ui.BtnGhost, Active: t.rightOpen, Icon: panelIcon, IconOnly: true})
	}
	place(t.btn("tab.library"), ui.ButtonStyle{Label: "Library", Compact: true, Variant: ui.BtnGhost, Icon: ui.IconLibrary})

	plusW := gtx.Dp(28)
	x := gtx.Dp(8)
	n := len(docs)
	if t.startOpen && n > 0 {
		n++
	}
	avail := right - x - plusW - gtx.Dp(8)
	maxTab := gtx.Dp(200)
	minTab := gtx.Dp(96)
	if n > 0 && avail/n < maxTab {
		maxTab = avail / n
		if maxTab < minTab {
			maxTab = minTab
		}
	}
	top := gtx.Dp(6)
	drawTab := func(label string, isActive, modified bool, click, closeC *widget.Clickable, closeLabel string) bool {
		lw := env.UI.Measure(gtx, label, th.Type.Small, false).X
		w := lw + gtx.Dp(52)
		if w > maxTab {
			w = maxTab
		}
		if x+w > right-plusW-gtx.Dp(4) {
			return false
		}
		r := image.Rect(x, top, x+w, rect.Max.Y)
		rad := gtx.Dp(7)
		hov := click.Hovered() || closeC.Hovered()
		if isActive {
			// The active tab is the toolbar's colour and covers the strip's
			// bottom border, so it reads as attached to the document below.
			func() {
				defer clip.RRect{Rect: r, NW: rad, NE: rad}.Push(gtx.Ops).Pop()
				ui.Fill(gtx, p.Bg, r)
			}()
			ui.Fill(gtx, p.BorderSoft, image.Rect(r.Min.X, r.Min.Y+rad, r.Min.X+1, r.Max.Y))
			ui.Fill(gtx, p.BorderSoft, image.Rect(r.Max.X-1, r.Min.Y+rad, r.Max.X, r.Max.Y))
			ui.Border(gtx, p.BorderSoft, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+rad*2+1), rad, 1)
			func() {
				defer clip.Rect(image.Rect(r.Min.X+1, r.Min.Y+rad, r.Max.X-1, r.Max.Y)).Push(gtx.Ops).Pop()
				ui.Fill(gtx, p.Bg, image.Rect(r.Min.X+1, r.Min.Y+rad, r.Max.X-1, r.Max.Y))
			}()
		} else if hov {
			ui.RRect(gtx, p.PanelRaised, image.Rect(r.Min.X, r.Min.Y+gtx.Dp(2), r.Max.X, r.Max.Y-gtx.Dp(4)), rad)
		}
		closeSz := gtx.Dp(18)
		nameR := image.Rect(r.Min.X+gtx.Dp(12), r.Min.Y, r.Max.X-closeSz-gtx.Dp(8), r.Max.Y)
		if isActive {
			nameR.Max.Y = r.Max.Y
		} else {
			nameR.Max.Y = r.Max.Y - gtx.Dp(2)
		}
		rectLayout(gtx, nameR, func(gtx layout.Context) layout.Dimensions {
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if click.Hovered() {
					pointer.CursorPointer.Add(gtx.Ops)
				}
				c := p.Muted
				if isActive {
					c = p.Fg
				}
				ui.CenterRow(gtx, image.Rectangle{Max: gtx.Constraints.Min}, 0, 0, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !modified {
								return layout.Dimensions{}
							}
							sz := gtx.Dp(6)
							ui.RRect(gtx, p.Warning, image.Rect(0, 0, sz, sz), sz/2)
							return layout.Dimensions{Size: image.Pt(sz+gtx.Dp(6), sz)}
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return env.UI.Label(gtx, label, th.Type.Small, c, false)
						}),
					)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp("Tab " + label).Add(gtx.Ops)
				semantic.SelectedOp(isActive).Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
		cy := r.Min.Y + (r.Dy()-closeSz)/2
		if !isActive {
			cy -= gtx.Dp(1)
		}
		cr := image.Rect(r.Max.X-closeSz-gtx.Dp(7), cy, r.Max.X-gtx.Dp(7), cy+closeSz)
		rectLayout(gtx, cr, func(gtx layout.Context) layout.Dimensions {
			return closeC.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				col := p.Faint
				if closeC.Hovered() {
					ui.RRect(gtx, p.Border, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(4))
					col = p.Fg
					pointer.CursorPointer.Add(gtx.Ops)
				}
				if isActive || hov {
					ui.CenterBox(gtx, gtx.Constraints.Min, func(gtx layout.Context) layout.Dimensions {
						return ui.IconBox(gtx, ui.IconClose, col, 13)
					})
				}
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(closeLabel).Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
		x += w + gtx.Dp(2)
		return true
	}
	for i, d := range docs {
		i := i
		for t.tabs[i].Clicked(gtx) {
			t.selectTab(i)
		}
		for t.tabClose[i].Clicked(gtx) {
			t.pendingClose = i
		}
		if !drawTab(d.Label(), i == active && !t.startOpen, d.modified, &t.tabs[i], &t.tabClose[i], "Close "+d.Label()) {
			break
		}
	}
	if t.startOpen && len(docs) > 0 {
		for t.btn("tab.start").Clicked(gtx) {
		}
		for t.btn("tab.startClose").Clicked(gtx) {
			t.startOpen = false
			t.invalidate()
		}
		drawTab("New tab", true, false, t.btn("tab.start"), t.btn("tab.startClose"), "Close New tab")
	}
	plus := image.Rect(x+gtx.Dp(2), (rect.Dy()-plusW)/2+gtx.Dp(1), x+gtx.Dp(2)+plusW, (rect.Dy()+plusW)/2+gtx.Dp(1))
	for t.openClick.Clicked(gtx) {
		t.openStart(gtx)
	}
	rectLayout(gtx, plus, func(gtx layout.Context) layout.Dimensions {
		return env.UI.IconBtn(gtx, &t.openClick, ui.IconAdd, "New tab", ui.Key("T"), 28, false)
	})
}

func (t *Tool) selectTab(i int) {
	if !t.commitRaw() {
		return
	}
	t.mu.Lock()
	if i >= 0 && i < len(t.docs) {
		t.active = i
	}
	t.mu.Unlock()
	t.startOpen = false
	t.selRow = 0
	t.valueFor = -1
	t.valueDoc = nil
	t.dirty = true
	t.rebuild()
	t.invalidate()
}

func (t *Tool) togglePanel() {
	t.rightOpen = !t.rightOpen
	if !t.rightOpen {
		t.notify("Panel hidden · "+ui.Key("\\")+" to show", ui.LevelInfo)
	}
	t.invalidate()
}

// ---------------------------------------------------------------------------
// Toolbar

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, d *Document, rect image.Rectangle) {
	u := env.UI

	// Handle clicks first so the drawn state matches this frame.
	for t.treeClick.Clicked(gtx) {
		t.setRawView(gtx, false)
	}
	for t.rawClick.Clicked(gtx) {
		t.setRawView(gtx, true)
	}
	for t.btn("tb.diff").Clicked(gtx) {
		t.setDiffView(gtx)
	}
	for t.editClick.Clicked(gtx) {
		t.toggleEditMode(gtx)
	}
	for t.btn("tb.unescape").Clicked(gtx) {
		t.unescapeInPlace(gtx)
	}
	for t.btn("tb.escape").Clicked(gtx) {
		t.escapeInPlace(gtx)
	}
	for t.btn("tb.pretty").Clicked(gtx) {
		t.formatJSON(true)
	}
	for t.btn("tb.minify").Clicked(gtx) {
		t.formatJSON(false)
	}
	for t.btn("tb.undo").Clicked(gtx) {
		t.undoAction(gtx, false)
	}
	for t.btn("tb.redo").Clicked(gtx) {
		t.undoAction(gtx, true)
	}
	for t.btn("tb.expandAll").Clicked(gtx) {
		t.foldAll(gtx, true)
	}
	for t.btn("tb.collapseAll").Clicked(gtx) {
		t.foldAll(gtx, false)
	}
	for t.findClick.Clicked(gtx) {
		t.openFind(gtx)
	}
	for t.saveClick.Clicked(gtx) {
		t.saveAction(gtx)
	}
	for t.copyClick.Clicked(gtx) {
		t.runCopy(gtx, u, &t.copyClick, t.copyCurrent)
	}
	for t.menuClick.Clicked(gtx) {
		t.openMenu(gtx)
	}

	compact := true
	viewSegs := []ui.Segment{{Label: "Tree", Click: &t.treeClick}, {Label: "Raw", Click: &t.rawClick}, {Label: "Diff", Click: t.btn("tb.diff")}}
	editSt := ui.ButtonStyle{Label: "Edit", Compact: compact, Active: t.rawView && t.editing, Icon: ui.IconEdit}
	if t.rawView && t.editing {
		editSt.Label = "Editing"
	}
	escSegs := []ui.Segment{{Label: "Unescape", Click: t.btn("tb.unescape")}, {Label: "Escape", Click: t.btn("tb.escape")}}
	if d.escapedView {
		escSegs[1].Label = "Escaped"
	}
	fmtSegs := []ui.Segment{{Label: "Pretty", Click: t.btn("tb.pretty")}, {Label: "Minify", Click: t.btn("tb.minify")}}
	expandSt := ui.ButtonStyle{Label: "Expand all", Compact: compact, Variant: ui.BtnGhost, Icon: ui.IconExpandAll, IconOnly: true}
	collapseSt := ui.ButtonStyle{Label: "Collapse all", Compact: compact, Variant: ui.BtnGhost, Icon: ui.IconCollapseAll, IconOnly: true}
	undoSt := ui.ButtonStyle{Label: "Undo", Shortcut: ui.Key("Z"), Compact: compact, Variant: ui.BtnGhost, Disabled: !t.canUndo(d), Icon: ui.IconUndo, IconOnly: true}
	redoSt := ui.ButtonStyle{Label: "Redo", Shortcut: ui.Key("Shift+Z"), Compact: compact, Variant: ui.BtnGhost, Disabled: !t.canRedo(d), Icon: ui.IconRedo, IconOnly: true}
	findSt := ui.ButtonStyle{Label: "Find", Shortcut: ui.Key("F"), Compact: compact, Variant: ui.BtnGhost, Icon: ui.IconSearch, IconOnly: true}
	saveSt := ui.ButtonStyle{Label: "Save", Compact: compact, Icon: ui.IconSave}
	copySt := ui.ButtonStyle{Label: "Copy", Compact: compact, Variant: ui.BtnPrimary, Icon: ui.IconCopy}
	gap := gtx.Dp(6)
	segH := ui.ControlCompactH
	activeView := 0
	if t.rawView {
		activeView = 1
	} else if t.diffView {
		activeView = 2
	}
	left := []ui.ToolbarItem{
		{Prio: prioAlways, Width: u.SegmentedWidth(gtx, 0, viewSegs...), Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Segmented(gtx, segH, 0, activeView, viewSegs...)
		}},
		{Prio: prioEdit, Width: u.ButtonWidth(gtx, editSt), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &t.editClick, editSt)
		}},
		{Prio: prioFold, Width: gtx.Dp(9), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.VDivider(gtx, segH)
		}},
		{Prio: prioEscape, Width: u.GroupWidth(gtx, compact, escSegs...), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Group(gtx, compact, escSegs...)
		}},
		{Prio: prioFormat, Width: u.GroupWidth(gtx, compact, fmtSegs...), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Group(gtx, compact, fmtSegs...)
		}},
		{Prio: prioFold, Width: u.ButtonWidth(gtx, expandSt), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, t.btn("tb.expandAll"), expandSt)
		}},
		{Prio: prioFold, Width: u.ButtonWidth(gtx, collapseSt), GapL: gtx.Dp(2), Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, t.btn("tb.collapseAll"), collapseSt)
		}},
		{Prio: prioUndo, Width: u.ButtonWidth(gtx, undoSt), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, t.btn("tb.undo"), undoSt)
		}},
		{Prio: prioUndo, Width: u.ButtonWidth(gtx, redoSt), GapL: gtx.Dp(2), Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, t.btn("tb.redo"), redoSt)
		}},
	}
	rightItems := []ui.ToolbarItem{
		{Prio: prioFind, Width: u.ButtonWidth(gtx, findSt), Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &t.findClick, findSt)
		}},
		{Prio: prioSave, Width: u.ButtonWidth(gtx, saveSt), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &t.saveClick, saveSt)
		}},
		{Prio: prioAlways, Width: u.ButtonWidth(gtx, copySt), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &t.copyClick, copySt)
		}},
		{Prio: prioAlways, Width: gtx.Dp(28), GapL: gap, Draw: func(gtx layout.Context) layout.Dimensions {
			return u.MoreButton(gtx, &t.menuClick, "More actions", 28, t.menuOpen && t.ctxItems == nil)
		}},
	}
	t.barShown = u.Toolbar(gtx, rect, left, rightItems)
}

// copyCurrent is the primary Copy button: in Raw it copies exactly what is on
// screen; in Tree it copies the whole document (the result of the workflow),
// while the Inspect panel has "Copy value" for the selected node.
func (t *Tool) copyCurrent(gtx layout.Context) {
	if t.rawView {
		t.copyRaw(gtx)
		return
	}
	t.copyAll(gtx)
}

// ---------------------------------------------------------------------------
// Status bar

func (t *Tool) docState(d *Document) (string, ui.Level) {
	if t.rawView {
		label, level := t.rawState(d)
		if level == ui.LevelError {
			// The Raw strip already shows the message; keep the bar short.
			if i := strings.LastIndex(label, " · "); i > 0 {
				label = label[:i]
			}
		}
		return label, level
	}
	// Large files are checked off the UI goroutine the first time they are
	// shown; the bar updates when the result is in.
	d.checkInBackground(t.invalidate)
	if err, line, col := d.ErrPos(); err != nil {
		_, msg := parseOff(err)
		return fmt.Sprintf("Invalid · line %d, col %d · %s", line, col, msg), ui.LevelError
	}
	if !d.Checked() {
		return "Large file · checking JSON…", ui.LevelInfo
	}
	if d.escapedView {
		return "Valid JSON · Copy gives the escaped string", ui.LevelSuccess
	}
	return "Valid JSON", ui.LevelSuccess
}

func documentWhere(d *Document) string {
	switch {
	case d.libraryPath != "":
		g := d.libraryGroup
		if g == "" {
			g = libDefault
		}
		return "Library · " + g
	case d.diskPath != "":
		return "File · " + shortPath(d.diskPath)
	default:
		return "Not saved"
	}
}

func shortPath(p string) string {
	if len(p) <= 48 {
		return p
	}
	return "…" + p[len(p)-46:]
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, d *Document, rect image.Rectangle) {
	th := env.Theme
	label, level := t.docState(d)
	errNow := d.Err()
	if t.rawView && t.editing {
		errNow = t.editErr
	}
	for t.btn("status.chip").Clicked(gtx) {
		if errNow != nil {
			t.gotoError(gtx, errNow)
		}
	}
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Constraints.Max.X * 6 / 10
				if errNow == nil {
					return env.UI.Chip(gtx, label, level)
				}
				return t.btn("status.chip").Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					pointer.CursorPointer.Add(gtx.Ops)
					dims := env.UI.Chip(gtx, label, level)
					semantic.LabelOp("Go to error").Add(gtx.Ops)
					return dims
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !d.modified {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Chip(gtx, "Unsaved", ui.LevelWarning)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if t.rawView {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
				}
				return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, Path(t.selectedPath(d)), th.Type.Micro, th.Palette.Faint, true)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, fmt.Sprintf("%s  ·  %s", formatBytes(d.Size()), documentWhere(d)), th.Type.Micro, th.Palette.Faint, false)
				})
			}),
		)
	})
}

// invalidPane replaces the old full-width error banner. Invalid documents get
// one calm card in the document area with the offending line and a direct
// way to fix it; nothing above the document moves.
func (t *Tool) invalidPane(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	err := d.Err()
	off, msg := parseOff(err)
	data := d.Data()
	line, col, start, end := LineCol(data, off)
	lineText, prefix := windowLine(data, start, end, col)
	for t.btn("invalid.fix").Clicked(gtx) {
		t.gotoError(gtx, err)
	}
	for t.btn("invalid.raw").Clicked(gtx) {
		t.setRawView(gtx, true)
	}
	layout.Inset{Top: unit.Dp(28), Left: unit.Dp(24), Right: unit.Dp(24)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		if max := gtx.Dp(unit.Dp(620)); w > max {
			w = max
		}
		gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
		m := recordDims(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Chip(gtx, fmt.Sprintf("Invalid JSON · line %d, col %d", line, col), ui.LevelError)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.LabelMax(gtx, capitalize(msg)+".", th.Type.Body, th.Palette.Fg, false, 2)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.codeLine(gtx, env, line, lineText, prefix, th.Palette.Error)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(8)}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return env.UI.Button(gtx, t.btn("invalid.fix"), ui.ButtonStyle{Label: "Fix in Raw", Icon: ui.IconEdit, Variant: ui.BtnPrimary})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return env.UI.Button(gtx, t.btn("invalid.raw"), ui.ButtonStyle{Label: "View Raw", Icon: ui.IconCode})
							}),
						)
					}),
				)
			})
		})
		card := image.Rectangle{Max: m.dims.Size}
		ui.Box(gtx, card, gtx.Dp(th.Radius), th.Palette.Panel, th.Palette.Border)
		m.call.Add(gtx.Ops)
		return m.dims
	})
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------------------------------------------------------------------------
// Keyboard

// handleKeys routes keys to the open overlay, then Cmd/Ctrl commands, then
// view-specific keys. Single-letter shortcuts exist only in the Tree, where
// nothing can be typed into the document.
func (t *Tool) handleKeys(gtx layout.Context) {
	t.openBarEvents(gtx)
	t.receivePaste(gtx)
	if t.menuOpen {
		t.handleMenuKeys(gtx)
		return
	}
	if t.renameBar {
		if t.renameFocus {
			t.renameFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.renameEditor})
		}
		for {
			ev, ok := t.renameEditor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.tryRename(gtx)
			}
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.closeRename(gtx)
			}
		}
		return
	}
	if t.deleteConfirm {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameReturn},
				key.Filter{Name: key.NameEnter},
				key.Filter{Name: key.NameEscape},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				t.cancelDelete(gtx)
			} else {
				t.confirmDelete(gtx)
			}
		}
		return
	}
	if t.libraryOpen {
		t.libraryKeys(gtx)
		return
	}
	if t.findOpen {
		t.handleFindKeys(gtx)
		return
	}
	if t.openBar {
		if t.pathFocus {
			t.pathFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.pathEd})
		}
		for {
			ev, ok := t.pathEd.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.tryOpen()
			}
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.closePathBar(gtx)
			}
		}
		return
	}
	t.handleCommandKeys(gtx)
	if t.Active() == nil || t.startOpen {
		return
	}
	if t.rw.focused(gtx) {
		// Typing in the Replace tab: letters must not reach Tree
		// shortcuts, and Esc only leaves the field.
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				gtx.Execute(key.FocusCmd{})
			}
		}
		return
	}
	if t.rawView {
		t.handleRawKeys(gtx)
		return
	}
	if t.inlineKeys(gtx) {
		return
	}
	if gtx.Focused(&t.valueEd) {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.valueFor = -1
				t.valueDoc = nil
				t.valueErr = ""
				gtx.Execute(key.FocusCmd{})
			}
		}
		return
	}
	t.handleTreeKeys(gtx)
}

// handleCommandKeys owns every Cmd/Ctrl shortcut. They work in Tree, Raw
// (read-only or editing) and on the New tab page, and never insert text.
func (t *Tool) handleCommandKeys(gtx layout.Context) {
	sc := key.ModShortcut
	scs := key.ModShortcut | key.ModShift
	filters := []event.Filter{
		key.Filter{Name: "1", Required: sc},
		key.Filter{Name: "2", Required: sc},
		key.Filter{Name: "3", Required: sc},
		key.Filter{Name: "E", Required: sc},
		key.Filter{Name: "S", Required: sc, Optional: key.ModShift},
		key.Filter{Name: "F", Required: sc},
		key.Filter{Name: "L", Required: sc},
		key.Filter{Name: "T", Required: sc},
		key.Filter{Name: "N", Required: sc},
		key.Filter{Name: "O", Required: sc},
		key.Filter{Name: "W", Required: sc},
		key.Filter{Name: "\\", Required: sc},
		key.Filter{Name: "B", Required: scs},
		key.Filter{Name: "P", Required: scs},
		key.Filter{Name: "M", Required: scs},
		key.Filter{Name: "E", Required: scs},
		key.Filter{Name: "U", Required: scs},
		key.Filter{Name: "C", Required: scs},
		key.Filter{Name: "N", Required: scs},
		key.Filter{Name: "Z", Required: sc, Optional: key.ModShift},
	}
	// While the Raw editor has focus it owns Cmd/Ctrl+V; elsewhere it pastes
	// a new document.
	if !(t.rawView && t.editing) {
		filters = append(filters, key.Filter{Name: "V", Required: sc})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		shift := e.Modifiers.Contain(key.ModShift)
		hasDoc := t.Active() != nil && !t.startOpen
		switch {
		case e.Name == "V":
			t.requestPaste(gtx)
		case e.Name == "T":
			t.openStart(gtx)
		case e.Name == "N" && shift:
			t.setLineNumbers(!t.lineNums)
		case e.Name == "N":
			t.newDocument(gtx)
		case e.Name == "O":
			t.openPathBar(gtx)
		case e.Name == "L":
			t.openLibrary(gtx)
		case !hasDoc:
			continue
		case e.Name == "1":
			t.setRawView(gtx, false)
		case e.Name == "2":
			t.setRawView(gtx, true)
		case e.Name == "3":
			t.setDiffView(gtx)
		case e.Name == "E" && shift:
			t.escapeInPlace(gtx)
		case e.Name == "E":
			if t.rawView {
				t.toggleEditing(gtx)
			} else {
				t.editInRaw(gtx)
			}
		case e.Name == "S" && shift:
			t.startSave(gtx)
		case e.Name == "S":
			t.saveAction(gtx)
		case e.Name == "F":
			t.openFind(gtx)
		case e.Name == "W":
			t.mu.RLock()
			i := t.active
			t.mu.RUnlock()
			t.pendingClose = i
		case e.Name == "\\" || e.Name == "B":
			t.togglePanel()
		case e.Name == "P":
			t.formatJSON(true)
		case e.Name == "M":
			t.formatJSON(false)
		case e.Name == "U":
			t.unescapeInPlace(gtx)
		case e.Name == "C":
			t.copyAll(gtx)
		case e.Name == "Z":
			t.undoAction(gtx, shift)
		}
	}
}

func (t *Tool) handleTreeKeys(gtx layout.Context) {
	filters := []event.Filter{
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
		key.Filter{Name: key.NameLeftArrow},
		key.Filter{Name: key.NameRightArrow},
		key.Filter{Name: key.NameHome},
		key.Filter{Name: key.NameEnd},
		key.Filter{Name: key.NamePageUp},
		key.Filter{Name: key.NamePageDown},
		key.Filter{Name: key.NameReturn},
		key.Filter{Name: key.NameEnter},
		key.Filter{Name: key.NameSpace},
		key.Filter{Name: key.NameF2},
		key.Filter{Name: key.NameDeleteBackward},
		key.Filter{Name: key.NameDeleteForward},
		key.Filter{Name: "E"},
		key.Filter{Name: "C"},
		key.Filter{Name: "L"},
		key.Filter{Name: "R"},
		key.Filter{Name: "T"},
		key.Filter{Name: "N", Optional: key.ModShift},
		key.Filter{Name: "D"},
		key.Filter{Name: "["},
		key.Filter{Name: "]"},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Modifiers.Contain(key.ModShortcut) || e.Modifiers.Contain(key.ModAlt) {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			t.moveSelection(-1)
		case key.NameDownArrow:
			t.moveSelection(1)
		case key.NameHome:
			t.selectEdge(false)
		case key.NameEnd:
			t.selectEdge(true)
		case key.NamePageUp:
			t.moveSelection(-15)
		case key.NamePageDown:
			t.moveSelection(15)
		case key.NameLeftArrow:
			t.collapseOrParent()
		case key.NameRightArrow:
			t.expandOrChild()
		case key.NameReturn, key.NameEnter:
			// Enter edits a value; on objects and arrays it folds.
			if row, ok := t.selectedRow(); ok && row.Kind == rowNode && !row.Node.Kind.container() {
				t.beginEdit(fieldValue)
			} else {
				t.activateSelected()
			}
		case key.NameSpace:
			t.activateSelected()
		case "N":
			t.addEntry(e.Modifiers.Contain(key.ModShift))
		case "D":
			t.duplicateEntry()
		case "E":
			if t.escapedSrc {
				t.toggleEscapedView(gtx)
			} else {
				t.unescaped = !t.unescaped
				t.invalidate()
			}
		case "C":
			t.copySelected(gtx)
		case "L":
			t.openLibrary(gtx)
		case "R":
			t.setRawView(gtx, true)
		case "T":
			t.setRawView(gtx, false)
		case key.NameF2:
			// F2 renames the selected key, as in file trees; the tab
			// is renamed from the menu (or F2 on the root).
			if row, ok := t.selectedRow(); ok && row.Kind == rowNode && row.Node.KeyStart >= 0 {
				t.beginEdit(fieldKey)
			} else {
				t.startRename(gtx)
			}
		case key.NameDeleteBackward, key.NameDeleteForward:
			t.deleteSelectedEntry()
		case "[":
			t.switchTab(-1)
		case "]":
			t.switchTab(1)
		}
	}
}

func (t *Tool) activateSelected() {
	row, ok := t.selectedRow()
	if !ok {
		return
	}
	switch {
	case row.Kind == rowMore && row.Hidden:
		if d := t.Active(); d != nil {
			d.ClearFocus()
			t.dirty = true
			t.rebuild()
			t.selRow = t.rowIndex(row.Node.Start)
			t.invalidate()
		}
	case row.Kind == rowMore:
		t.loadMore(row.Node)
	case row.Kind == rowNode && row.Node.Kind.container():
		t.toggle(row.Node)
	}
}

type recorded struct {
	dims layout.Dimensions
	call op.CallOp
}

// recordDims lays w out into a macro so a background sized to its result can
// be painted underneath it.
func recordDims(gtx layout.Context, w layout.Widget) recorded {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return recorded{dims: d, call: m.Stop()}
}

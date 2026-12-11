package json

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"runtime"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	event.Op(gtx.Ops, &t.pasteTag)
	event.Op(gtx.Ops, &t.detailTag)
	t.handleDetailDrag(gtx)
	if env.Active {
		t.handleKeys(gtx)
	}
	t.rebuild()
	d := t.Active()
	if d == nil {
		t.drawEmpty(gtx, env)
		if t.openBar {
			barH := gtx.Dp(unit.Dp(52))
			t.pathBar(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
			if env.Active && !gtx.Focused(&t.pathEd) {
				t.pathFocus = true
			}
		}
		if t.pendingClose >= 0 {
			t.pendingClose = -1
		}
		if t.libraryOpen {
			t.libraryOverlay(gtx, env)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if t.openBar && env.Active && !gtx.Focused(&t.pathEd) {
		t.pathFocus = true
	}

	// Tab strip.
	tabH := gtx.Dp(unit.Dp(44))
	rectLayout(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, tabH), func(gtx layout.Context) layout.Dimensions {
		t.tabsBar(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, tabH))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	y := tabH
	if t.findOpen {
		findH := gtx.Dp(unit.Dp(42))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+findH), func(gtx layout.Context) layout.Dimensions {
			t.findBar(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, findH))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += findH
	}
	if t.renameBar {
		barH := gtx.Dp(unit.Dp(52))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+barH), func(gtx layout.Context) layout.Dimensions {
			t.renameBarView(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += barH
	}
	if t.deleteConfirm {
		barH := gtx.Dp(unit.Dp(52))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+barH), func(gtx layout.Context) layout.Dimensions {
			t.deleteBarView(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += barH
	}
	if t.openBar {
		barH := gtx.Dp(unit.Dp(56))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+barH), func(gtx layout.Context) layout.Dimensions {
			t.pathBar(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += barH
	}
	if t.saveBar {
		barH := gtx.Dp(unit.Dp(56))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+barH), func(gtx layout.Context) layout.Dimensions {
			t.saveBarView(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += barH
	}
	// Toolbar.
	toolbarH := gtx.Dp(unit.Dp(48))
	rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+toolbarH), func(gtx layout.Context) layout.Dimensions {
		t.toolbar(gtx, env, d, image.Rect(0, 0, gtx.Constraints.Max.X, toolbarH))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	y += toolbarH
	err := d.Err()
	if t.editing {
		err = t.editErr
	}
	if err != nil {
		errH := gtx.Dp(unit.Dp(118))
		rectLayout(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+errH), func(gtx layout.Context) layout.Dimensions {
			t.errorBanner(gtx, env, d, err)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += errH
	}

	// Tree + detail.
	detailW := gtx.Dp(unit.Dp(t.detailW))
	if detailW > gtx.Constraints.Max.X/2 {
		detailW = gtx.Constraints.Max.X / 2
	}
	if detailW < gtx.Dp(unit.Dp(180)) {
		detailW = gtx.Dp(unit.Dp(180))
	}
	statusH := gtx.Dp(unit.Dp(28))
	body := image.Rect(0, y, gtx.Constraints.Max.X, gtx.Constraints.Max.Y-statusH)
	if body.Dy() > 0 && t.editing {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			t.editorPane(gtx, env)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	} else if body.Dy() > 0 && t.rawView && d.EscapedSource() != nil {
		rectLayout(gtx, body, func(gtx layout.Context) layout.Dimensions {
			t.rawSource(gtx, env)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	} else if body.Dy() > 0 {
		split := body.Max.X - detailW
		tree := image.Rect(body.Min.X, body.Min.Y, split, body.Max.Y)
		detail := image.Rect(split, body.Min.Y, body.Max.X, body.Max.Y)
		rectLayout(gtx, tree, func(gtx layout.Context) layout.Dimensions {
			t.tree(gtx, env, d)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		ui.Fill(gtx, env.Theme.Palette.BorderSoft, image.Rect(split, body.Min.Y, split+1, body.Max.Y))
		rectLayout(gtx, detail, func(gtx layout.Context) layout.Dimensions {
			t.detail(gtx, env, d)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}

	if !t.editing && body.Dy() > gtx.Dp(unit.Dp(260)) {
		t.floatingBar(gtx, env, d, body)
	}
	status := image.Rect(0, gtx.Constraints.Max.Y-statusH, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	rectLayout(gtx, status, func(gtx layout.Context) layout.Dimensions {
		t.statusBar(gtx, env, d, image.Rect(0, 0, status.Dx(), status.Dy()))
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

func rectLayout(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	return w(gtx)
}

func (t *Tool) tabsBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Rail, rect)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))

	t.mu.RLock()
	docs := append([]*Document(nil), t.docs...)
	active := t.active
	t.mu.RUnlock()
	if len(t.tabs) < len(docs) {
		t.tabs = append(t.tabs, make([]widget.Clickable, len(docs)-len(t.tabs))...)
		t.tabClose = append(t.tabClose, make([]widget.Clickable, len(docs)-len(t.tabClose))...)
	}
	defer clip.Rect(rect).Push(gtx.Ops).Pop()

	x := gtx.Dp(unit.Dp(10))
	for i, d := range docs {
		name := d.Label()
		labelW := env.UI.Measure(gtx, name, env.Theme.Type.Small, false).X
		if max := gtx.Dp(unit.Dp(160)); labelW > max {
			labelW = max
		}
		tabW := labelW + gtx.Dp(unit.Dp(54))
		r := image.Rect(x, gtx.Dp(unit.Dp(6)), x+tabW, rect.Max.Y-gtx.Dp(unit.Dp(4)))
		if x+tabW > rect.Max.X-gtx.Dp(unit.Dp(48)) {
			break
		}
		if i == active {
			ui.RRect(gtx, th.Palette.PanelRaised, r, gtx.Dp(6))
			ui.Border(gtx, th.Palette.Border, r, gtx.Dp(6), 1)
		} else if t.tabs[i].Hovered() {
			ui.RRect(gtx, th.Palette.Panel, r, gtx.Dp(7))
		}
		for t.tabs[i].Clicked(gtx) {
			t.mu.Lock()
			t.active = i
			t.mu.Unlock()
			t.selRow = 0
			t.dirty = true
			t.rebuild()
			t.invalidate()
		}
		nameRect := image.Rect(r.Min.X+gtx.Dp(10), r.Min.Y, r.Max.X-gtx.Dp(26), r.Max.Y)
		rectLayout(gtx, nameRect, func(gtx layout.Context) layout.Dimensions {
			return t.tabs[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				c := th.Palette.Muted
				if i == active {
					c = th.Palette.Fg
				}
				layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, ui.Ellipsis(name, 30), env.Theme.Type.Small, c, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp("Open " + name).Add(gtx.Ops)
				semantic.SelectedOp(i == active).Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
		cr := image.Rect(r.Max.X-gtx.Dp(24), r.Min.Y+gtx.Dp(4), r.Max.X-gtx.Dp(5), r.Min.Y+gtx.Dp(23))
		for t.tabClose[i].Clicked(gtx) {
			t.pendingClose = i
		}
		rectLayout(gtx, cr, func(gtx layout.Context) layout.Dimensions {
			return t.tabClose[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "×", unit.Sp(13), th.Palette.Faint, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp("Close " + name).Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
		x += tabW + gtx.Dp(unit.Dp(4))
	}
	plus := image.Rect(x, gtx.Dp(unit.Dp(8)), x+gtx.Dp(unit.Dp(28)), rect.Max.Y-gtx.Dp(unit.Dp(6)))
	for t.openClick.Clicked(gtx) {
		t.openPathBar(gtx)
	}
	rectLayout(gtx, plus, func(gtx layout.Context) layout.Dimensions {
		return t.openClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if t.openClick.Hovered() {
				ui.RRect(gtx, th.Palette.PanelRaised, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(7))
			}
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "+", unit.Sp(17), th.Palette.Muted, false)
			})
			semantic.ClassOp(semantic.Button).Add(gtx.Ops)
			semantic.LabelOp("Open file").Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
	})
}

func (t *Tool) pathBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Border, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	func() {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Open", th.Type.Small, th.Palette.Muted, false)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					ed := materialEditor(env, &t.pathEd, "Path to a .json file…")
					return ed.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.openErr != "" {
						return env.UI.Label(gtx, ui.Ellipsis(t.openErr, 70), th.Type.Micro, th.Palette.Error, false)
					}
					return env.UI.Label(gtx, "↵ open   esc cancel", th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}()
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, d *Document, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, rect)
	func() {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = rect.Dy()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					path := "$"
					if segs := t.selectedPath(d); len(segs) > 0 {
						path = Path(segs)
					}
					return env.UI.Label(gtx, ui.Ellipsis(path, 80), th.Type.Code, th.Palette.Muted, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for t.findClick.Clicked(gtx) {
						t.openFind(gtx)
					}
					return t.plainButton(gtx, env, &t.findClick, "Find", "F")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.modeSwitch(gtx, env)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.editing {
						for t.undoClick.Clicked(gtx) {
							t.undo()
						}
						return t.plainButton(gtx, env, &t.undoClick, "Undo", "Z")
					}
					for t.saveClick.Clicked(gtx) {
						t.startSave(gtx)
					}
					return t.plainButton(gtx, env, &t.saveClick, "Save", "S")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.editing {
						for t.redoClick.Clicked(gtx) {
							t.redo()
						}
						return t.plainButton(gtx, env, &t.redoClick, "Redo", "Y")
					}
					for t.copyClick.Clicked(gtx) {
						if t.rawView {
							t.copyRaw(gtx)
						} else {
							t.copySelected(gtx)
						}
					}
					return t.plainButton(gtx, env, &t.copyClick, "Copy", "C")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.editing {
						for t.saveClick.Clicked(gtx) {
							t.saveEdit(gtx)
						}
						return t.plainButton(gtx, env, &t.saveClick, "Save", "S")
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.editing {
						for t.doneClick.Clicked(gtx) {
							t.exitEdit(gtx)
						}
						return t.plainButton(gtx, env, &t.doneClick, "Done", "esc")
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for t.menuClick.Clicked(gtx) {
						t.openMenu(gtx)
					}
					return t.plainButton(gtx, env, &t.menuClick, "⋯", "")
				}),
			)
		})
	}()
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
}

func (t *Tool) searchAllButton(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	for t.searchClick.Clicked(gtx) {
		if env.Host != nil {
			env.Host.OpenSearch()
		}
	}
	return t.searchClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(unit.Dp(30))
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
		bg := th.Palette.Panel
		if t.searchClick.Hovered() {
			bg = th.Palette.PanelRaised
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(7))
		ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(7), 1)
		layout.Inset{Left: unit.Dp(9), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.SearchIcon(gtx, th.Palette.Faint, 14)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(7)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Search all files", th.Type.Small, th.Palette.Muted, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, searchShortcut(), th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp("Search all open files").Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) modeSwitch(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	h := gtx.Dp(unit.Dp(28))
	cellW := gtx.Dp(unit.Dp(50))
	rect := image.Rect(0, 0, cellW*2+gtx.Dp(4), h)
	ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(7))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(7), 1)
	for t.treeClick.Clicked(gtx) {
		if t.editing {
			t.exitEdit(gtx)
		}
	}
	for t.editClick.Clicked(gtx) {
		if !t.editing {
			t.enterEdit(gtx)
		}
	}
	draw := func(gtx layout.Context, active bool, label string, c *widget.Clickable, off int) layout.Dimensions {
		cellH := h - gtx.Dp(4)
		r := image.Rect(off, gtx.Dp(2), off+cellW, gtx.Dp(2)+cellH)
		if active {
			ui.RRect(gtx, th.Palette.Selection, r, gtx.Dp(5))
		}
		return rectLayout(gtx, r, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					col := th.Palette.Muted
					if active {
						col = th.Palette.Fg
					}
					return env.UI.Label(gtx, label, th.Type.Small, col, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(label + " view").Add(gtx.Ops)
				semantic.SelectedOp(active).Add(gtx.Ops)
				return layout.Dimensions{Size: r.Size()}
			})
		})
	}
	draw(gtx, !t.editing, "Tree", &t.treeClick, 0)
	draw(gtx, t.editing, "Edit", &t.editClick, cellW+gtx.Dp(2))
	return layout.Dimensions{Size: rect.Size()}
}

func materialEditor(env tool.Env, ed *widget.Editor, hint string) material.EditorStyle {
	style := material.Editor(env.UI.Material, ed, hint)
	style.Color = env.Theme.Palette.Fg
	style.HintColor = env.Theme.Palette.Faint
	style.SelectionColor = env.Theme.Palette.Selection
	style.TextSize = env.Theme.Type.Body
	style.Font = ui.Face(false)
	return style
}

func (t *Tool) plainButton(gtx layout.Context, env tool.Env, c *widget.Clickable, label, keyHint string) layout.Dimensions {
	th := env.Theme
	w := env.UI.Measure(gtx, label, th.Type.Small, false).X + gtx.Dp(20)
	h := gtx.Dp(28)
	if keyHint != "" {
		w += env.UI.Measure(gtx, keyHint, th.Type.Micro, false).X + gtx.Dp(18)
	}
	rect := image.Rectangle{Max: image.Pt(w, h)}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := th.Palette.Panel
		if c.Hovered() {
			bg = th.Palette.PanelRaised
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(6))
		ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(6), 1)
		func() {
			defer clip.Rect(rect).Push(gtx.Ops).Pop()
			layout.Inset{Left: unit.Dp(9), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Fg, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if keyHint == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							kw := env.UI.Measure(gtx, keyHint, th.Type.Micro, false).X + gtx.Dp(8)
							kr := image.Rect(0, 0, kw, gtx.Dp(17))
							ui.RRect(gtx, th.Palette.Bg, kr, gtx.Dp(4))
							ui.Border(gtx, th.Palette.BorderSoft, kr, gtx.Dp(4), 1)
							defer clip.Rect(kr).Push(gtx.Ops).Pop()
							gtx.Constraints = layout.Exact(kr.Size())
							layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return env.UI.Label(gtx, keyHint, th.Type.Micro, th.Palette.Faint, false)
							})
							return layout.Dimensions{Size: kr.Size()}
						})
					}),
				)
			})
		}()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) toggleButton(gtx layout.Context, env tool.Env, c *widget.Clickable, label string, on bool, keyHint string) layout.Dimensions {
	th := env.Theme
	w := env.UI.Measure(gtx, label, th.Type.Small, false).X + gtx.Dp(34)
	if keyHint != "" {
		w += env.UI.Measure(gtx, keyHint, th.Type.Micro, false).X + gtx.Dp(10)
	}
	h := gtx.Dp(28)
	rect := image.Rectangle{Max: image.Pt(w, h)}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := th.Palette.Panel
		border := th.Palette.Border
		if on {
			bg = th.Palette.Selection
			border = th.Palette.Accent
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(6))
		ui.Border(gtx, border, rect, gtx.Dp(6), 1)
		func() {
			defer clip.Rect(rect).Push(gtx.Ops).Pop()
			layout.Inset{Left: unit.Dp(9), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(6)
						if on {
							box := image.Rect(0, 0, sz, sz)
							ui.RRect(gtx, th.Palette.Accent, box, sz/2)
							return layout.Dimensions{Size: box.Size()}
						}
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c := th.Palette.Muted
						if on {
							c = th.Palette.Fg
						}
						return env.UI.Label(gtx, label, th.Type.Small, c, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if keyHint == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return env.UI.Label(gtx, keyHint, th.Type.Micro, th.Palette.Faint, false)
						})
					}),
				)
			})
		}()
		semantic.ClassOp(semantic.CheckBox).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) tree(gtx layout.Context, env tool.Env, d *Document) {
	t.findRender = nil
	if t.findOpen {
		t.findRender = t.findHighlight()
	}
	if len(t.rows) == 0 {
		return
	}
	if len(t.rowClicks) < len(t.rows) {
		t.rowClicks = append(t.rowClicks, make([]widget.Clickable, len(t.rows)-len(t.rowClicks))...)
	}
	t.list.Layout(gtx, len(t.rows), func(gtx layout.Context, i int) layout.Dimensions {
		return t.drawRow(gtx, env, d, i)
	})
}

func (t *Tool) drawRow(gtx layout.Context, env tool.Env, d *Document, i int) layout.Dimensions {
	th := env.Theme
	row := t.rows[i]
	h := gtx.Dp(unit.Dp(26))
	rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
	selected := i == t.selRow
	if selected {
		ui.Fill(gtx, th.Palette.Selection, rect)
		ui.Fill(gtx, th.Palette.Accent, image.Rect(0, 0, gtx.Dp(2), h))
	} else if t.findRender != nil && t.findRender[row.Node.Start] {
		c := th.Palette.MatchBg
		c.A = 0x80
		ui.Fill(gtx, c, rect)
	}
	for t.rowClicks[i].Clicked(gtx) {
		if selected && row.Kind == rowNode && row.Node.Kind.container() {
			t.toggle(row.Node)
		} else if row.Kind == rowMore {
			t.loadMore(row.Node)
		} else if row.Kind == rowNode {
			t.selRow = i
			t.invalidate()
		}
	}
	t.rowClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		indent := gtx.Dp(unit.Dp(12)) + row.Depth*gtx.Dp(unit.Dp(16))
		// Depth guides.
		for depth := 0; depth < row.Depth; depth++ {
			x := gtx.Dp(unit.Dp(12)) + depth*gtx.Dp(unit.Dp(16)) + gtx.Dp(unit.Dp(5))
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(x, 0, x+1, h))
		}
		switch row.Kind {
		case rowClose:
			x := t.text(gtx, env, indent, 5, closeGlyph(row.Node.Kind), th.Palette.Punct, true, rect.Max.X)
			_ = x
		case rowMore:
			if row.Hidden {
				t.text(gtx, env, indent, 5, "… hidden siblings  (Enter to show all)", th.Palette.Faint, false, rect.Max.X)
			} else {
				kids, done := d.Children(row.Node)
				msg := fmt.Sprintf("… load %d more", indexChunk)
				if done {
					msg = "…"
				} else if len(kids) > 0 {
					msg = fmt.Sprintf("… %d loaded, %d more (Enter)", len(kids), indexChunk)
				}
				t.text(gtx, env, indent, 5, msg, th.Palette.Accent, false, rect.Max.X)
			}
		case rowNode:
			n := row.Node
			x := indent
			if n.Kind.container() {
				triangle(gtx, th.Palette.Faint, x-1, h/2, gtx.Dp(unit.Dp(7)), row.Expanded)
			}
			x += gtx.Dp(unit.Dp(10))
			if key := t.rowKey(d, row); key != "" {
				x = t.text(gtx, env, x, 5, key, th.Palette.Key, true, rect.Max.X)
				x = t.text(gtx, env, x, 5, ": ", th.Palette.Punct, true, rect.Max.X)
			}
			switch {
			case n.Kind.container():
				if row.Expanded {
					glyph := "{"
					if n.Kind == Array {
						glyph = "["
					}
					t.text(gtx, env, x, 5, glyph, th.Palette.Punct, true, rect.Max.X)
				} else {
					kids, done := d.Children(n)
					open, closec, noun := "{", "}", "keys"
					if n.Kind == Array {
						open, closec, noun = "[", "]", "items"
					}
					if done && len(kids) == 0 {
						t.text(gtx, env, x, 5, open+closec, th.Palette.Punct, true, rect.Max.X)
					} else {
						summary := fmt.Sprintf("%s … %s", open, closec)
						x = t.text(gtx, env, x, 5, summary, th.Palette.Punct, true, rect.Max.X)
						if len(kids) > 0 {
							count := fmt.Sprintf(" %d", len(kids))
							if !done {
								count += "+"
							}
							x = t.text(gtx, env, x, 5, count+" "+noun, th.Palette.Faint, false, rect.Max.X)
						}
					}
				}
			case n.Kind == String:
				x = t.text(gtx, env, x, 5, t.stringText(d, n), th.Palette.String, true, rect.Max.X)
			case n.Kind == Number:
				t.text(gtx, env, x, 5, t.rawValue(d, n), th.Palette.Number, true, rect.Max.X)
			case n.Kind == Bool:
				t.text(gtx, env, x, 5, t.rawValue(d, n), th.Palette.Bool, true, rect.Max.X)
			case n.Kind == Null:
				t.text(gtx, env, x, 5, "null", th.Palette.Null, true, rect.Max.X)
			}
		}
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(t.rowLabel(d, row)).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
	return layout.Dimensions{Size: rect.Size()}
}

func (t *Tool) text(gtx layout.Context, env tool.Env, x, y int, s string, col color.NRGBA, mono bool, maxX int) int {
	if x >= maxX {
		return x
	}
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(maxX-x, gtx.Dp(unit.Dp(18)))}
	d := env.UI.Label(gtx, s, env.Theme.Type.Code, col, mono)
	return x + d.Size.X
}

func closeGlyph(k Kind) string {
	if k == Array {
		return "]"
	}
	return "}"
}

func triangle(gtx layout.Context, col color.NRGBA, x, cy, size int, down bool) {
	var p clip.Path
	p.Begin(gtx.Ops)
	if down {
		p.MoveTo(f32.Pt(float32(x), float32(cy-size/4)))
		p.LineTo(f32.Pt(float32(x+size), float32(cy-size/4)))
		p.LineTo(f32.Pt(float32(x+size/2), float32(cy+size/2)))
	} else {
		p.MoveTo(f32.Pt(float32(x), float32(cy-size/2)))
		p.LineTo(f32.Pt(float32(x+size), float32(cy)))
		p.LineTo(f32.Pt(float32(x), float32(cy+size/2)))
	}
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

func (t *Tool) rowKey(d *Document, r Row) string {
	if r.Key != "" {
		return r.Key
	}
	if r.Node.KeyStart >= 0 {
		return t.keyText(d, r.Node)
	}
	return ""
}

func (t *Tool) keyText(d *Document, n Node) string {
	if n.KeyStart < 0 || n.KeyEnd <= n.KeyStart+1 || n.KeyEnd > len(d.Data()) {
		return ""
	}
	raw := d.Data()[n.KeyStart:n.KeyEnd]
	if t.unescaped {
		return truncateClean(decodeStringString(raw), 40)
	}
	return truncateClean(string(raw[1:len(raw)-1]), 40)
}

func (t *Tool) stringText(d *Document, n Node) string {
	raw := d.Data()[n.Start:n.End]
	if !t.unescaped {
		return `"` + truncateClean(string(raw[1:len(raw)-1]), 100) + `"`
	}
	return `"` + truncateClean(decodeStringString(raw), 100) + `"`
}

func (t *Tool) rawValue(d *Document, n Node) string {
	end := n.End
	if end <= n.Start || end > len(d.Data()) {
		end = n.Start
	}
	return truncateClean(string(d.Data()[n.Start:end]), 100)
}

func (t *Tool) rowLabel(d *Document, r Row) string {
	switch r.Kind {
	case rowMore:
		return "load more children"
	case rowClose:
		return "closing bracket"
	}
	n := r.Node
	key := ""
	if k := t.rowKey(d, r); k != "" {
		key = k + ": "
	}
	switch {
	case n.Kind.container():
		if r.Expanded {
			return key + n.Kind.String() + " (expanded)"
		}
		kids, done := d.Children(n)
		s := fmt.Sprintf("%s %s, %d children", key, n.Kind, len(kids))
		if !done {
			s += "+"
		}
		return s
	case n.Kind == String:
		return key + t.stringText(d, n)
	default:
		return key + t.rawValue(d, n)
	}
}

func (t *Tool) detail(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, image.Rectangle{Max: gtx.Constraints.Max})
	layout.Inset{Left: unit.Dp(18), Right: unit.Dp(16), Top: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "NODE", th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				row, ok := t.selectedRow()
				if !ok {
					return env.UI.Label(gtx, "Nothing selected", th.Type.Body, th.Palette.Muted, false)
				}
				n := row.Node
				key := "root"
				if row.Key != "" {
					key = row.Key
				} else if n.KeyStart >= 0 {
					key = t.keyText(d, n)
				} else if n.Depth > 0 {
					key = fmt.Sprintf("[%d]", n.Index)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, truncateClean(key, 34), th.Type.Large, th.Palette.Fg, true)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.detailField(gtx, env, "type", n.Kind.String())
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.detailField(gtx, env, "bytes", formatBytes(n.Size()))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						count := "—"
						if n.Kind.container() {
							kids, done := d.Children(n)
							count = fmt.Sprintf("%d", len(kids))
							if !done {
								count += "+"
							}
						}
						return t.detailField(gtx, env, "children", count)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.detailField(gtx, env, "depth", fmt.Sprintf("%d", n.Depth))
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, 0, gtx.Constraints.Max.X, 1))
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "PATH", th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.LabelMax(gtx, Path(t.selectedPath(d)), th.Type.Code, th.Palette.Muted, true, 4)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				row, ok := t.selectedRow()
				if !ok || row.Kind != rowNode {
					return layout.Dimensions{}
				}
				n := row.Node
				if n.Kind != String {
					return layout.Dimensions{}
				}
				label := "VALUE · UNESCAPED"
				text := t.stringText(d, n)
				if !t.unescaped {
					label = "VALUE · ESCAPED"
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, label, th.Type.Micro, th.Palette.Faint, false)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(gtx.Dp(2), gtx.Dp(20))}
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return env.UI.LabelMax(gtx, text, th.Type.Code, th.Palette.String, true, 6)
								})
							}),
						)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.copyNote == "" || time.Since(t.copyAt) > 2*time.Second {
					return layout.Dimensions{}
				}
				c := th.Palette.Success
				if t.copyErr {
					c = th.Palette.Error
				}
				return env.UI.Label(gtx, t.copyNote, th.Type.Micro, c, false)
			}),
		)
	})
}

func (t *Tool) detailField(gtx layout.Context, env tool.Env, label, value string) layout.Dimensions {
	th := env.Theme
	return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(unit.Dp(74))
				return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Faint, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, value, th.Type.Small, th.Palette.Muted, false)
			}),
		)
	})
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, d *Document, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, rect)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+1))
	func() {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = rect.Dy()
			path := Path(t.selectedPath(d))
			status := "mmap"
			if t.editing {
				status = "editing"
			}
			if err := d.Err(); err != nil {
				status = "invalid JSON"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, ui.Ellipsis(path, 100), th.Type.Micro, th.Palette.Faint, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					t.mu.RLock()
					n := len(t.docs)
					t.mu.RUnlock()
					return env.UI.Label(gtx, fmt.Sprintf("%d file(s) · %s · %s", n, formatBytes(d.Size()), status), th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}()
}

func (t *Tool) drawEmpty(gtx layout.Context, env tool.Env) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(unit.Dp(480))
		if max := gtx.Constraints.Max.X - gtx.Dp(unit.Dp(48)); w > max {
			w = max
		}
		gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(unit.Dp(210))))
		card := image.Rectangle{Max: gtx.Constraints.Min}
		ui.RRect(gtx, th.Palette.Panel, card, gtx.Dp(th.Radius))
		ui.Border(gtx, th.Palette.Border, card, gtx.Dp(th.Radius), 1)
		defer clip.Rect(card).Push(gtx.Ops).Pop()
		layout.Inset{Top: unit.Dp(24), Left: unit.Dp(26), Right: unit.Dp(26)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Open a JSON file", th.Type.Title, th.Palette.Fg, false)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, "Files stay memory-mapped. Nothing is parsed or copied up front, so a 2GB document opens like a small one.", th.Type.Body, th.Palette.Muted, false, 3)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							for t.homeOpen.Clicked(gtx) {
								t.openPathBar(gtx)
							}
							return t.actionButton(gtx, env, &t.homeOpen, "Open file", "O", true)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							for t.pasteClick.Clicked(gtx) {
								t.requestPaste(gtx)
							}
							return t.actionButton(gtx, env, &t.pasteClick, "Paste JSON", "V", false)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							for t.libraryClick.Clicked(gtx) {
								t.openLibrary(gtx)
							}
							return t.actionButton(gtx, env, &t.libraryClick, "Library", "L", false)
						}),
					)
				}),
			)
		})
		return layout.Dimensions{Size: card.Size()}
	})
}

func (t *Tool) openPathBar(gtx layout.Context) {
	t.openBar = true
	t.pathFocus = true
	t.openErr = ""
	t.pathEd.SetText("")
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closePathBar(gtx layout.Context) {
	t.openBar = false
	t.openErr = ""
	t.pathFocus = false
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) tryOpen() {
	path := strings.TrimSpace(t.pathEd.Text())
	if path == "" {
		return
	}
	if err := t.OpenFile(path); err != nil {
		t.openErr = err.Error()
		t.invalidate()
		return
	}
	t.openBar = false
	t.pathFocus = false
	t.pathEd.SetText("")
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
	t.selRow = 0
	t.dirty = true
	t.rebuild()
	t.invalidate()
}

func (t *Tool) handleKeys(gtx layout.Context) {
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
	if t.saveBar {
		if t.saveFocus {
			t.saveFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.saveFolder})
		}
		for {
			ev, ok := t.saveFolder.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.trySave(gtx)
			}
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.closeSave(gtx)
			}
		}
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
			switch ev.(type) {
			case widget.SubmitEvent:
				t.tryOpen()
			}
		}
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "O", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if ok && e.State == key.Press {
				t.closePathBar(gtx)
			}
		}
		return
	}

	if t.editing {
		for {
			ev, ok := t.editEditor.Update(gtx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.ChangeEvent:
				text := t.editEditor.Text()
				t.editDirty = text != t.editOriginal
				t.pushSnapshot()
				if len(text) <= 512<<10 {
					t.editErr = validate([]byte(text))
				}
				t.invalidate()
			}
		}
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "S", Required: key.ModShortcut},
				key.Filter{Name: "F", Required: key.ModShortcut},
				key.Filter{Name: "N", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameEscape:
				t.exitEdit(gtx)
			case e.Name == "S":
				t.saveEdit(gtx)
			case e.Name == "F":
				t.openFind(gtx)
			case e.Name == "N" && !t.editDirty:
				t.newDocument(gtx)
			}
		}
		return
	}

	filters := []key.Filter{
		{Name: key.NameUpArrow},
		{Name: key.NameDownArrow},
		{Name: key.NameLeftArrow},
		{Name: key.NameRightArrow},
		{Name: key.NameHome},
		{Name: key.NameEnd},
		{Name: key.NamePageUp},
		{Name: key.NamePageDown},
		{Name: key.NameReturn},
		{Name: key.NameEnter},
		{Name: key.NameSpace},
		{Name: "E"},
		{Name: "C"},
		{Name: "O"},
		{Name: "O", Required: key.ModShortcut},
		{Name: "V", Required: key.ModShortcut},
		{Name: "S", Required: key.ModShortcut},
		{Name: "L"},
		{Name: "W"},
		{Name: "F", Required: key.ModShortcut},
		{Name: "E", Required: key.ModShortcut},
		{Name: "N", Required: key.ModShortcut},
		{Name: key.NameF2},
		{Name: key.NameDeleteBackward},
		{Name: key.NameDeleteForward},
		{Name: "["},
		{Name: "]"},
	}
	var evs []event.Filter
	for _, f := range filters {
		evs = append(evs, f)
	}
	for {
		ev, ok := gtx.Event(evs...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Modifiers.Contain(key.ModShortcut) && e.Name != "O" && e.Name != "V" && e.Name != "S" && e.Name != "F" && e.Name != "E" && e.Name != "N" {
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
		case key.NameReturn, key.NameEnter, key.NameSpace:
			if row, ok := t.selectedRow(); ok {
				if row.Kind == rowMore {
					if row.Hidden {
						if d := t.Active(); d != nil {
							d.ClearFocus()
							t.dirty = true
							t.rebuild()
							t.selRow = t.rowIndex(row.Node.Start)
							t.invalidate()
						}
					} else {
						t.loadMore(row.Node)
					}
				} else if row.Kind == rowNode && row.Node.Kind.container() {
					t.toggle(row.Node)
				}
			}
		case "E":
			if e.Modifiers.Contain(key.ModShortcut) {
				t.enterEdit(gtx)
				continue
			}
			if d := t.Active(); d != nil && d.EscapedSource() != nil {
				t.rawView = !t.rawView
				if t.rawView {
					t.rawEditor.SetText(string(d.EscapedSource()))
				}
				t.invalidate()
			} else {
				t.unescaped = !t.unescaped
				t.invalidate()
			}
		case "C":
			if t.rawView {
				t.copyRaw(gtx)
			} else {
				t.copySelected(gtx)
			}
		case "O":
			t.openPathBar(gtx)
		case "V":
			t.requestPaste(gtx)
		case "S":
			t.startSave(gtx)
		case "L":
			t.openLibrary(gtx)
		case "F":
			t.openFind(gtx)
		case "N":
			t.newDocument(gtx)
		case key.NameF2:
			t.startRename(gtx)
		case key.NameDeleteBackward, key.NameDeleteForward:
			t.startDelete(gtx)
		case "W":
			t.mu.RLock()
			i := t.active
			t.mu.RUnlock()
			t.closeDoc(i)
		case "[":
			t.switchTab(-1)
		case "]":
			t.switchTab(1)
		}
	}
}

func (t *Tool) moveSelection(delta int) {
	if len(t.rows) == 0 {
		return
	}
	i := t.selRow
	for n := 0; n < abs(delta); n++ {
		step := 1
		if delta < 0 {
			step = -1
		}
		for {
			i += step
			if i < 0 || i >= len(t.rows) {
				i -= step
				break
			}
			if t.rows[i].Kind != rowClose {
				break
			}
		}
	}
	t.selRow = i
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) selectEdge(end bool) {
	if len(t.rows) == 0 {
		return
	}
	if end {
		t.selRow = len(t.rows) - 1
		for t.selRow > 0 && t.rows[t.selRow].Kind == rowClose {
			t.selRow--
		}
	} else {
		t.selRow = 0
	}
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) collapseOrParent() {
	row, ok := t.selectedRow()
	if !ok {
		return
	}
	if row.Kind == rowNode && row.Node.Kind.container() && row.Expanded {
		t.toggle(row.Node)
		return
	}
	if row.ParentStart >= 0 && row.ParentStart != row.Node.Start {
		if i := t.rowIndex(row.ParentStart); i >= 0 {
			t.selRow = i
			t.scrollSelected()
			t.invalidate()
		}
	}
}

func (t *Tool) expandOrChild() {
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if row.Node.Kind.container() && !row.Expanded {
		t.toggle(row.Node)
		return
	}
	if row.Expanded && t.selRow+1 < len(t.rows) {
		t.selRow++
		t.scrollSelected()
		t.invalidate()
	}
}

func (t *Tool) switchTab(delta int) {
	t.mu.Lock()
	n := len(t.docs)
	if n == 0 {
		t.mu.Unlock()
		return
	}
	t.active = (t.active + delta + n) % n
	t.mu.Unlock()
	t.selRow = 0
	t.dirty = true
	t.rebuild()
	t.invalidate()
}

func (t *Tool) copySelected(gtx layout.Context) {
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	d := t.Active()
	if d == nil {
		return
	}
	n := row.Node
	var s string
	switch n.Kind {
	case String:
		raw := d.Data()[n.Start:n.End]
		if t.unescaped {
			s = decodeStringString(raw)
		} else {
			s = string(raw[1 : len(raw)-1])
		}
	case Object, Array:
		if n.Size() > 0 && n.Size() <= 8<<20 {
			s = string(d.Data()[n.Start:n.End])
		}
	default:
		s = string(d.Data()[n.Start:n.End])
	}
	if s == "" {
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	t.copyNote = fmt.Sprintf("Copied %s (%s)", n.Kind.String(), formatBytes(len(s)))
	t.copyAt = time.Now()
	t.copyErr = false
	if t.host != nil {
		host := t.host
		time.AfterFunc(2100*time.Millisecond, host.Invalidate)
	}
}

func formatBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (t *Tool) rawSource(gtx layout.Context, env tool.Env) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	layout.Inset{Left: unit.Dp(18), Right: unit.Dp(18), Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "ESCAPED SOURCE", th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(env.UI.Material, &t.rawEditor, "")
				ed.Color = th.Palette.String
				ed.TextSize = th.Type.Code
				ed.Font = ui.Face(true)
				ed.SelectionColor = th.Palette.Selection
				return ed.Layout(gtx)
			}),
		)
	})
}

func (t *Tool) copyRaw(gtx layout.Context) {
	d := t.Active()
	if d == nil || d.EscapedSource() == nil {
		return
	}
	s := string(d.EscapedSource())
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	t.copyNote = "Copied escaped source"
	t.copyAt = time.Now()
	t.copyErr = false
	if t.host != nil {
		host := t.host
		time.AfterFunc(2100*time.Millisecond, host.Invalidate)
	}
}

func (t *Tool) actionButton(gtx layout.Context, env tool.Env, c *widget.Clickable, label, hint string, primary bool) layout.Dimensions {
	th := env.Theme
	w := env.UI.Measure(gtx, label, th.Type.Body, false).X + env.UI.Measure(gtx, hint, th.Type.Micro, false).X + gtx.Dp(34)
	h := gtx.Dp(32)
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := th.Palette.PanelRaised
		fg := th.Palette.Fg
		if primary {
			bg = th.Palette.Accent
			fg = th.Palette.AccentFg
		} else if c.Hovered() {
			bg = th.Palette.Panel
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(7))
		if !primary {
			ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(7), 1)
		}
		func() {
			defer clip.Rect(rect).Push(gtx.Ops).Pop()
			gtx.Constraints = layout.Exact(rect.Size())
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, label, th.Type.Body, fg, false)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						cc := fg
						cc.A = 0x90
						return env.UI.Label(gtx, hint, th.Type.Micro, cc, false)
					}),
				)
			})
		}()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func searchShortcut() string {
	if runtime.GOOS == "darwin" {
		return "⌘K"
	}
	return "Ctrl+K"
}

func (t *Tool) handleDetailDrag(gtx layout.Context) {
	if t.editing || t.rawView {
		return
	}
	split := gtx.Constraints.Max.X - gtx.Dp(unit.Dp(t.detailW))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.detailTag, Kinds: pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		x := int(e.Position.X)
		switch e.Kind {
		case pointer.Press:
			if abs(x-split) <= gtx.Dp(6) {
				t.detailDrag = true
				t.detailDragX = x
				t.detailDragW = t.detailW
			}
		case pointer.Drag:
			if t.detailDrag {
				d := int(float32(t.detailDragX-x) / gtx.Metric.PxPerDp)
				w := t.detailDragW + d
				if w < 200 {
					w = 200
				}
				if w > 460 {
					w = 460
				}
				t.detailW = w
			}
		case pointer.Release:
			if t.detailDrag {
				t.detailDrag = false
				if p, err := prefs.Load(); err == nil {
					p.DetailWidth = t.detailW
					_ = prefs.Save(p)
				}
			}
		}
	}
}

func (t *Tool) foldAll() {
	d := t.Active()
	if d == nil {
		return
	}
	d.ClearFocus()
	for start := range d.expanded {
		if start != d.Root().Start {
			delete(d.expanded, start)
		}
	}
	t.dirty = true
	t.rebuild()
	t.selRow = 0
	t.invalidate()
}

func (t *Tool) floatingBar(gtx layout.Context, env tool.Env, d *Document, body image.Rectangle) {
	th := env.Theme
	items := []struct {
		c     *widget.Clickable
		label string
		run   func()
	}{
		{&t.fabCopy, "Copy", func() { t.copySelected(gtx) }},
		{&t.fabFold, "Fold all", func() { t.foldAll() }},
		{&t.fabFormat, "Pretty", func() { t.formatJSON(true) }},
		{&t.fabEdit, "Edit", func() { t.enterEdit(gtx) }},
	}
	h := gtx.Dp(34)
	width := gtx.Dp(24)
	for _, it := range items {
		width += env.UI.Measure(gtx, it.label, th.Type.Small, false).X + gtx.Dp(20)
	}
	width += gtx.Dp(8)
	r := image.Rect((body.Min.X+body.Max.X-width)/2, body.Max.Y-h-gtx.Dp(14), (body.Min.X+body.Max.X+width)/2, body.Max.Y-gtx.Dp(14))
	rectLayout(gtx, r, func(gtx layout.Context) layout.Dimensions {
		ui.RRect(gtx, th.Palette.PanelRaised, image.Rectangle{Max: r.Size()}, gtx.Dp(9))
		ui.Border(gtx, th.Palette.Border, image.Rectangle{Max: r.Size()}, gtx.Dp(9), 1)
		layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, func() []layout.FlexChild {
				out := make([]layout.FlexChild, 0, len(items))
				for i := range items {
					it := items[i]
					out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						for it.c.Clicked(gtx) {
							it.run()
						}
						w := env.UI.Measure(gtx, it.label, th.Type.Small, false).X + gtx.Dp(16)
						return it.c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(w, h))
							rect := image.Rect(0, 0, w, h)
							if it.c.Hovered() {
								ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(6))
							}
							layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return env.UI.Label(gtx, it.label, th.Type.Small, th.Palette.Muted, false)
							})
							semantic.ClassOp(semantic.Button).Add(gtx.Ops)
							semantic.LabelOp(it.label).Add(gtx.Ops)
							return layout.Dimensions{Size: rect.Size()}
						})
					}))
				}
				return out
			}()...)
		})
		return layout.Dimensions{Size: r.Size()}
	})
}

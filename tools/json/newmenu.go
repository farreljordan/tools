package json

import (
	"fmt"
	"image"
	"sort"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// The New tab page is paste-first: one big Paste action, then New blank and
// the Library, with recently saved documents one click away. Opening a file
// from disk is still possible but deliberately the quietest option.

const recentLimit = 6

// openStart shows the New tab page (the + button and Cmd/Ctrl+T).
func (t *Tool) openStart(gtx layout.Context) {
	if t.rawView && t.editDirty && !t.commitRaw() {
		return
	}
	t.startOpen = true
	t.editing = false
	t.refreshRecent()
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
	t.invalidate()
}

// refreshRecent lists the newest Library files across folders.
func (t *Tool) refreshRecent() {
	t.refreshLibrary()
	var all []libFile
	for _, g := range t.libGroups {
		for _, f := range g.Files {
			f := f
			f.group = g.Name
			all = append(all, f)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Mod.After(all[j].Mod) })
	if len(all) > recentLimit {
		all = all[:recentLimit]
	}
	t.recent = all
	t.recentAt = time.Now()
}

func (t *Tool) startPage(gtx layout.Context, env tool.Env) {
	th := env.Theme
	p := th.Palette
	ui.Fill(gtx, p.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	if t.recentAt.IsZero() {
		t.refreshRecent()
	}
	for t.btn("start.paste").Clicked(gtx) {
		t.requestPaste(gtx)
	}
	for t.btn("start.card").Clicked(gtx) {
		t.requestPaste(gtx)
	}
	for t.btn("start.new").Clicked(gtx) {
		t.newDocument(gtx)
	}
	for t.btn("start.library").Clicked(gtx) {
		t.openLibrary(gtx)
	}
	for t.btn("start.disk").Clicked(gtx) {
		t.openPathBar(gtx)
	}
	if len(t.startRecent) < len(t.recent) {
		t.startRecent = append(t.startRecent, make([]widget.Clickable, len(t.recent)-len(t.startRecent))...)
	}
	for i, f := range t.recent {
		for t.startRecent[i].Clicked(gtx) {
			if err := t.openLibraryFile(f.Path, f.group, f.Mod); err != nil {
				t.notify("Open failed: "+err.Error(), ui.LevelError)
			} else {
				t.notify("Opened "+trimJSON(f.Name), ui.LevelSuccess)
			}
		}
	}

	W := gtx.Constraints.Max.X
	colW := gtx.Dp(unit.Dp(600))
	if max := W - gtx.Dp(unit.Dp(48)); colW > max {
		colW = max
	}
	top := gtx.Dp(unit.Dp(36))
	if gtx.Constraints.Max.Y > gtx.Dp(unit.Dp(700)) {
		top = gtx.Dp(unit.Dp(72))
	}
	x := (W - colW) / 2
	rectLayout(gtx, image.Rect(x, top, x+colW, gtx.Constraints.Max.Y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.pasteCard(gtx, env)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(22)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gap := gtx.Dp(8)
				w := (gtx.Constraints.Max.X - gap*2) / 3
				cell := func(id string, ic ui.Icon, label, sc string) layout.FlexChild {
					return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
						return env.UI.ActionRow(gtx, t.btn(id), ic, label, sc, ui.BtnSecondary)
					})
				}
				return layout.Flex{Axis: layout.Horizontal, Gap: gap}.Layout(gtx,
					cell("start.new", ui.IconNewFile, "New blank", ui.Key("N")),
					cell("start.library", ui.IconLibrary, "Open Library", ui.Key("L")),
					cell("start.disk", ui.IconOpenFile, "Open file…", ui.Key("O")),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(26)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.SectionHeader(gtx, "Recent in Library")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.recentList(gtx, env)
			}),
		)
	})
}

// pasteCard is the way in: Paste, held by a pair of braces that open a little
// when the pointer is over them. All of it is clickable.
func (t *Tool) pasteCard(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	p := th.Palette
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(unit.Dp(150)))
	c, paste := t.btn("start.card"), t.btn("start.paste")
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		over := float32(0)
		if c.Hovered() || paste.Hovered() {
			over = 1
			pointer.CursorPointer.Add(gtx.Ops)
		}
		open := env.UI.Tween(gtx, c, over)
		half := gtx.Dp(168) + int(open*float32(gtx.Dp(10)))
		brace := func(glyph string, cx int) {
			m := recordDims(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return env.UI.Label(gtx, glyph, unit.Sp(84), p.Accent, true)
			})
			off := op.Offset(image.Pt(cx-m.dims.Size.X/2, (rect.Dy()-m.dims.Size.Y)/2-gtx.Dp(6))).Push(gtx.Ops)
			m.call.Add(gtx.Ops)
			off.Pop()
		}
		brace("{", rect.Dx()/2-half)
		brace("}", rect.Dx()/2+half)
		ui.CenterBox(gtx, rect.Size(), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Button(gtx, paste, ui.ButtonStyle{Label: "Paste from clipboard", Icon: ui.IconPaste, Shortcut: ui.Key("V"), Variant: ui.BtnPrimary})
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Plain or escaped, it opens as a tree", th.Type.Small, p.Muted, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp("Paste JSON").Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) recentList(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	p := th.Palette
	w := gtx.Constraints.Max.X
	if len(t.recent) == 0 {
		return env.UI.LabelMax(gtx, "Nothing here yet. Save ("+ui.Key("S")+") keeps a document in the Library.", th.Type.Small, p.Faint, false, 2)
	}
	rowH := gtx.Dp(unit.Dp(36))
	children := make([]layout.FlexChild, 0, len(t.recent))
	for i := range t.recent {
		i := i
		f := t.recent[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c := &t.startRecent[i]
			rect := image.Rect(0, 0, w, rowH)
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if c.Hovered() {
					ui.RRect(gtx, p.PanelRaised, rect, gtx.Dp(6))
					pointer.CursorPointer.Add(gtx.Ops)
				}
				ui.CenterRow(gtx, rect, unit.Dp(10), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.IconBox(gtx, ui.IconFile, p.Faint, 18)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, trimJSON(f.Name), th.Type.Body, p.Fg, false)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, f.group, th.Type.Small, p.Faint, false)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return env.UI.Label(gtx, fmt.Sprintf("%s   %s", formatBytes(int(f.Size)), friendlyTime(f.Mod)), th.Type.Small, p.Faint, false)
						}),
					)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp("Open " + trimJSON(f.Name)).Add(gtx.Ops)
				return layout.Dimensions{Size: rect.Size()}
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// folderIcon is an open or closed folder.
func folderIcon(open bool) ui.Icon {
	if open {
		return ui.IconLibrary
	}
	return ui.IconFolder
}

func trimJSON(name string) string {
	if len(name) > 5 && name[len(name)-5:] == ".json" {
		return name[:len(name)-5]
	}
	return name
}

// friendlyTime shows "Today 14:05", "Yesterday", or a short date.
func friendlyTime(ts time.Time) string {
	now := time.Now()
	y1, m1, d1 := now.Date()
	y2, m2, d2 := ts.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "Today " + ts.Format("15:04")
	case now.Sub(ts) < 48*time.Hour && now.AddDate(0, 0, -1).Day() == d2:
		return "Yesterday " + ts.Format("15:04")
	case y1 == y2:
		return ts.Format("Jan 2")
	default:
		return ts.Format("Jan 2, 2006")
	}
}

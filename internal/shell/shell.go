// Package shell is the container: one window, a rail of registered tools, a
// content pane, keyboard focus and the single global search palette.
//
// It imports the tool contract and never a concrete tool.
package shell

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"sort"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type focusArea uint8

const (
	focusRail focusArea = iota
	focusContent
	focusSearch
)

// App is the whole shell. It owns routing, focus, search and theme; tools own
// their own data and views.
type App struct {
	reg *tool.Registry
	win *app.Window

	th  *theme.Theme
	ui  *ui.Renderer
	ops op.Ops

	mode     theme.Mode
	selected int
	focus    focusArea

	railClicks  []widget.Clickable
	searchClick widget.Clickable
	themeClick  widget.Clickable
	scrimClick  widget.Clickable

	search searchState

	frames   []time.Duration
	lastDraw time.Time
	debug    bool

	lastFrame atomic.Int64

	// requestContentFocus is set when a key/click should move into the tool.
	requestContentFocus bool
	// clearFocus releases the native text focus when the palette closes.
	clearFocus bool
}

// Run creates the window and blocks until it closes. It must be called on a
// goroutine while app.Main owns the main OS thread.
func Run(reg *tool.Registry) error {
	if reg.Len() == 0 {
		return fmt.Errorf("shell: no tools registered")
	}
	a := newApp(reg)
	winSize := image.Pt(1000, 700)
	if s := os.Getenv("TOOLS_SIZE"); s != "" {
		var w, h int
		if _, err := fmt.Sscanf(s, "%dx%d", &w, &h); err == nil && w >= 840 && h >= 560 {
			winSize = image.Pt(w, h)
		}
	}
	errc := make(chan error, 1)
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("tools"),
			app.Size(unit.Dp(winSize.X), unit.Dp(winSize.Y)),
			app.MinSize(unit.Dp(840), unit.Dp(560)),
			app.Decorated(true),
		)
		a.win = w
		a.startMetrics()
		a.startIdleTrimmer()
		errc <- a.loop(w)
	}()
	app.Main()
	return <-errc
}

func newApp(reg *tool.Registry) *App {
	a := &App{
		reg:      reg,
		mode:     theme.Dark,
		selected: 0,
		focus:    focusContent,
		railClicks: make([]widget.Clickable, reg.Len()),
		debug:    os.Getenv("TOOLS_METRICS") != "",
	}
	a.th = theme.Get(a.mode)
	a.ui = ui.New(a.th)
	a.search.init()
	return a
}

func (a *App) loop(w *app.Window) error {
	for {
		e := w.Event()
		switch e := e.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&a.ops, e)
			a.layout(gtx)
			e.Frame(gtx.Ops)
			a.noteFrame()
		}
	}
}

func (a *App) noteFrame() {
	now := time.Now()
	a.lastFrame.Store(now.UnixNano())
	if !a.debug {
		return
	}
	if !a.lastDraw.IsZero() {
		a.frames = append(a.frames, now.Sub(a.lastDraw))
	}
	a.lastDraw = now
	if len(a.frames) >= 120 {
		cp := append([]time.Duration(nil), a.frames...)
		sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
		p50 := cp[len(cp)/2]
		p99 := cp[len(cp)*99/100]
		log.Printf("ui: %d frames  p50=%s p99=%s max=%s", len(cp), p50.Round(time.Microsecond), p99.Round(time.Microsecond), cp[len(cp)-1].Round(time.Microsecond))
		a.frames = a.frames[:0]
	}
}

// Host implementation -------------------------------------------------------

func (a *App) Invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) SelectTool(id string) {
	for i, t := range a.reg.Tools() {
		if t.ID() == id {
			a.selected = i
			a.Invalidate()
			return
		}
	}
}

// ---------------------------------------------------------------------------

func (a *App) tool() tool.Tool { return a.reg.Tools()[a.selected] }

func (a *App) toggleTheme() {
	if a.mode == theme.Dark {
		a.mode = theme.Light
	} else {
		a.mode = theme.Dark
	}
	a.th = theme.Get(a.mode)
	a.ui.SetTheme(a.th)
	a.Invalidate()
}

func (a *App) layout(gtx layout.Context) {
	a.handleKeys(gtx)
	a.search.update(gtx, a)
	if a.clearFocus {
		a.clearFocus = false
		gtx.Execute(key.FocusCmd{})
	}

	// The window background.
	paint.Fill(gtx.Ops, a.th.Palette.Bg)

	// Rail + content.
	layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.rail(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.content(gtx)
		}),
	)

	if a.requestContentFocus {
		a.requestContentFocus = false
		a.focus = focusContent
	}

	if a.search.open {
		a.search.palette(gtx, a)
	}
}

func (a *App) rail(gtx layout.Context) layout.Dimensions {
	w := gtx.Dp(a.th.RailWidth)
	h := gtx.Constraints.Max.Y
	// A rigid flex child must constrain its own width, otherwise its inner
	// vertical flex consumes the whole window and leaves nothing for content.
	gtx.Constraints.Min.X = w
	gtx.Constraints.Max.X = w
	rect := image.Rect(0, 0, w, h)
	ui.Fill(gtx, a.th.Palette.Rail, rect)
	// Right border.
	ui.Fill(gtx, a.th.Palette.Border, image.Rect(w-1, 0, w, h))

	semantic.LabelOp("Tools").Add(gtx.Ops)
	return layout.Inset{Top: unit.Dp(18), Bottom: unit.Dp(14), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.brand(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.searchButton(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.toolList(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railFooter(gtx)
			}),
		)
	})
}

func (a *App) brand(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.Label(gtx, "tools", a.th.Type.Title, a.th.Palette.Fg, false)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return a.ui.Label(gtx, "small things, fast", a.th.Type.Small, a.th.Palette.Faint, false)
		}),
	)
}

func (a *App) searchButton(gtx layout.Context) layout.Dimensions {
	// A real button with a visible label, not an icon-only affordance.
	for a.searchClick.Clicked(gtx) {
		a.openSearch(gtx)
	}
	return a.searchClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(36))}
		hovered := a.searchClick.Hovered()
		bg := a.th.Palette.Panel
		if hovered {
			bg = a.th.Palette.PanelRaised
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(a.th.RadiusSmall))
		ui.Border(gtx, a.th.Palette.Border, rect, gtx.Dp(a.th.RadiusSmall), 1)
		if a.focus == focusRail {
			// The shortcut is the focus target, highlighted as a hint.
		}
		inset := layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}
		d := inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.SearchIcon(gtx, a.th.Palette.Muted, 16)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(7)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, "Search all tools", a.th.Type.Small, a.th.Palette.Muted, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return shortcut(gtx, a.ui, a.th, shortcutLabel())
				}),
			)
		})
		// Keep the whole row clickable.
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp("Search all tools").Add(gtx.Ops)
		semantic.DescriptionOp("Opens the global search palette. Keyboard shortcut: " + shortcutLabel()).Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(rect.Dx(), rect.Dy()), Baseline: d.Baseline}
	})
}

func (a *App) toolList(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	var children []layout.FlexChild
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(6), Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.ui.Label(gtx, "TOOLS", a.th.Type.Micro, a.th.Palette.Faint, false)
		})
	}))
	for i := range a.reg.Tools() {
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.railItem(gtx, i)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(2))}.Layout(gtx, children...)
}

func (a *App) railItem(gtx layout.Context, i int) layout.Dimensions {
	t := a.reg.Tools()[i]
	sel := i == a.selected
	focused := sel && a.focus == focusRail && !a.search.open
	for a.railClicks[i].Clicked(gtx) {
		a.selected = i
		a.focus = focusContent
		a.requestContentFocus = true
		a.Invalidate()
	}
	return a.railClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(unit.Dp(40))
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
		bg := color.NRGBA{}
		if sel {
			bg = a.th.Palette.Selection
		} else if a.railClicks[i].Hovered() {
			bg = a.th.Palette.PanelRaised
		}
		if bg.A > 0 {
			ui.RRect(gtx, bg, rect, gtx.Dp(a.th.RadiusSmall))
		}
		if focused {
			ui.FocusRing(gtx, a.th.Palette.Focus, rect, gtx.Dp(a.th.RadiusSmall))
		}
		func() {
			defer clip.Rect(rect).Push(gtx.Ops).Pop()
			layout.Inset{Left: unit.Dp(7), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(unit.Dp(26))
						gtx.Constraints = layout.Exact(image.Pt(sz, sz))
						iconRect := image.Rectangle{Max: image.Pt(sz, sz)}
						iconBg := a.th.Palette.PanelRaised
						iconFg := a.th.Palette.Muted
						if sel {
							iconBg = a.th.Palette.Accent
							iconFg = a.th.Palette.AccentFg
						}
						ui.RRect(gtx, iconBg, iconRect, gtx.Dp(6))
						layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.ui.Label(gtx, t.Icon().Glyph, unit.Sp(12), iconFg, true)
						})
						return layout.Dimensions{Size: iconRect.Size()}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						c := a.th.Palette.Muted
						if sel {
							c = a.th.Palette.Fg
						}
						return a.ui.Label(gtx, t.Name(), a.th.Type.Body, c, false)
					}),
				)
			})
		}()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(t.Name()).Add(gtx.Ops)
		semantic.DescriptionOp(t.Hint()).Add(gtx.Ops)
		semantic.SelectedOp(sel).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (a *App) railFooter(gtx layout.Context) layout.Dimensions {
	label := "Light theme"
	if a.mode == theme.Light {
		label = "Dark theme"
	}
	for a.themeClick.Clicked(gtx) {
		a.toggleTheme()
	}
	return a.themeClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(32))}
		if a.themeClick.Hovered() {
			ui.RRect(gtx, a.th.Palette.PanelRaised, rect, gtx.Dp(a.th.RadiusSmall))
		}
		layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.ThemeIcon(gtx, a.th.Palette.Muted, 16)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, label, a.th.Type.Small, a.th.Palette.Muted, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.DescriptionOp("Switches the app between light and dark. Shortcut: " + themeShortcut()).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (a *App) content(gtx layout.Context) layout.Dimensions {
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	focused := a.focus == focusContent && !a.search.open

	// Header.
	headerH := gtx.Dp(unit.Dp(52))
	a.header(gtx, image.Rect(0, 0, rect.Max.X, headerH))

	body := image.Rect(0, headerH, rect.Max.X, rect.Max.Y)
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		gtx.Constraints.Min = body.Size()
		gtx.Constraints.Max = body.Size()
		off := op.Offset(body.Min).Push(gtx.Ops)
		defer off.Pop()
		t := a.tool()
		t.View(tool.Env{
			Theme:  a.th,
			UI:     a.ui,
			Host:   a,
			Active: focused,
			Bounds: body,
		})(gtx)
	}()

	if focused {
		// A quiet inset focus line makes the active pane unmistakable without
		// shouting over the tool's own focus ring.
		ui.Border(gtx, a.th.Palette.Focus, rect.Inset(1), 0, 1)
	}
	return layout.Dimensions{Size: rect.Size()}
}

func (a *App) header(gtx layout.Context, rect image.Rectangle) {
	ui.Fill(gtx, a.th.Palette.Bg, rect)
	ui.Fill(gtx, a.th.Palette.BorderSoft, image.Rect(0, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	inset := layout.Inset{Left: unit.Dp(20), Right: unit.Dp(18)}
	func() {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = rect.Dy()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, a.tool().Name(), a.th.Type.Large, a.th.Palette.Fg, false)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, a.tool().Hint(), a.th.Type.Small, a.th.Palette.Faint, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					txt := "⌘K search"
					if isDarwin() {
						txt = "⌘K search"
					} else {
						txt = "Ctrl+K search"
					}
					return a.ui.Label(gtx, txt, a.th.Type.Micro, a.th.Palette.Faint, false)
				}),
			)
		})
	}()
}

// shortcut is a small keycap.
func shortcut(gtx layout.Context, r *ui.Renderer, th *theme.Theme, label string) layout.Dimensions {
	sz := r.Measure(gtx, label, th.Type.Micro, false)
	w, h := sz.X+gtx.Dp(20), gtx.Dp(19)
	rect := image.Rectangle{Max: image.Pt(w, h)}
	ui.RRect(gtx, th.Palette.PanelRaised, rect, gtx.Dp(4))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(4), 1)
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return r.Label(gtx, label, th.Type.Micro, th.Palette.Muted, false)
	})
	return layout.Dimensions{Size: rect.Size()}
}

// handleKeys owns global navigation. Tool-specific keys are read by the tool
// only when Env.Active is true.
func (a *App) handleKeys(gtx layout.Context) {
	filters := []event.Filter{
		key.Filter{Name: "K", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "L", Required: key.ModShortcut | key.ModShift},
		key.Filter{Name: key.NameEscape},
		key.Filter{Name: key.NameTab, Optional: key.ModShift},
	}
	if a.search.open {
		filters = append(filters,
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameHome},
			key.Filter{Name: key.NameEnd},
		)
	} else if a.focus == focusRail {
		filters = append(filters,
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameReturn},
			key.Filter{Name: key.NameEnter},
		)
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
		switch {
		case e.Name == "K" && e.Modifiers.Contain(key.ModShortcut):
			if a.search.open {
				a.closeSearch(gtx)
			} else {
				a.openSearch(gtx)
			}
		case e.Name == "L" && e.Modifiers.Contain(key.ModShortcut|key.ModShift):
			a.toggleTheme()
		case e.Name == key.NameEscape:
			if a.search.open {
				a.closeSearch(gtx)
			} else if a.focus == focusContent {
				a.focus = focusRail
			}
		case e.Name == key.NameTab:
			if a.search.open {
				// Keep the editor focused; arrows move through results.
				continue
			}
			if a.focus == focusRail {
				a.focus = focusContent
				a.requestContentFocus = true
			} else {
				a.focus = focusRail
				gtx.Execute(key.FocusCmd{})
			}
		case e.Name == key.NameUpArrow:
			if a.search.open {
				a.search.move(-1, a)
			} else if a.focus == focusRail {
				a.selected = (a.selected - 1 + a.reg.Len()) % a.reg.Len()
			}
		case e.Name == key.NameDownArrow:
			if a.search.open {
				a.search.move(1, a)
			} else if a.focus == focusRail {
				a.selected = (a.selected + 1) % a.reg.Len()
			}
		case e.Name == key.NameHome:
			if a.search.open {
				a.search.selectTo(0, a)
			}
		case e.Name == key.NameEnd:
			if a.search.open {
				a.search.selectTo(1<<30, a)
			}
		case e.Name == key.NameReturn || e.Name == key.NameEnter:
			if a.focus == focusRail {
				a.focus = focusContent
				a.requestContentFocus = true
			}
		}
	}
}

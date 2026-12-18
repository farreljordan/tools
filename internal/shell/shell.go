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
	"log/slog"
	"math"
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

	"github.com/farreljordan/tools/internal/prefs"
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

	mode  theme.Mode
	selID string
	focus focusArea

	order         []string
	hidden        map[string]bool
	railCollapsed bool
	railWidth     int
	fontScale     float64
	lastPxPerDp   float32
	fontClick     widget.Clickable
	fontDown      widget.Clickable
	fontUp        widget.Clickable
	railSplit     ui.Splitter

	customizeOpen bool
	settings      settingsPage
	settingsClick widget.Clickable
	updateClick   widget.Clickable
	customizeSel  int
	edit          railEdit

	collapseClick  widget.Clickable
	customizeClick widget.Clickable

	railClicks  []widget.Clickable
	searchClick widget.Clickable
	themeClick  widget.Clickable
	scrimClick  ui.Scrim

	search searchState
	toasts toasts
	upd    updater

	frames   []time.Duration
	lastDraw time.Time
	debug    bool

	lastFrame atomic.Int64

	// requestContentFocus is set when a key/click should move into the tool.
	requestContentFocus bool
	// clearFocus releases the native text focus when the palette closes.
	clearFocus bool
	// captured means the active tool owns Escape/Tab/arrows.
	captured bool
	// tabCaptured means the active tool's text editor owns Tab/Shift+Tab for
	// indentation, while Escape still returns to the rail.
	tabCaptured bool
}

// Run creates the window and hands the main OS thread to Gio (app.Main), so
// call it from main. It only returns early, with an error, when it cannot
// start.
//
// Gio's app.Main never returns, so closing the window would otherwise leave
// the process running with no window (and an in-app update would leave the
// old copy alive next to the new one). When the window is gone, Run calls
// exit with the loop's result; exit must end the process (main flushes the
// log, then calls os.Exit).
func Run(reg *tool.Registry, exit func(error)) error {
	if reg.Len() == 0 {
		return fmt.Errorf("shell: no tools registered")
	}
	slog.Info("tools starting", "tools", reg.Len())
	a := newApp(reg)
	winSize := image.Pt(1280, 800)
	if s := os.Getenv("TOOLS_SIZE"); s != "" {
		var w, h int
		if _, err := fmt.Sscanf(s, "%dx%d", &w, &h); err == nil && w >= 840 && h >= 560 {
			winSize = image.Pt(w, h)
		}
	}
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
		a.startUpdates()
		a.startIdleTrimmer()
		exit(a.loop(w))
	}()
	app.Main()
	return nil
}

func newApp(reg *tool.Registry) *App {
	a := &App{
		reg:        reg,
		mode:       theme.Dark,
		focus:      focusContent,
		railClicks: make([]widget.Clickable, reg.Len()),
		debug:      os.Getenv("TOOLS_METRICS") != "",
		hidden:     map[string]bool{},
		railWidth:  200,
		fontScale:  1,
	}
	a.railSplit.Label = "Resize sidebar"
	a.railSplit.Min = 170
	a.railSplit.Max = 360
	p, perr := prefs.Load()
	if perr == nil {
		if p.Theme == "light" {
			a.mode = theme.Light
		}
		if p.RailWidth > 0 {
			a.railWidth = min(max(p.RailWidth, 170), 360)
		}
		a.railCollapsed = p.RailCollapsed
		a.upd.autoOff = p.UpdateCheckOff
		for _, id := range p.ToolHidden {
			a.hidden[id] = true
		}
		a.order = append([]string(nil), p.ToolOrder...)
		if p.FontScale >= 80 && p.FontScale <= 180 {
			a.fontScale = float64(p.FontScale) / 100
		}
		if p.IndentWidth >= 1 && p.IndentWidth <= 16 {
			ui.SetIndentWidth(p.IndentWidth)
		}
	} else {
		slog.Warn("settings: using defaults", "err", perr)
	}
	a.normalizeOrder()
	if len(a.visibleTools()) == 0 {
		a.hidden = map[string]bool{}
	}
	if vis := a.visibleTools(); len(vis) > 0 {
		a.selID = vis[0].ID()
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
			a.closeTools()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&a.ops, e)
			a.layout(gtx)
			e.Frame(gtx.Ops)
			a.noteFrame()
		}
	}
}

// closeTools releases resources held by tools (memory-mapped files, temp
// files) before the process exits. It is idempotent.
func (a *App) closeTools() {
	for _, t := range a.reg.Tools() {
		if c, ok := t.(tool.Closer); ok {
			c.Close()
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
	if _, ok := a.reg.Get(id); !ok {
		return
	}
	if a.selID == id {
		// Already showing it (e.g. a find-bar jump inside the tool): keep
		// the tool's keyboard capture, or the shell would start eating the
		// keys meant for the tool's focused field.
		a.Invalidate()
		return
	}
	a.selID = id
	a.captured = false
	a.Invalidate()
}

func (a *App) normalizeOrder() {
	seen := map[string]bool{}
	var order []string
	for _, id := range a.order {
		if seen[id] {
			continue
		}
		if _, ok := a.reg.Get(id); ok {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, t := range a.reg.Tools() {
		if !seen[t.ID()] {
			order = append(order, t.ID())
		}
	}
	a.order = order
	for id := range a.hidden {
		if _, ok := a.reg.Get(id); !ok {
			delete(a.hidden, id)
		}
	}
}

func (a *App) visibleTools() []tool.Tool {
	out := make([]tool.Tool, 0, len(a.order))
	for _, id := range a.order {
		if a.hidden[id] {
			continue
		}
		if t, ok := a.reg.Get(id); ok {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) savePrefs() {
	p, err := prefs.Load()
	if err != nil {
		p = prefs.Settings{Version: prefs.CurrentVersion}
	}
	p.Theme = a.mode.String()
	p.RailWidth = a.railWidth
	p.RailCollapsed = a.railCollapsed
	a.upd.mu.Lock()
	p.UpdateCheckOff = a.upd.autoOff
	a.upd.mu.Unlock()
	p.FontScale = int(a.fontScale*100 + 0.5)
	p.IndentWidth = ui.IndentWidth()
	p.ToolOrder = append([]string(nil), a.order...)
	p.ToolHidden = p.ToolHidden[:0]
	for id := range a.hidden {
		p.ToolHidden = append(p.ToolHidden, id)
	}
	if err := prefs.Save(p); err != nil {
		slog.Warn("settings: save layout", "err", err)
	}
}

func (a *App) CaptureKeyboard(on bool) { a.captured = on }

func (a *App) CaptureTab(on bool) { a.tabCaptured = on }

func (a *App) OpenSearch() { a.openSearch(layout.Context{}) }

// ---------------------------------------------------------------------------

func (a *App) tool() tool.Tool {
	if t, ok := a.reg.Get(a.selID); ok {
		return t
	}
	if vis := a.visibleTools(); len(vis) > 0 {
		a.selID = vis[0].ID()
		return vis[0]
	}
	return a.reg.Tools()[0]
}

// Text size runs from fontMin to fontMax in fontStepSize steps. The rail has
// a − 100% + stepper (click the number to reset); Cmd/Ctrl + - 0 do the same.
const (
	fontMin      = 0.8
	fontMax      = 1.25
	fontStepSize = 0.05
)

func (a *App) stepFont(dir int) {
	steps := math.Round(a.fontScale/fontStepSize) + float64(dir)
	a.setFontScale(steps * fontStepSize)
}

func (a *App) setFontScale(v float64) {
	v = math.Round(v*100) / 100
	if v < fontMin {
		v = fontMin
	}
	if v > fontMax {
		v = fontMax
	}
	a.fontScale = v
	a.savePrefs()
	a.Invalidate()
}

func (a *App) toggleTheme() {
	if a.mode == theme.Dark {
		a.mode = theme.Light
	} else {
		a.mode = theme.Dark
	}
	a.th = theme.Get(a.mode)
	a.ui.SetTheme(a.th)
	a.savePrefs()
	a.Invalidate()
}

func (a *App) layout(gtx layout.Context) {
	gtx.Metric.PxPerSp = float32(float64(gtx.Metric.PxPerSp) * a.fontScale)
	gtx.Metric.PxPerDp = float32(float64(gtx.Metric.PxPerDp) * a.fontScale)
	a.lastPxPerDp = gtx.Metric.PxPerDp
	if !a.railCollapsed {
		w, changed, ended := a.railSplit.Update(gtx, a.railWidth, +1)
		if changed {
			a.railWidth = min(max(w, 170), 360)
		}
		if ended {
			a.savePrefs()
		}
	}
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
	if !a.railCollapsed {
		a.ui.Splitter(gtx, &a.railSplit, a.railPx(gtx), 0, gtx.Constraints.Max.Y)
	}

	if a.requestContentFocus {
		a.requestContentFocus = false
		a.focus = focusContent
	}

	if a.search.open {
		a.search.palette(gtx, a)
	}
	a.drawToasts(gtx)
}

func (a *App) railPx(gtx layout.Context) int {
	if a.railCollapsed {
		return gtx.Dp(unit.Dp(62))
	}
	w := a.railWidth
	if w < 170 {
		w = 170
	}
	if w > 360 {
		w = 360
	}
	return gtx.Dp(unit.Dp(w))
}

func (a *App) rail(gtx layout.Context) layout.Dimensions {
	w := a.railPx(gtx)
	h := gtx.Constraints.Max.Y
	gtx.Constraints.Min.X = w
	gtx.Constraints.Max.X = w
	rect := image.Rect(0, 0, w, h)
	ui.Fill(gtx, a.th.Palette.Rail, rect)
	ui.Fill(gtx, a.th.Palette.Border, image.Rect(w-1, 0, w, h))
	semantic.LabelOp("Tools").Add(gtx.Ops)
	pad := unit.Dp(14)
	if a.railCollapsed {
		pad = 9
	}
	return layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(12), Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.brand(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.searchButton(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.toolList(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railUpdate(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railFooter(gtx)
			}),
		)
	})
}

func (a *App) brand(gtx layout.Context) layout.Dimensions {
	for a.collapseClick.Clicked(gtx) {
		a.railCollapsed = !a.railCollapsed
		a.savePrefs()
		a.Invalidate()
	}
	if a.railCollapsed {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.logo(gtx, gtx.Dp(unit.Dp(32)))
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.IconBtn(gtx, &a.collapseClick, ui.IconPanelLeft, "Expand sidebar", "", 26, false)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.logo(gtx, gtx.Dp(unit.Dp(32)))
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(32)
			return ui.AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "tools", a.th.Type.Large, a.th.Palette.Fg, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.IconBtn(gtx, &a.collapseClick, ui.IconPanelLeftOn, "Collapse sidebar", "", 24, false)
		}),
	)
}

// logo is the product mark: four tiles for the tools that live in the shell.
func (a *App) logo(gtx layout.Context, size int) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	rect := image.Rectangle{Max: image.Pt(size, size)}
	ui.RRect(gtx, a.th.Palette.PanelRaised, rect, gtx.Dp(9))
	ui.Border(gtx, a.th.Palette.Border, rect, gtx.Dp(9), 1)
	tile := size / 4
	gap := (size - tile*2) / 3
	cols := [4]color.NRGBA{
		a.th.Palette.Accent,
		a.th.Palette.Accent,
		a.th.Palette.Accent,
		a.th.Palette.Faint,
	}
	cols[1].A = 0xc0
	cols[2].A = 0x70
	for i := 0; i < 4; i++ {
		x := gap + (i%2)*(tile+gap)
		y := gap + (i/2)*(tile+gap)
		ui.RRect(gtx, cols[i], image.Rect(x, y, x+tile, y+tile), gtx.Dp(2))
	}
	return layout.Dimensions{Size: rect.Size()}
}

func (a *App) searchButton(gtx layout.Context) layout.Dimensions {
	for a.searchClick.Clicked(gtx) {
		a.openSearch(gtx)
	}
	return a.searchClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(36)
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
		bg := a.th.Palette.Panel
		if a.searchClick.Hovered() {
			bg = a.th.Palette.PanelRaised
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(a.th.RadiusSmall))
		ui.Border(gtx, a.th.Palette.Border, rect, gtx.Dp(a.th.RadiusSmall), 1)
		d := ui.CenterRow(gtx, rect, unit.Dp(10), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.SearchIcon(gtx, a.th.Palette.Muted, 16)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if a.railCollapsed {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}
					return a.ui.Label(gtx, "Search", a.th.Type.Small, a.th.Palette.Muted, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.railCollapsed {
						return layout.Dimensions{}
					}
					return shortcut(gtx, a.ui, a.th, shortcutLabel())
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp("Search all tools").Add(gtx.Ops)
		semantic.DescriptionOp("Opens the global search palette. Keyboard shortcut: " + shortcutLabel()).Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(rect.Dx(), rect.Dy()), Baseline: d.Baseline}
	})
}

func (a *App) toolList(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	if a.customizeOpen {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.editHeader),
			layout.Rigid(a.editList),
		)
	}
	var children []layout.FlexChild
	if !a.railCollapsed {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(6), Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "TOOLS", a.th.Type.Micro, a.th.Palette.Faint, false)
			})
		}))
	}
	for _, t := range a.visibleTools() {
		t := t
		idx := 0
		for i, cand := range a.reg.Tools() {
			if cand.ID() == t.ID() {
				idx = i
				break
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.railItem(gtx, t, idx, t.ID() == a.selID && !a.settings.open)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(3))}.Layout(gtx, children...)
}

func (a *App) railItem(gtx layout.Context, t tool.Tool, idx int, sel bool) layout.Dimensions {
	focused := sel && a.focus == focusRail && !a.search.open
	for a.railClicks[idx].Clicked(gtx) {
		a.settings.open = false
		a.selID = t.ID()
		a.focus = focusContent
		a.captured = false
		a.requestContentFocus = true
		a.Invalidate()
	}
	return a.railClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(unit.Dp(38))
		rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
		bg := color.NRGBA{}
		if sel {
			bg = a.th.Palette.Selection
		} else if a.railClicks[idx].Hovered() {
			bg = a.th.Palette.PanelRaised
		}
		if bg.A > 0 {
			ui.RRect(gtx, bg, rect, gtx.Dp(7))
		}
		if focused {
			ui.FocusRing(gtx, a.th.Palette.Focus, rect, gtx.Dp(7))
		}
		func() {
			ui.CenterRow(gtx, rect, unit.Dp(6), unit.Dp(6), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(unit.Dp(26))
						iconBg := a.th.Palette.PanelRaised
						iconFg := a.th.Palette.Muted
						if sel {
							iconBg = a.th.Palette.Accent
							iconFg = a.th.Palette.AccentFg
						}
						return ui.CenterBox(gtx, image.Pt(sz, sz), func(gtx layout.Context) layout.Dimensions {
							box := image.Rect(0, 0, sz, sz)
							ui.RRect(gtx, iconBg, box, gtx.Dp(6))
							return ui.CenterBox(gtx, box.Size(), func(gtx layout.Context) layout.Dimensions {
								return a.ui.Label(gtx, t.Icon().Glyph, unit.Sp(12), iconFg, true)
							})
						})
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(9)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if a.railCollapsed {
							return layout.Dimensions{Size: gtx.Constraints.Min}
						}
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
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (a *App) railFooter(gtx layout.Context) layout.Dimensions {
	label := "Light"
	if a.mode == theme.Light {
		label = "Dark"
	}
	for a.themeClick.Clicked(gtx) {
		a.toggleTheme()
	}
	for a.customizeClick.Clicked(gtx) {
		if a.customizeOpen {
			a.closeCustomize()
		} else {
			a.startCustomize()
		}
	}
	for a.settingsClick.Clicked(gtx) {
		if a.settings.open {
			a.closeSettings()
		} else {
			a.openSettings()
		}
	}
	for a.fontClick.Clicked(gtx) {
		a.setFontScale(1)
	}
	for a.fontDown.Clicked(gtx) {
		a.stepFont(-1)
	}
	for a.fontUp.Clicked(gtx) {
		a.stepFont(1)
	}
	if a.railCollapsed {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.themeClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(34), gtx.Dp(30)))
					layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.ui.ThemeIcon(gtx, a.th.Palette.Muted, 16)
					})
					semantic.ClassOp(semantic.Button).Add(gtx.Ops)
					semantic.LabelOp(label + " mode").Add(gtx.Ops)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.fontStep(gtx, &a.fontUp, "A+", "Larger text", 34, 22, a.fontScale < fontMax-0.001)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.fontStep(gtx, &a.fontDown, "A−", "Smaller text", 34, 22, a.fontScale > fontMin+0.001)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.IconBtn(gtx, &a.settingsClick, ui.IconSettings, "Settings", ui.Key(","), 30, a.settings.open)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.customizeClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(34), gtx.Dp(30)))
					layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.ui.Label(gtx, "⋯", unit.Sp(16), a.th.Palette.Muted, false)
					})
					semantic.ClassOp(semantic.Button).Add(gtx.Ops)
					semantic.LabelOp("Customize sidebar").Add(gtx.Ops)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				})
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.IconBtn(gtx, &a.themeClick, ui.IconTheme, label+" mode", ui.Key("Shift+L"), 28, false)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.fontStepper(gtx)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(2)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.IconBtn(gtx, &a.settingsClick, ui.IconSettings, "Settings", ui.Key(","), 28, a.settings.open)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.MoreButton(gtx, &a.customizeClick, "Customize sidebar", 28, false)
		}),
	)
}

// fontStepper draws "− 100% +" for the expanded rail.
func (a *App) fontStepper(gtx layout.Context) layout.Dimensions {
	h := 28
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.fontStep(gtx, &a.fontDown, "−", "Smaller text", 20, h, a.fontScale > fontMin+0.001)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.fontClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(38), gtx.Dp(unit.Dp(h))))
				if a.fontClick.Hovered() {
					ui.RRect(gtx, a.th.Palette.PanelRaised, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(5))
				}
				pct := int(a.fontScale*100 + 0.5)
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.ui.Label(gtx, fmt.Sprintf("%d%%", pct), unit.Sp(10), a.th.Palette.Muted, false)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp(fmt.Sprintf("Text size %d%%", pct)).Add(gtx.Ops)
				semantic.DescriptionOp("Reset text size to 100%").Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.fontStep(gtx, &a.fontUp, "+", "Larger text", 20, h, a.fontScale < fontMax-0.001)
		}),
	)
}

func (a *App) fontStep(gtx layout.Context, c *widget.Clickable, glyph, label string, w, h int, enabled bool) layout.Dimensions {
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(h))))
		col := a.th.Palette.Muted
		if !enabled {
			col = a.th.Palette.Faint
		} else if c.Hovered() {
			ui.RRect(gtx, a.th.Palette.PanelRaised, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(5))
			col = a.th.Palette.Fg
		}
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.ui.Label(gtx, glyph, unit.Sp(13), col, false)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.EnabledOp(enabled).Add(gtx.Ops)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	})
}

func (a *App) content(gtx layout.Context) layout.Dimensions {
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	focused := a.focus == focusContent && !a.search.open

	body := image.Rect(0, 0, rect.Max.X, rect.Max.Y)
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		gtx.Constraints.Min = body.Size()
		gtx.Constraints.Max = body.Size()
		off := op.Offset(body.Min).Push(gtx.Ops)
		defer off.Pop()
		if a.settings.open {
			a.settingsView(gtx)
			return
		}
		t := a.tool()
		t.View(tool.Env{
			Theme:  a.th,
			UI:     a.ui,
			Host:   a,
			Active: focused,
			Bounds: body,
		})(gtx)
	}()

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
					txt := shortcutLabel() + " search"
					return a.ui.Label(gtx, txt, a.th.Type.Micro, a.th.Palette.Faint, false)
				}),
			)
		})
	}()
}

// shortcut is a small keycap.
func shortcut(gtx layout.Context, r *ui.Renderer, th *theme.Theme, label string) layout.Dimensions {
	return r.Keycap(gtx, label)
}

// handleKeys owns global navigation. Tool-specific keys are read by the tool
// only when Env.Active is true.
func (a *App) handleKeys(gtx layout.Context) {
	if a.customizeOpen {
		a.handleCustomizeKeys(gtx)
		return
	}
	if a.settings.open && !a.search.open {
		a.settingsKeys(gtx)
	}
	filters := []event.Filter{
		key.Filter{Name: ",", Required: key.ModShortcut},
		key.Filter{Name: "K", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "L", Required: key.ModShortcut | key.ModShift},
		key.Filter{Name: "=", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "+", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "-", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "0", Required: key.ModShortcut},
	}
	if !a.captured || a.search.open {
		filters = append(filters, key.Filter{Name: key.NameEscape})
	}
	if a.search.open || (!a.captured && !a.tabCaptured) {
		filters = append(filters, key.Filter{Name: key.NameTab, Optional: key.ModShift})
	}
	if a.search.open {
		filters = append(filters,
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameHome},
			key.Filter{Name: key.NameEnd},
		)
	} else if !a.captured && a.focus == focusRail {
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
		case e.Name == ",":
			a.openSettings()
		case e.Name == "L" && e.Modifiers.Contain(key.ModShortcut|key.ModShift):
			a.toggleTheme()
		case (e.Name == "=" || e.Name == "+") && e.Modifiers.Contain(key.ModShortcut):
			a.stepFont(1)
		case e.Name == "-" && e.Modifiers.Contain(key.ModShortcut):
			a.stepFont(-1)
		case e.Name == "0" && e.Modifiers.Contain(key.ModShortcut):
			a.setFontScale(1)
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
				a.captured = false
				gtx.Execute(key.FocusCmd{})
			}
		case e.Name == key.NameUpArrow:
			if a.search.open {
				a.search.move(-1, a)
			} else if a.focus == focusRail {
				a.moveRail(-1)
				a.captured = false
			}
		case e.Name == key.NameDownArrow:
			if a.search.open {
				a.search.move(1, a)
			} else if a.focus == focusRail {
				a.moveRail(1)
				a.captured = false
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

func (a *App) moveRail(delta int) {
	vis := a.visibleTools()
	if len(vis) == 0 {
		return
	}
	cur := 0
	for i, t := range vis {
		if t.ID() == a.selID {
			cur = i
			break
		}
	}
	cur = (cur + delta + len(vis)) % len(vis)
	a.selID = vis[cur].ID()
}

func shellRectLayout(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	return w(gtx)
}

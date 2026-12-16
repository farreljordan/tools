package shell

import (
	"fmt"
	"image"
	"io"
	"math"
	"runtime"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/logging"
	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
	"github.com/farreljordan/tools/internal/version"
)

// The Settings page belongs to the shell. It shows the shell's own settings
// (appearance, sidebar) and then one section per tool that implements
// tool.Configurable, drawn with the same controls. It replaces the content
// area while open; Esc or the close button returns to the tool.

type settingsPage struct {
	open   bool
	list   widget.List
	clicks map[string]*widget.Clickable
	close  widget.Clickable
}

func (s *settingsPage) btn(id string) *widget.Clickable {
	if s.clicks == nil {
		s.clicks = map[string]*widget.Clickable{}
	}
	c, ok := s.clicks[id]
	if !ok {
		c = new(widget.Clickable)
		s.clicks[id] = c
	}
	return c
}

func (a *App) openSettings() {
	a.settings.open = true
	a.settings.list.Position = layout.Position{}
	a.captured = false
	a.Invalidate()
}

func (a *App) closeSettings() {
	a.settings.open = false
	a.Invalidate()
}

// shellSettings are the shell's own settings, in the same form tools use.
func (a *App) shellSettings() []tool.Setting {
	themeChoice := 0
	if a.mode == theme.Light {
		themeChoice = 1
	}
	sizes := []float64{0.8, 0.9, 1, 1.1, 1.25}
	sizeChoice := -1
	var sizeOpts []string
	for i, v := range sizes {
		sizeOpts = append(sizeOpts, fmt.Sprintf("%d%%", int(math.Round(v*100))))
		if math.Abs(a.fontScale-v) < 0.001 {
			sizeChoice = i
		}
	}
	collapsed := a.railCollapsed
	indentSizes := []int{2, 4, 8}
	indentChoice := 1
	for i, n := range indentSizes {
		if ui.IndentWidth() == n {
			indentChoice = i
		}
	}
	return []tool.Setting{
		{Label: "Theme", Hint: "Also " + ui.Key("Shift+L"), Kind: tool.SettingChoice, Options: []string{"Dark", "Light"}, Choice: themeChoice, Set: func(v int) {
			if (v == 1) != (a.mode == theme.Light) {
				a.toggleTheme()
			}
		}},
		{Label: "Text size", Hint: fmt.Sprintf("Now %d%% · %s and %s step by 5%%", int(math.Round(a.fontScale*100)), ui.Key("+"), ui.Key("−")), Kind: tool.SettingChoice, Options: sizeOpts, Choice: sizeChoice, Set: func(v int) {
			a.setFontScale(sizes[v])
		}},
		{Label: "Indent width", Hint: "Spaces inserted by Tab, removed by Shift+Tab in text editors", Kind: tool.SettingChoice, Options: []string{"2 spaces", "4 spaces", "8 spaces"}, Choice: indentChoice, Set: func(v int) {
			ui.SetIndentWidth(indentSizes[v])
			a.savePrefs()
			a.Invalidate()
		}},
		{Label: "Collapse sidebar", Hint: "Show only tool icons", Kind: tool.SettingToggle, On: collapsed, Set: func(v int) {
			a.railCollapsed = v == 1
			a.savePrefs()
			a.Invalidate()
		}},
	}
}

type settingsSection struct {
	id, title string
	items     []tool.Setting
	extra     layout.Widget
}

func (a *App) settingsSections() []settingsSection {
	secs := []settingsSection{{id: "shell", title: "General", items: a.shellSettings(), extra: func(gtx layout.Context) layout.Dimensions {
		c := a.settings.btn("customize")
		for c.Clicked(gtx) {
			a.customizeOpen = true
			a.customizeSel = 0
		}
		return a.settingRow(gtx, "Tools in the sidebar", "Reorder or hide tools", func(gtx layout.Context) layout.Dimensions {
			return a.ui.Button(gtx, c, ui.ButtonStyle{Label: "Customize…", Compact: true})
		})
	}}}
	secs = append(secs, settingsSection{id: "updates", title: "Updates", items: a.updateSettings(), extra: a.updatesSection})
	secs = append(secs, settingsSection{id: "logs", title: "Diagnostics", extra: a.logsSection})
	for _, t := range a.reg.Tools() {
		if c, ok := t.(tool.Configurable); ok {
			if items := c.Settings(); len(items) > 0 {
				secs = append(secs, settingsSection{id: t.ID(), title: t.Name(), items: items})
			}
		}
	}
	return secs
}

func (a *App) settingsKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: ",", Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			a.closeSettings()
		}
	}
}

// settingsView draws the page in the content area.
func (a *App) settingsView(gtx layout.Context) layout.Dimensions {
	th := a.th
	p := th.Palette
	size := gtx.Constraints.Max
	ui.Fill(gtx, p.Bg, image.Rectangle{Max: size})
	for a.settings.close.Clicked(gtx) {
		a.closeSettings()
	}
	headH := gtx.Dp(56)
	head := image.Rect(0, 0, size.X, headH)
	ui.Fill(gtx, p.BorderSoft, image.Rect(0, headH-1, size.X, headH))
	ui.CenterRow(gtx, head, unit.Dp(28), unit.Dp(16), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "Settings", th.Type.Large, p.Fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Label(gtx, "Esc to close  ", th.Type.Micro, p.Faint, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.IconBtn(gtx, &a.settings.close, ui.IconClose, "Close settings", "Esc", 28, false)
			}),
		)
	})
	secs := a.settingsSections()
	body := image.Rect(0, headH, size.X, size.Y)
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		return a.ui.List(gtx, &a.settings.list, len(secs), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(28), Right: unit.Dp(28), Top: unit.Dp(18), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(720))
				return a.settingsSection(gtx, secs[i])
			})
		})
	})
	semantic.LabelOp("Settings").Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func (a *App) settingsSection(gtx layout.Context, sec settingsSection) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.SectionHeader(gtx, sec.title)
		}),
	}
	for _, it := range sec.items {
		it := it
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.settingControl(gtx, sec.id, it)
		}))
	}
	if sec.extra != nil {
		children = append(children, layout.Rigid(sec.extra))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// settingRow lays out label + hint on the left and a control on the right.
func (a *App) settingRow(gtx layout.Context, label, hint string, control layout.Widget) layout.Dimensions {
	th := a.th
	return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.ui.Label(gtx, label, th.Type.Body, th.Palette.Fg, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if hint == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.ui.LabelMax(gtx, hint, th.Type.Small, th.Palette.Faint, false, 2)
						})
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
			layout.Rigid(control),
		)
	})
}

func (a *App) settingControl(gtx layout.Context, section string, it tool.Setting) layout.Dimensions {
	id := section + "/" + it.Label
	switch it.Kind {
	case tool.SettingChoice:
		segs := make([]ui.Segment, len(it.Options))
		for i, o := range it.Options {
			c := a.settings.btn(id + "/" + o)
			for c.Clicked(gtx) {
				if it.Set != nil {
					it.Set(i)
				}
			}
			segs[i] = ui.Segment{Label: o, Click: c}
		}
		return a.settingRow(gtx, it.Label, it.Hint, func(gtx layout.Context) layout.Dimensions {
			return a.ui.Segmented(gtx, ui.ControlCompactH, 0, it.Choice, segs...)
		})
	default:
		c := a.settings.btn(id)
		for c.Clicked(gtx) {
			if it.Set != nil {
				v := 1
				if it.On {
					v = 0
				}
				it.Set(v)
			}
		}
		// The whole row toggles, not just the switch.
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if c.Hovered() {
				pointer.CursorPointer.Add(gtx.Ops)
			}
			return a.settingRow(gtx, it.Label, it.Hint, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Switch(gtx, it.Label, it.On, c.Hovered())
			})
		})
	}
}

// logsSection shows where the app writes its log and lets the user copy or
// open it without hunting through the OS config folders.
func (a *App) logsSection(gtx layout.Context) layout.Dimensions {
	th := a.th
	p := th.Palette
	logPath := logging.Path()
	copyBtn := a.settings.btn("logs.copy")
	diagBtn := a.settings.btn("logs.diag")
	openBtn := a.settings.btn("logs.open")
	for copyBtn.Clicked(gtx) {
		if logPath == "" {
			a.Notify("Log path is unavailable", ui.LevelError)
			continue
		}
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(logPath))})
		a.Notify("Copied log path", ui.LevelSuccess)
	}
	for diagBtn.Clicked(gtx) {
		diag := fmt.Sprintf("tools diagnostics\nVersion: %s\nOS: %s/%s\nGo: %s\nTheme: %s\nText: %d%%\nPxPerDp: %.3f\nLog: %s\n",
			version.Current(), runtime.GOOS, runtime.GOARCH, runtime.Version(), a.mode, int(math.Round(a.fontScale*100)), a.lastPxPerDp, logPath)
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(diag))})
		a.Notify("Copied diagnostics", ui.LevelSuccess)
	}
	for openBtn.Clicked(gtx) {
		if err := logging.Reveal(); err != nil {
			a.Notify("Could not open logs: "+err.Error(), ui.LevelError)
		}
	}
	return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.settingRow(gtx, "Log file", "Errors and UI messages are appended here. Copy the path and send the file when reporting a problem.", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(6)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.ui.Button(gtx, copyBtn, ui.ButtonStyle{Label: "Copy path", Compact: true})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.ui.Button(gtx, diagBtn, ui.ButtonStyle{Label: "Copy diagnostics", Compact: true})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.ui.Button(gtx, openBtn, ui.ButtonStyle{Label: "Open folder", Compact: true, Variant: ui.BtnSecondary})
						}),
					)
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if logPath == "" {
					return a.ui.Label(gtx, "Log path unavailable", th.Type.Small, p.Error, false)
				}
				return a.ui.LabelMax(gtx, logPath, th.Type.Small, p.Faint, true, 2)
			}),
		)
	})
}

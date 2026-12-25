package shell

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"runtime"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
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
//
// Everything is on one page, so nothing hides behind a category. The index on
// the left jumps to a section and follows the scroll position. ↑↓ walk the
// settings, Space toggles and ←→ change a choice.

type settingsPage struct {
	open bool
	list widget.List
	// row is the setting the keyboard is on, -1 before the first arrow key.
	row int
	// jumped is the section last picked in the index. It stays marked until
	// the page is scrolled away from jumpPos: the last sections cannot reach
	// the top of the page.
	jumped  int
	jumpPos layout.Position
	clicks  map[string]*widget.Clickable
	close   widget.Clickable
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
	a.settings.row, a.settings.jumped = -1, -1
	a.captured = false
	a.Invalidate()
}

func (a *App) closeSettings() {
	a.settings.open = false
	a.Invalidate()
}

// shellSettings are the shell's own settings, in the same form tools use.
func (a *App) shellSettings() []tool.Setting {
	b := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	indentSizes := []int{2, 4, 8}
	indentChoice := 1
	for i, n := range indentSizes {
		if ui.IndentWidth() == n {
			indentChoice = i
		}
	}
	return []tool.Setting{
		{Label: "Theme", Shortcut: ui.Key("Shift+L"), Kind: tool.SettingChoice, Options: []string{"Dark", "Light"}, Choice: b(a.mode == theme.Light), Set: func(v int) {
			if (v == 1) != (a.mode == theme.Light) {
				a.toggleTheme()
			}
		}},
		{Label: "Animations", Hint: "Short transitions when something opens or changes", Kind: tool.SettingToggle, On: !a.motionOff, Set: func(v int) {
			a.motionOff = v == 0
			a.ui.SetMotion(!a.motionOff)
			a.savePrefs()
			a.Invalidate()
		}},
		{Label: "Indent width", Hint: "Spaces added by Tab and removed by Shift+Tab", Kind: tool.SettingChoice, Options: []string{"2", "4", "8"}, Choice: indentChoice, Set: func(v int) {
			ui.SetIndentWidth(indentSizes[v])
			a.savePrefs()
			a.Invalidate()
		}},
		{Label: "Collapse sidebar", Hint: "Show only tool icons", Kind: tool.SettingToggle, On: a.railCollapsed, Set: func(v int) {
			a.railCollapsed = v == 1
			a.savePrefs()
			a.Invalidate()
		}},
	}
}

type settingsSection struct {
	id, title string
	icon      ui.Icon
	rows      []settingsRow
}

// settingsRow is one line of the page: a described setting, or any widget
// for rows with buttons. A row with neither is its section's title.
type settingsRow struct {
	sec  int
	item *tool.Setting
	w    layout.Widget
}

func (a *App) settingsSections() []settingsSection {
	items := func(list []tool.Setting) []settingsRow {
		rows := make([]settingsRow, len(list))
		for i := range list {
			rows[i].item = &list[i]
		}
		return rows
	}
	shell := items(a.shellSettings())
	general := append([]settingsRow{shell[0], {w: a.textSizeRow}}, shell[1:]...)
	general = append(general, settingsRow{w: a.customizeRow})
	secs := []settingsSection{{id: "shell", title: "General", icon: ui.IconSettings, rows: general}}
	for _, t := range a.reg.Tools() {
		c, ok := t.(tool.Configurable)
		if !ok {
			continue
		}
		if list := c.Settings(); len(list) > 0 {
			t := t
			// The tool's own glyph, as in the sidebar.
			glyph := func(gtx layout.Context, col color.NRGBA, size int) {
				ui.CenterBox(gtx, image.Pt(size, size), func(gtx layout.Context) layout.Dimensions {
					return a.ui.Strong(gtx, t.Icon().Glyph, a.th.Type.Small, col, true)
				})
			}
			secs = append(secs, settingsSection{id: t.ID(), title: t.Name(), icon: glyph, rows: items(list)})
		}
	}
	return append(secs,
		settingsSection{id: "updates", title: "Updates", icon: ui.IconUpdate, rows: append([]settingsRow{{w: a.updatesSection}}, items(a.updateSettings())...)},
		settingsSection{id: "logs", title: "Diagnostics", icon: ui.IconReport, rows: []settingsRow{{w: a.logsSection}}},
	)
}

func (a *App) textSizeRow(gtx layout.Context) layout.Dimensions {
	return a.settingRow(gtx, "Text size", ui.Key("+")+"  "+ui.Key("−"), "Scales the whole window. Click the number to reset", a.fontStepper)
}

func (a *App) customizeRow(gtx layout.Context) layout.Dimensions {
	c := a.settings.btn("customize")
	for c.Clicked(gtx) {
		a.closeSettings()
		a.startCustomize()
	}
	return a.settingRow(gtx, "Tools in the sidebar", "", "Reorder or hide tools", func(gtx layout.Context) layout.Dimensions {
		return a.ui.Button(gtx, c, ui.ButtonStyle{Label: "Customize…", Icon: ui.IconEdit, Compact: true})
	})
}

func (a *App) settingsKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: ",", Required: key.ModShortcut},
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameLeftArrow},
			key.Filter{Name: key.NameRightArrow},
			key.Filter{Name: key.NameSpace},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape, ",":
			a.closeSettings()
			return
		case key.NameUpArrow:
			a.moveSetting(-1)
		case key.NameDownArrow:
			a.moveSetting(1)
		case key.NameLeftArrow:
			a.changeSetting(-1, false)
		case key.NameRightArrow:
			a.changeSetting(1, false)
		case key.NameSpace:
			a.changeSetting(1, true)
		}
	}
}

// settingsRows is the page as one flat list, a title row before each section.
func settingsRows(secs []settingsSection) []settingsRow {
	var rows []settingsRow
	for i, sec := range secs {
		rows = append(rows, settingsRow{sec: i})
		for _, r := range sec.rows {
			r.sec = i
			rows = append(rows, r)
		}
	}
	return rows
}

// moveSetting moves the keyboard to the next setting it can change.
func (a *App) moveSetting(delta int) {
	s := &a.settings
	rows := settingsRows(a.settingsSections())
	for i := s.row + delta; i >= 0 && i < len(rows); i += delta {
		if rows[i].item == nil {
			continue
		}
		s.row = i
		first, count := s.list.Position.First, s.list.Position.Count
		if i <= first || i >= first+count-1 {
			// Keep a row of context above when scrolling to it.
			s.list.ScrollTo(max(i-1, 0))
		}
		break
	}
	a.Invalidate()
}

// changeSetting flips a toggle or steps a choice. wrap lets Space cycle.
func (a *App) changeSetting(delta int, wrap bool) {
	rows := settingsRows(a.settingsSections())
	if a.settings.row < 0 || a.settings.row >= len(rows) {
		return
	}
	it := rows[a.settings.row].item
	if it == nil || it.Set == nil {
		return
	}
	if it.Kind == tool.SettingToggle {
		on := !it.On
		if !wrap {
			on = delta > 0
		}
		if on != it.On {
			v := 0
			if on {
				v = 1
			}
			it.Set(v)
		}
		return
	}
	n := len(it.Options)
	v := it.Choice + delta
	if wrap {
		v = (v + n) % n
	}
	if v >= 0 && v < n && v != it.Choice {
		it.Set(v)
	}
}

const (
	settingsMaxW  unit.Dp = 600 // short enough to follow a label to its control
	settingsNavW  unit.Dp = 176
	settingsNavAt unit.Dp = 620 // narrower pages drop the index
)

// settingsView draws the page in the content area.
func (a *App) settingsView(gtx layout.Context) layout.Dimensions {
	th := a.th
	p := th.Palette
	size := gtx.Constraints.Max
	ui.Fill(gtx, p.Bg, image.Rectangle{Max: size})
	for a.settings.close.Clicked(gtx) {
		a.closeSettings()
	}
	headH := gtx.Dp(ui.ToolbarH)
	head := image.Rect(0, 0, size.X, headH)
	ui.Fill(gtx, p.BorderSoft, image.Rect(0, headH-1, size.X, headH))
	ui.CenterRow(gtx, head, unit.Dp(20), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Strong(gtx, "Settings", th.Type.Medium, p.Fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.IconBtn(gtx, &a.settings.close, ui.IconClose, "Close settings", "Esc", 28, false)
			}),
		)
	})
	secs := a.settingsSections()
	rows := settingsRows(secs)
	x := 0
	if size.X >= gtx.Dp(settingsNavAt) {
		x = gtx.Dp(settingsNavW)
		ui.Region(gtx, image.Rect(0, headH, x, size.Y), func(gtx layout.Context) layout.Dimensions {
			return a.settingsNav(gtx, secs, rows)
		})
	}
	body := image.Rect(x, headH, size.X, size.Y)
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		return a.ui.List(gtx, &a.settings.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			in := layout.Inset{Left: unit.Dp(20), Right: unit.Dp(24)}
			if i == len(rows)-1 {
				in.Bottom = 28
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(settingsMaxW))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return a.settingsRow(gtx, secs[rows[i].sec], rows[i], i)
			})
		})
	})
	semantic.LabelOp("Settings").Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

// settingsNav is the index: one entry per section.
func (a *App) settingsNav(gtx layout.Context, secs []settingsSection, rows []settingsRow) layout.Dimensions {
	s := &a.settings
	titles := make([]int, len(secs))
	for i, r := range rows {
		if r.item == nil && r.w == nil {
			titles[r.sec] = i
		}
	}
	for i, sec := range secs {
		for s.btn("nav/" + sec.id).Clicked(gtx) {
			s.list.ScrollTo(titles[i])
			s.jumped, s.row = i, -1
			s.jumpPos = layout.Position{First: -1}
			a.Invalidate()
		}
	}
	pos := s.list.Position
	cur := 0
	if pos.First < len(rows) {
		cur = rows[pos.First].sec
	}
	if s.jumped >= 0 {
		switch {
		case s.jumpPos.First < 0:
			// The list has not laid out the jump yet: learn where it ends
			// up on the next frame.
			s.jumpPos = layout.Position{First: -2}
			cur = s.jumped
			a.Invalidate()
		case s.jumpPos.Count == 0:
			s.jumpPos = pos
			cur = s.jumped
		case pos.First == s.jumpPos.First && pos.Offset == s.jumpPos.Offset:
			cur = s.jumped
		default:
			s.jumped = -1
		}
	}
	h, gap, pad := gtx.Dp(32), gtx.Dp(2), gtx.Dp(12)
	w := gtx.Constraints.Max.X
	at := a.ui.Tween(gtx, &s.jumped, float32(cur))
	hy := pad + int(at*float32(h+gap)+0.5)
	ui.RRect(gtx, a.th.Palette.PanelRaised, image.Rect(pad, hy, w, hy+h), gtx.Dp(a.th.RadiusSmall))
	for i, sec := range secs {
		c := s.btn("nav/" + sec.id)
		y := pad + i*(h+gap)
		rect := image.Rect(pad, y, w, y+h)
		ui.Region(gtx, rect, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				col := a.th.Palette.Muted
				if i == cur || c.Hovered() {
					col = a.th.Palette.Fg
				}
				if c.Hovered() {
					pointer.CursorPointer.Add(gtx.Ops)
				}
				ui.CenterRow(gtx, image.Rectangle{Max: rect.Size()}, unit.Dp(9), unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.IconBox(gtx, sec.icon, col, 18)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(9)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.ui.Label(gtx, sec.title, a.th.Type.Body, col, false)
						}),
					)
				})
				semantic.ClassOp(semantic.Button).Add(gtx.Ops)
				semantic.LabelOp("Go to " + sec.title).Add(gtx.Ops)
				semantic.SelectedOp(i == cur).Add(gtx.Ops)
				return layout.Dimensions{Size: rect.Size()}
			})
		})
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) settingsRow(gtx layout.Context, sec settingsSection, r settingsRow, i int) layout.Dimensions {
	if r.item == nil && r.w == nil {
		top := unit.Dp(30)
		if r.sec == 0 {
			top = 16
		}
		return layout.Inset{Top: top, Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.ui.Strong(gtx, sec.title, a.th.Type.Medium, a.th.Palette.Fg, false)
		})
	}
	w := r.w
	if w == nil {
		w = func(gtx layout.Context) layout.Dimensions { return a.settingControl(gtx, sec.id, *r.item) }
	}
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	if i == a.settings.row {
		bleed := gtx.Dp(10)
		ui.RRect(gtx, a.th.Palette.PanelRaised, image.Rect(-bleed, 1, d.Size.X+bleed, d.Size.Y), gtx.Dp(a.th.RadiusSmall))
	}
	ui.Fill(gtx, a.th.Palette.BorderSoft, image.Rect(0, 0, d.Size.X, 1))
	call.Add(gtx.Ops)
	return d
}

// settingRow lays out label, shortcut and hint on the left and a control on
// the right.
func (a *App) settingRow(gtx layout.Context, label, sc, hint string, control layout.Widget) layout.Dimensions {
	th := a.th
	gtx.Constraints.Min.Y = 0
	return layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(8)}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.ui.Label(gtx, label, th.Type.Body, th.Palette.Fg, false)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.ui.Keycap(gtx, sc)
							}),
						)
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
		if section == "shell" && it.Label == "Theme" {
			segs[0].Icon, segs[1].Icon = ui.IconMoon, ui.IconSun
		}
		return a.settingRow(gtx, it.Label, it.Shortcut, it.Hint, func(gtx layout.Context) layout.Dimensions {
			return a.ui.Segmented(gtx, ui.ControlCompactH, 40, it.Choice, segs...)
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
			return a.settingRow(gtx, it.Label, it.Shortcut, it.Hint, func(gtx layout.Context) layout.Dimensions {
				return a.ui.Switch(gtx, c, it.Label, it.On, c.Hovered())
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
		a.ui.Confirm(gtx, copyBtn)
		a.Notify("Copied log path", ui.LevelSuccess)
	}
	for diagBtn.Clicked(gtx) {
		diag := fmt.Sprintf("tools diagnostics\nVersion: %s\nOS: %s/%s\nGo: %s\nTheme: %s\nText: %d%%\nPxPerDp: %.3f\nLog: %s\n",
			version.Current(), runtime.GOOS, runtime.GOARCH, runtime.Version(), a.mode, int(math.Round(a.fontScale*100)), a.lastPxPerDp, logPath)
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(diag))})
		a.ui.Confirm(gtx, diagBtn)
		a.Notify("Copied diagnostics", ui.LevelSuccess)
	}
	for openBtn.Clicked(gtx) {
		if err := logging.Reveal(); err != nil {
			a.Notify("Could not open logs: "+err.Error(), ui.LevelError)
		}
	}
	btn := func(c *widget.Clickable, label string, ic ui.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ui.Button(gtx, c, ui.ButtonStyle{Label: label, Icon: ic, Compact: true})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.settingRow(gtx, "Log file", "", "Errors and messages. Attach it when you report a problem", func(gtx layout.Context) layout.Dimensions {
				return a.ui.Button(gtx, openBtn, ui.ButtonStyle{Label: "Open folder", Icon: ui.IconLibrary, Compact: true})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if logPath == "" {
				return a.ui.Label(gtx, "Log path unavailable", th.Type.Small, p.Error, false)
			}
			return a.ui.LabelMax(gtx, logPath, th.Type.Small, p.Muted, true, 2)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(6)}.Layout(gtx,
				btn(copyBtn, "Copy path", ui.IconLink),
				btn(diagBtn, "Copy diagnostics", ui.IconCopy),
			)
		}),
	)
}

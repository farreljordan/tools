// Package timestamp turns an epoch number or a date into Jakarta time, UTC
// and the formats logs and APIs use, as you type.
package timestamp

import (
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type Tool struct {
	in   widget.Editor
	host tool.Host

	paste, now, clear widget.Clickable
	zone              [2]widget.Clickable
	copies            [len(formats)]widget.Clickable
	list              widget.List
	pasteTag          int

	utc bool // dates without a zone are UTC, not Jakarta

	// The last text read, so an unchanged frame does no parsing.
	seen    string
	seenUTC bool
	got     reading
}

// formats are the result rows, in order. The first two are for reading, the
// rest for pasting somewhere else.
var formats = [...]struct {
	label string
	text  func(t time.Time) string
}{
	{"Jakarta", func(t time.Time) string { return t.In(jakarta).Format(readable) }},
	{"UTC", func(t time.Time) string { return t.UTC().Format(readable) }},
	{"Seconds", func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }},
	{"Milliseconds", func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }},
	{"ISO Jakarta", func(t time.Time) string { return t.In(jakarta).Format(time.RFC3339Nano) }},
	{"ISO UTC", func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }},
}

// readable shows fractions of a second only when there are any.
const readable = "Mon, 2 Jan 2006 15:04:05.999999999"

func New() tool.Tool {
	t := &Tool{}
	t.in.SingleLine = true
	t.in.MaxLen = 4096 // a long log line; more would only slow typing down
	t.list.Axis = layout.Vertical
	if p, err := prefs.Load(); err == nil {
		t.utc = p.TimestampUTC
	}
	return t
}

func (t *Tool) ID() string            { return "timestamp" }
func (t *Tool) Name() string          { return "Timestamp" }
func (t *Tool) Hint() string          { return "Read epoch numbers and dates in Jakarta time and UTC" }
func (t *Tool) Icon() tool.Icon       { return tool.Icon{Glyph: "@"} }
func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return t.layout(gtx, env) }
}

func (t *Tool) location() *time.Location {
	if t.utc {
		return time.UTC
	}
	return jakarta
}

// live reports whether the tool shows the current time: it does until there
// is something to convert.
func (t *Tool) live() bool { return strings.TrimSpace(t.in.Text()) == "" }

// result is the moment on screen.
func (t *Tool) result(now time.Time) (time.Time, bool) {
	if t.live() {
		return now.Truncate(time.Second), true
	}
	if s := t.in.Text(); s != t.seen || t.utc != t.seenUTC {
		t.seen, t.seenUTC = s, t.utc
		t.got = read(s, t.location())
	}
	return t.got.t, t.got.err == ""
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if t.host != nil {
		t.host.CaptureTab(false)
	}
	if env.Active && !gtx.Focused(&t.in) {
		gtx.Execute(key.FocusCmd{Tag: &t.in})
	}
	t.events(gtx, env)

	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, env.Theme.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	barH, sH := gtx.Dp(ui.ToolbarH), gtx.Dp(ui.StatusH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	if body := image.Rect(0, barH, W, H-sH); body.Dy() > 0 {
		ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(body.Size())
			return env.UI.List(gtx, &t.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(20), Bottom: unit.Dp(16), Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					// Values stay near their names in a wide window.
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(680)))
					gtx.Constraints.Min = image.Point{}
					return t.content(gtx, env)
				})
			})
		})
	}
	t.statusBar(gtx, env, image.Rect(0, H-sH, W, H))
	t.tick(gtx)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// tick asks for a frame when the text on screen will next be out of date:
// every second while seconds are shown, otherwise every minute.
func (t *Tool) tick(gtx layout.Context) {
	at, ok := t.result(gtx.Now)
	if !ok {
		return
	}
	next := gtx.Now.Truncate(time.Second).Add(time.Second)
	if d := gtx.Now.Sub(at).Abs(); !t.live() && d >= 61*time.Second {
		next = gtx.Now.Add(time.Minute)
	}
	gtx.Execute(op.InvalidateCmd{At: next})
}

func (t *Tool) events(gtx layout.Context, env tool.Env) {
	for {
		if _, ok := t.in.Update(gtx); !ok {
			break
		}
	}
	for t.paste.Clicked(gtx) {
		t.requestPaste(gtx)
	}
	for t.now.Clicked(gtx) {
		t.useNow(gtx)
	}
	for t.clear.Clicked(gtx) {
		t.in.SetText("")
	}
	for i := range t.zone {
		for t.zone[i].Clicked(gtx) {
			t.setUTC(i == 1)
		}
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &t.pasteTag, Type: "application/text"})
		if !ok {
			break
		}
		if de, ok := ev.(transfer.DataEvent); ok {
			r := de.Open()
			// Four bytes hold any character, so the limit never cuts what fits.
			b, err := io.ReadAll(io.LimitReader(r, int64(t.in.MaxLen)*4))
			r.Close()
			if err != nil || strings.TrimSpace(string(b)) == "" {
				t.notify("Nothing to paste · copy a timestamp or date first", ui.LevelInfo)
				continue
			}
			t.set(strings.TrimSpace(string(b)))
		}
	}
	for i := range t.copies {
		for t.copies[i].Clicked(gtx) {
			t.copy(gtx, env.UI, i)
		}
	}
	if !env.Active {
		return
	}
	filters := []key.Filter{{Name: "V", Required: key.ModShortcut | key.ModShift}}
	for i := range formats {
		filters = append(filters, key.Filter{Name: digit(i), Required: key.ModShortcut})
	}
	for _, f := range filters {
		for {
			ev, ok := gtx.Event(f)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			if e.Name == "V" {
				t.requestPaste(gtx)
				continue
			}
			t.copy(gtx, env.UI, int(e.Name[0]-'1'))
		}
	}
}

func digit(i int) key.Name { return key.Name(rune('1' + i)) }

// set replaces the input and leaves the caret after it.
func (t *Tool) set(s string) {
	t.in.SetText(s)
	n := t.in.Len()
	t.in.SetCaret(n, n)
}

func (t *Tool) requestPaste(gtx layout.Context) {
	gtx.Execute(clipboard.ReadCmd{Tag: &t.pasteTag})
}

func (t *Tool) useNow(gtx layout.Context) {
	t.set(strconv.FormatInt(gtx.Now.UnixMilli(), 10))
}

func (t *Tool) setUTC(on bool) {
	if t.utc == on {
		return
	}
	t.utc = on
	if p, err := prefs.Load(); err == nil {
		p.TimestampUTC = on
		_ = prefs.Save(p)
	}
}

func (t *Tool) copy(gtx layout.Context, u *ui.Renderer, i int) {
	at, ok := t.result(gtx.Now)
	if !ok {
		t.notify("Nothing to copy · "+t.got.err, ui.LevelInfo)
		return
	}
	s := formats[i].text(at)
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	if u != nil {
		u.Confirm(gtx, &t.copies[i])
	}
	t.notify("Copied "+s, ui.LevelSuccess)
}

func (t *Tool) notify(msg string, l ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, l)
	}
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u, th := env.UI, env.Theme
	gap := gtx.Dp(6)
	paste := ui.ButtonStyle{Label: "Paste", Shortcut: ui.Key("Shift+V"), Compact: true, Icon: ui.IconPaste}
	if rect.Dx() < gtx.Dp(unit.Dp(560)) {
		paste.Shortcut = "" // still in the palette; the zone switch needs the room
	}
	left := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, &t.paste, paste),
		u.ButtonItem(gtx, 0, gap, &t.now, ui.ButtonStyle{Label: "Now", Compact: true, Variant: ui.BtnGhost}),
		u.ButtonItem(gtx, 0, gap, &t.clear, ui.ButtonStyle{Label: "Clear", Compact: true, Variant: ui.BtnGhost, Icon: ui.IconClear, IconOnly: true, Disabled: t.in.Len() == 0}),
	}
	segs := []ui.Segment{{Label: "Jakarta", Click: &t.zone[0]}, {Label: "UTC", Click: &t.zone[1]}}
	active := 0
	if t.utc {
		active = 1
	}
	const label = "Dates without a zone"
	right := []ui.ToolbarItem{{
		Width: u.Measure(gtx, label, th.Type.Small, false).X + gtx.Dp(10) + u.SegmentedWidth(gtx, 0, segs...),
		Draw: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(10)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, label, th.Type.Small, th.Palette.Muted, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Segmented(gtx, ui.ControlCompactH, 0, active, segs...)
				}),
			)
		},
	}}
	u.Toolbar(gtx, rect, left, right)
}

func (t *Tool) content(gtx layout.Context, env tool.Env) layout.Dimensions {
	th, u := env.Theme, env.UI
	at, ok := t.result(gtx.Now)
	gap := func(h unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Height: h}.Layout) }
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.input(gtx, env) }),
		gap(20),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			head, col := "", th.Palette.Fg
			switch {
			case t.live():
				head = "Now"
			case ok:
				head = relative(at, gtx.Now)
			default:
				head, col = t.got.err, th.Palette.Error
			}
			return layout.Inset{Left: unit.Dp(rowPad)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Strong(gtx, head, th.Type.Large, col, false)
			})
		}),
		gap(10),
	}
	for i := range formats {
		i := i
		if i == 2 {
			children = append(children, gap(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(gtx.Dp(rowPad), 0, gtx.Constraints.Max.X-gtx.Dp(rowPad), 1))
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
			}), gap(8))
		}
		val := "–"
		if ok {
			val = formats[i].text(at)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.row(gtx, env, i, val, ok)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const (
	rowPad = 10
	labelW = 92 // the column of row names
)

func (t *Tool) input(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(unit.Dp(46)))
	border := th.Palette.Border
	if gtx.Focused(&t.in) {
		border = th.Palette.AccentText
	}
	ui.Box(gtx, rect, gtx.Dp(th.Radius), th.Palette.Panel, border)
	ui.CenterRow(gtx, rect, rowPad+4, rowPad+4, func(gtx layout.Context) layout.Dimensions {
		st := material.Editor(env.UI.Material, &t.in, "Paste an epoch number, date, ObjectId or log line")
		st.Color, st.HintColor, st.SelectionColor = th.Palette.Fg, th.Palette.Faint, th.Palette.Selection
		st.TextSize = th.Type.Medium
		st.Font = ui.Face(t.in.Len() > 0)
		return st.Layout(gtx)
	})
	return layout.Dimensions{Size: rect.Size()}
}

// row is one result: name, value and shortcut. The whole row copies.
func (t *Tool) row(gtx layout.Context, env tool.Env, i int, val string, ok bool) layout.Dimensions {
	th, u := env.Theme, env.UI
	p := th.Palette
	h, size := unit.Dp(32), th.Type.Code
	if i < 2 {
		h = 40
		if u.Measure(gtx, "Wed, 24 Dec 2026 15:05:06.123", th.Type.Large, true).X < gtx.Constraints.Max.X-gtx.Dp(unit.Dp(labelW+100)) {
			size = th.Type.Large
		}
	}
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(h))
	c := &t.copies[i]
	draw := func(gtx layout.Context, hot bool) layout.Dimensions {
		icon, fg := color.NRGBA{}, p.Fg
		if hot {
			ui.RRect(gtx, p.PanelRaised, rect, gtx.Dp(th.RadiusSmall))
			icon = p.AccentText
		}
		if !ok {
			fg = p.Faint
		}
		ui.CenterRow(gtx, rect, rowPad, rowPad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := u.Label(gtx, formats[i].label, th.Type.Small, p.Muted, false)
					d.Size.X = gtx.Dp(unit.Dp(labelW))
					return d
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, val, size, fg, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := ui.IconBox(gtx, u.CopyIcon(gtx, c), icon, 16)
					d.Size.X += gtx.Dp(10)
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, ui.Key(string(digit(i))), th.Type.Micro, p.Faint, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp("Copy " + formats[i].label).Add(gtx.Ops)
		semantic.DescriptionOp(val).Add(gtx.Ops)
		semantic.EnabledOp(ok).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	}
	if !ok {
		return draw(gtx, false)
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return draw(gtx, c.Hovered())
	})
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	msg, level := "Showing the current time", ui.LevelInfo
	if _, ok := t.result(gtx.Now); !t.live() {
		msg, level = t.got.how, ui.LevelSuccess
		if !ok {
			msg, level = "Try 1766563506, 2026-12-24 15:05 or 24 Dec 2026", ui.LevelInfo
		}
	}
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return env.UI.Chip(gtx, msg, level)
	})
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	_, ok := t.result(time.Now())
	cmds := []tool.Command{
		{Label: "Paste and convert", Shortcut: ui.Key("Shift+V"), Icon: ui.IconPaste, Run: t.requestPaste},
	}
	for i, f := range formats {
		i := i
		cmds = append(cmds, tool.Command{Label: "Copy " + f.label, Shortcut: ui.Key(string(digit(i))), Icon: ui.IconCopy, Disabled: !ok,
			Run: func(gtx layout.Context) { t.copy(gtx, nil, i) }})
	}
	return append(cmds,
		tool.Command{Label: "Use the current time", Icon: ui.IconRefresh, Run: t.useNow},
		tool.Command{Label: "Clear", Icon: ui.IconClear, Disabled: t.in.Len() == 0, Run: func(layout.Context) { t.in.SetText("") }},
	)
}

// Settings is the Timestamp section of the shell's Settings page.
func (t *Tool) Settings() []tool.Setting {
	choice := 0
	if t.utc {
		choice = 1
	}
	return []tool.Setting{{
		Label: "Dates without a zone", Hint: "How to read a date like 2026-12-24 15:05", Kind: tool.SettingChoice,
		Options: []string{"Jakarta", "UTC"}, Choice: choice, Set: func(v int) { t.setUTC(v == 1) },
	}}
}

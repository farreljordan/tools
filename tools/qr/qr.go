// Package qr shows text or a link as a QR code, as you type, so a phone can
// pick it up with its camera.
package qr

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"path/filepath"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type Tool struct {
	in   ui.CodeArea
	host tool.Host

	paste, clear, save widget.Clickable
	pasteTag           int

	// The last text encoded, so an unchanged frame does no work.
	seen string
	code *image.Paletted // nil when there is no code to show
	err  error
	op   paint.ImageOp
	// small is true when the dots on screen are hard for a camera to tell
	// apart.
	small bool
}

func New() tool.Tool {
	t := &Tool{}
	t.in.Editor.WrapPolicy = text.WrapGraphemes
	return t
}

func (t *Tool) ID() string            { return "qr" }
func (t *Tool) Name() string          { return "QR code" }
func (t *Tool) Hint() string          { return "Get a link or text onto your phone" }
func (t *Tool) Icon() tool.Icon       { return tool.Icon{Glyph: "QR"} }
func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return t.layout(gtx, env) }
}

// refresh encodes the text if it changed. Space around it is left out: it is
// nearly always a stray line break from copying.
func (t *Tool) refresh() {
	s := strings.TrimSpace(t.in.Editor.Text())
	if s == t.seen {
		return
	}
	t.seen, t.code, t.err, t.small = s, nil, nil, false
	if s == "" {
		return
	}
	if t.code, t.err = encode(s); t.err == nil {
		t.op = paint.NewImageOp(t.code)
		t.op.Filter = paint.FilterNearest
	}
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if t.host != nil {
		t.host.CaptureTab(false)
	}
	if env.Active && !gtx.Focused(&t.in.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.in.Editor})
	}
	t.events(gtx, env)
	t.refresh()

	p := env.Theme.Palette
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, p.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	barH, sH := gtx.Dp(ui.ToolbarH), gtx.Dp(ui.StatusH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	if body := image.Rect(0, barH, W, H-sH); body.Dy() > 0 {
		half := W / 2
		ui.Region(gtx, image.Rect(0, body.Min.Y, half, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(gtx.Constraints.Max)
			return env.UI.CodeArea(gtx, &t.in, ui.CodeAreaStyle{Hint: "Paste or type a link or text"})
		})
		ui.Fill(gtx, p.BorderSoft, image.Rect(half, body.Min.Y, half+1, body.Max.Y))
		ui.Region(gtx, image.Rect(half+1, body.Min.Y, W, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
			return t.preview(gtx, env)
		})
	}
	t.statusBar(gtx, env, image.Rect(0, H-sH, W, H))
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (t *Tool) events(gtx layout.Context, env tool.Env) {
	for {
		ev, ok := t.in.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			t.in.TextChanged()
		}
	}
	for t.paste.Clicked(gtx) {
		t.requestPaste(gtx)
	}
	for t.clear.Clicked(gtx) {
		t.in.SetText("")
	}
	for t.save.Clicked(gtx) {
		t.refresh() // text typed in this same frame
		if t.code != nil {
			env.UI.Confirm(gtx, &t.save)
		}
		t.savePNG(gtx)
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &t.pasteTag, Type: "application/text"})
		if !ok {
			break
		}
		if de, ok := ev.(transfer.DataEvent); ok {
			r := de.Open()
			// Far past what a code holds, so the size it reports stays true
			// for anything but a huge paste.
			b, err := io.ReadAll(io.LimitReader(r, 1<<20))
			r.Close()
			s := strings.TrimSpace(strings.ToValidUTF8(string(b), ""))
			if err != nil || s == "" {
				t.notify("Nothing to paste · copy a link or text first", ui.LevelInfo)
				continue
			}
			t.in.SetText(s)
			n := t.in.Editor.Len()
			t.in.Editor.SetCaret(n, n)
		}
	}
	for env.Active {
		ev, ok := gtx.Event(
			key.Filter{Name: "V", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "S", Required: key.ModShortcut},
		)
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
		t.savePNG(gtx)
	}
}

func (t *Tool) requestPaste(gtx layout.Context) {
	gtx.Execute(clipboard.ReadCmd{Tag: &t.pasteTag})
}

func (t *Tool) savePNG(gtx layout.Context) {
	t.refresh()
	if t.code == nil {
		msg := "Nothing to save · paste or type a link or text first"
		if t.err != nil {
			msg = "Nothing to save · the text is too long for a QR code"
		}
		t.notify(msg, ui.LevelInfo)
		return
	}
	path, err := save(t.code, gtx.Now)
	if err != nil {
		t.notify("Could not save the image · "+err.Error(), ui.LevelError)
		return
	}
	t.notify(fmt.Sprintf("Saved %s to %s", filepath.Base(path), filepath.Base(filepath.Dir(path))), ui.LevelSuccess)
}

func (t *Tool) notify(msg string, l ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, l)
	}
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u := env.UI
	u.Toolbar(gtx, rect, []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, &t.paste, ui.ButtonStyle{Label: "Paste", Shortcut: ui.Key("Shift+V"), Compact: true, Icon: ui.IconPaste}),
		u.ButtonItem(gtx, 0, gtx.Dp(6), &t.clear, ui.ButtonStyle{Label: "Clear", Compact: true, Variant: ui.BtnGhost, Icon: ui.IconClear, IconOnly: true, Disabled: t.in.Editor.Len() == 0}),
	}, []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, &t.save, ui.ButtonStyle{Label: "Save image", Shortcut: ui.Key("S"), Compact: true, Icon: ui.IconSave, Disabled: t.code == nil}),
	})
}

// preview draws the code as large as fits, always black on white: many
// scanners cannot read an inverted code.
func (t *Tool) preview(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	size := gtx.Constraints.Max
	if t.code == nil {
		msg, col := "The code shows up here as you type.", th.Palette.Muted
		if t.err != nil {
			msg, col = fmt.Sprintf("Too long for a QR code. It holds up to 2.9 KB of text and this is %.1f KB.", float64(len(t.seen))/1000), th.Palette.Error
		}
		return ui.CenterBox(gtx, size, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.LabelMax(gtx, msg, th.Type.Body, col, false, 3)
			})
		})
	}
	dots := t.code.Rect.Dx()
	room := min(size.X, size.Y) - 2*gtx.Dp(unit.Dp(20))
	// Short text needs no giant code; long text gets all the room there is.
	room = min(room, max(gtx.Dp(unit.Dp(420)), dots*gtx.Dp(unit.Dp(4))))
	// Whole pixels per dot keep every edge sharp.
	n := max(1, room/dots)
	t.small = float32(n) < 3*gtx.Metric.PxPerDp
	side := dots * n
	return ui.CenterBox(gtx, size, func(gtx layout.Context) layout.Dimensions {
		rect := image.Rectangle{Max: image.Pt(side, side)}
		defer clip.UniformRRect(rect, gtx.Dp(th.Radius)).Push(gtx.Ops).Pop()
		ui.Fill(gtx, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, rect)
		func() {
			defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(n), float32(n)))).Push(gtx.Ops).Pop()
			t.op.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}()
		semantic.LabelOp("QR code image").Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	msg, level := t.status()
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return env.UI.Chip(gtx, msg, level)
	})
}

func (t *Tool) status() (string, ui.Level) {
	switch {
	case t.err != nil:
		return "Too long", ui.LevelError
	case t.code == nil:
		return "Nothing to show yet", ui.LevelInfo
	case localOnly(t.seen):
		return "This link only opens on this computer · use its network address instead", ui.LevelWarning
	case t.small:
		return "Small dots · make the window bigger if your phone cannot read it", ui.LevelWarning
	case isLink(t.seen):
		return "Point your phone's camera at the code to open the link", ui.LevelSuccess
	}
	return "Point your phone's camera at the code to read the text", ui.LevelSuccess
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	return []tool.Command{
		{Label: "Paste and make a code", Shortcut: ui.Key("Shift+V"), Icon: ui.IconPaste, Run: t.requestPaste},
		{Label: "Save image to Downloads", Shortcut: ui.Key("S"), Icon: ui.IconSave, Disabled: t.code == nil, Run: t.savePNG},
		{Label: "Clear", Icon: ui.IconClear, Disabled: t.in.Editor.Len() == 0, Run: func(layout.Context) { t.in.SetText("") }},
	}
}

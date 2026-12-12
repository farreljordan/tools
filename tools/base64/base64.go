package base64

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type Tool struct {
	input  widget.Editor
	output widget.Editor

	encodeClick widget.Clickable
	decodeClick widget.Clickable
	copyClick   widget.Clickable
	swapClick   widget.Clickable
	clearClick  widget.Clickable
	urlClick    widget.Clickable
	wrapClick   widget.Clickable
	dataClick   widget.Clickable
	imageClick  widget.Clickable
	host        tool.Host

	rightTab    int
	rightTabs   [2]widget.Clickable
	panelClicks []widget.Clickable
	rightList   layout.List
	note        string
	noteAt      time.Time

	urlSafe bool
	wrap    bool
	dataURI bool
	err     string

	imgBar    bool
	imgEditor widget.Editor
	imgFocus  bool
	imgErr    string
	imageName string
	imageMime string
	imageData []byte
	img       image.Image
	imgOp     paint.ImageOp
}

func New() tool.Tool {
	t := &Tool{urlSafe: true}
	t.input.SingleLine = false
	t.input.InputHint = key.HintText
	t.output.ReadOnly = true
	t.output.SingleLine = false
	t.output.InputHint = key.HintText
	t.imgEditor.SingleLine = true
	t.imgEditor.Submit = true
	t.rightList.Axis = layout.Vertical
	return t
}

func (t *Tool) ID() string   { return "base64" }
func (t *Tool) Name() string { return "Base64" }
func (t *Tool) Hint() string { return "Encode and decode Base64, URL-safe when you need it" }
func (t *Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "64"}
}

func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return t.layout(gtx, env)
	}
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	t.keys(gtx, env)
	if env.Active && !t.imgBar && !gtx.Focused(&t.input) && !gtx.Focused(&t.output) {
		gtx.Execute(key.FocusCmd{Tag: &t.input})
	}
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	barH := gtx.Dp(unit.Dp(48))
	t.toolbar(gtx, env, image.Rect(0, 0, gtx.Constraints.Max.X, barH))
	y := barH
	if t.imgBar {
		imgH := gtx.Dp(unit.Dp(52))
		env.UI.PromptBar(gtx, image.Rect(0, y, gtx.Constraints.Max.X, y+imgH), "Image", "Path to PNG/JPEG/GIF…", t.imgErr, "↵ load   esc cancel", &t.imgEditor)
		y += imgH
	}
	body := image.Rect(0, y, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if body.Dy() <= 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	outer := body.Inset(gtx.Dp(unit.Dp(12)))
	gap := gtx.Dp(unit.Dp(10))
	rightW := gtx.Dp(unit.Dp(232))
	if outer.Dx() < gtx.Dp(unit.Dp(640)) {
		rightW = gtx.Dp(unit.Dp(200))
	}
	panesW := outer.Dx() - rightW - gap*2
	if panesW < gtx.Dp(unit.Dp(260)) {
		panesW = gtx.Dp(unit.Dp(260))
	}
	paneW := panesW / 2
	left := image.Rect(outer.Min.X, outer.Min.Y, outer.Min.X+paneW, outer.Max.Y)
	right := image.Rect(left.Max.X+gap, outer.Min.Y, left.Max.X+gap+paneW, outer.Max.Y)
	panel := image.Rect(right.Max.X+gap, outer.Min.Y, outer.Max.X, outer.Max.Y)
	card := func(gtx layout.Context, r image.Rectangle, w layout.Widget) layout.Dimensions {
		ui.RRect(gtx, th.Palette.Panel, r, gtx.Dp(8))
		ui.Border(gtx, th.Palette.Border, r, gtx.Dp(8), 1)
		inner := r.Inset(gtx.Dp(unit.Dp(2)))
		defer clip.Rect(inner).Push(gtx.Ops).Pop()
		off := op.Offset(inner.Min).Push(gtx.Ops)
		defer off.Pop()
		gtx.Constraints = layout.Constraints{Max: inner.Size()}
		return w(gtx)
	}
	card(gtx, left, func(gtx layout.Context) layout.Dimensions {
		t.pane(gtx, env, "INPUT", &t.input, fmt.Sprintf("%d chars", t.input.Len()), false)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	card(gtx, right, func(gtx layout.Context) layout.Dimensions {
		t.pane(gtx, env, "OUTPUT", &t.output, fmt.Sprintf("%d chars", t.output.Len()), false)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	card(gtx, panel, func(gtx layout.Context) layout.Dimensions {
		t.rightPanel(gtx, env)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Bg, rect)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	ui.CenterRow(gtx, rect, unit.Dp(14), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "Base64", th.Type.Medium, th.Palette.Fg, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				mode := "text"
				if t.img != nil {
					mode = "image"
				}
				return env.UI.Label(gtx, mode, th.Type.Micro, th.Palette.Faint, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if t.note != "" && time.Since(t.noteAt) < 2*time.Second {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, t.note, th.Type.Micro, th.Palette.Success, false)
					})
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.imageClick.Clicked(gtx) {
					t.imgBar = true
					t.imgFocus = true
					if t.host != nil {
						t.host.CaptureKeyboard(true)
					}
				}
				return env.UI.Button(gtx, &t.imageClick, ui.ButtonStyle{Label: "Open image", Shortcut: "Ctrl+I"})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.decodeClick.Clicked(gtx) {
					t.decode()
				}
				return env.UI.Button(gtx, &t.decodeClick, ui.ButtonStyle{Label: "Decode", Variant: ui.BtnSecondary})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				for t.encodeClick.Clicked(gtx) {
					t.encode()
				}
				return env.UI.Button(gtx, &t.encodeClick, ui.ButtonStyle{Label: "Encode", Shortcut: "Ctrl+E", Variant: ui.BtnPrimary})
			}),
		)
	})
}

func (t *Tool) pane(gtx layout.Context, env tool.Env, label string, ed *widget.Editor, count string, preview bool) {
	th := env.Theme
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, label, th.Type.Micro, th.Palette.Faint, false)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, count, th.Type.Micro, th.Palette.Faint, false)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !preview || t.img == nil {
					return layout.Dimensions{}
				}
				h := gtx.Dp(unit.Dp(150))
				box := image.Rect(0, 0, gtx.Constraints.Max.X, h)
				ui.RRect(gtx, th.Palette.PanelRaised, box, gtx.Dp(8))
				ui.Border(gtx, th.Palette.Border, box, gtx.Dp(8), 1)
				defer clip.Rect(box.Inset(8)).Push(gtx.Ops).Pop()
				gtx.Constraints = layout.Exact(box.Inset(8).Size())
				return widget.Image{Src: t.imgOp, Fit: widget.Contain}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !preview || t.imageName == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, t.imageName, th.Type.Micro, th.Palette.Faint, false)
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				style := material.Editor(env.UI.Material, ed, "")
				style.Color = th.Palette.Fg
				style.TextSize = th.Type.Code
				style.Font = ui.Face(true)
				style.LineHeight = unit.Sp(19)
				style.SelectionColor = th.Palette.Selection
				return style.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.err == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, t.err, th.Type.Small, th.Palette.Error, false)
				})
			}),
		)
	})
}

func (t *Tool) keys(gtx layout.Context, env tool.Env) {
	if t.imgBar {
		if t.imgFocus {
			t.imgFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.imgEditor})
		}
		for {
			ev, ok := t.imgEditor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.tryLoadImage(gtx)
			}
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.imgBar = false
				t.imgFocus = false
				gtx.Execute(key.FocusCmd{})
				if t.host != nil {
					t.host.CaptureKeyboard(false)
				}
			}
		}
		return
	}
	for {
		ev, ok := t.input.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok && t.imageData != nil {
			t.imageData = nil
			t.imageName = ""
			t.imageMime = ""
			t.img = nil
			t.imgOp = paint.ImageOp{}
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "E", Required: key.ModShortcut},
			key.Filter{Name: "D", Required: key.ModShortcut},
			key.Filter{Name: "C", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "X", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "I", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == "E":
			t.encode()
		case e.Name == "D":
			t.decode()
		case e.Name == "C":
			t.copy(gtx)
		case e.Name == "X":
			t.swap()
		case e.Name == "I":
			t.imgBar = true
			t.imgFocus = true
			if t.host != nil {
				t.host.CaptureKeyboard(true)
			}
		}
	}
}

func imageOpZero() paint.ImageOp { return paint.ImageOp{} }

func (t *Tool) encode() {
	var raw []byte
	mime := "text/plain;charset=utf-8"
	if t.imageData != nil && t.input.Text() == "" {
		raw = t.imageData
		mime = t.imageMime
	} else {
		raw = []byte(t.input.Text())
	}
	var out string
	if t.urlSafe {
		out = base64.URLEncoding.EncodeToString(raw)
	} else {
		out = base64.StdEncoding.EncodeToString(raw)
	}
	if t.wrap {
		out = wrap76(out)
	}
	if t.dataURI {
		out = "data:" + mime + ";base64," + out
	}
	t.output.SetText(out)
	t.err = ""
	t.note = fmt.Sprintf("Encoded %d bytes", len(raw))
	t.noteAt = time.Now()
}

func (t *Tool) decode() {
	src := strings.TrimSpace(t.input.Text())
	mime := ""
	if strings.HasPrefix(src, "data:") {
		if i := strings.Index(src, ","); i >= 0 {
			meta := src[:i]
			if j := strings.Index(meta, ";base64"); j > 5 {
				mime = meta[5:j]
			}
			src = src[i+1:]
		}
	}
	src = strings.Join(strings.Fields(src), "")
	var out []byte
	var err error
	encs := []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding}
	for _, enc := range encs {
		if out, err = enc.DecodeString(src); err == nil {
			break
		}
	}
	if err != nil {
		t.output.SetText("")
		t.err = "That is not valid Base64."
		return
	}
	if mime == "" {
		mime = http.DetectContentType(out)
	}
	if strings.HasPrefix(mime, "image/") {
		img, _, derr := image.Decode(bytesReader(out))
		if derr == nil {
			t.img = img
			t.imgOp = paint.NewImageOp(img)
			t.imageData = out
			t.imageMime = mime
			t.imageName = fmt.Sprintf("Decoded %s · %d bytes", mime, len(out))
			t.rightTab = 0
			t.output.SetText("")
			t.err = ""
			return
		}
	}
	t.img = nil
	t.imageData = nil
	t.imageName = ""
	t.output.SetText(string(out))
	t.err = ""
}

func (t *Tool) copy(gtx layout.Context) {
	s := t.output.Text()
	if s == "" {
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	t.note = fmt.Sprintf("Copied %d chars", len(s))
	t.noteAt = time.Now()
}

func (t *Tool) swap() {
	in, out := t.input.Text(), t.output.Text()
	t.input.SetText(out)
	t.output.SetText(in)
	t.err = ""
}

func (t *Tool) button(gtx layout.Context, env tool.Env, c *widget.Clickable, label string, primary bool) layout.Dimensions {
	th := env.Theme
	w := env.UI.Measure(gtx, label, th.Type.Small, false).X + gtx.Dp(24)
	h := gtx.Dp(28)
	rect := image.Rect(0, 0, w, h)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := th.Palette.Panel
		fg := th.Palette.Muted
		if primary {
			bg = th.Palette.Accent
			fg = th.Palette.AccentFg
		} else if c.Hovered() {
			bg = th.Palette.PanelRaised
		}
		ui.RRect(gtx, bg, rect, gtx.Dp(6))
		if !primary {
			ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(6), 1)
		}
		func() {
			defer clip.Rect(rect).Push(gtx.Ops).Pop()
			gtx.Constraints = layout.Exact(rect.Size())
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, label, th.Type.Small, fg, false)
			})
		}()
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) toggle(gtx layout.Context, env tool.Env, c *widget.Clickable, label string, on bool) layout.Dimensions {
	th := env.Theme
	w := env.UI.Measure(gtx, label, th.Type.Small, false).X + gtx.Dp(34)
	h := gtx.Dp(28)
	rect := image.Rect(0, 0, w, h)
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
			layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(6)
						if on {
							ui.RRect(gtx, th.Palette.Accent, image.Rect(0, 0, sz, sz), sz/2)
						}
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Muted, false)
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

func (t *Tool) imageBar(gtx layout.Context, env tool.Env, max image.Point) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, image.Rectangle{Max: max})
	ui.Fill(gtx, th.Palette.Border, image.Rect(0, max.Y-1, max.X, max.Y))
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "Image", th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(env.UI.Material, &t.imgEditor, "Path to PNG/JPEG/GIF…")
				ed.Color = th.Palette.Fg
				ed.HintColor = th.Palette.Faint
				ed.TextSize = th.Type.Body
				ed.Font = ui.Face(false)
				return ed.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.imgErr != "" {
					return env.UI.Label(gtx, ui.Ellipsis(t.imgErr, 70), th.Type.Micro, th.Palette.Error, false)
				}
				return env.UI.Label(gtx, "↵ load   esc cancel", th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
}

func (t *Tool) tryLoadImage(gtx layout.Context) {
	path := strings.TrimSpace(t.imgEditor.Text())
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.imgErr = err.Error()
		return
	}
	if info.Size() > 32<<20 {
		t.imgErr = "Image is larger than 32MB"
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.imgErr = err.Error()
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.imgErr = "Not a supported image"
		return
	}
	t.imageData = data
	t.imageMime = http.DetectContentType(data)
	t.imageName = fmt.Sprintf("%s · %dx%d · %d bytes", path, img.Bounds().Dx(), img.Bounds().Dy(), len(data))
	t.img = img
	t.imgOp = paint.NewImageOp(img)
	t.imgBar = false
	t.imgFocus = false
	t.imgErr = ""
	t.rightTab = 0
	t.input.SetText("")
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76])
		b.WriteByte('\n')
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }

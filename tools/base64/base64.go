package base64

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/filepick"
	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// The Base64 tool uses the same frame as the JSON tool, from internal/ui:
// a priority toolbar, text panes with a header strip (ui.CodeArea gives them
// scrollbars and optional line numbers), a resizable side panel with tabs,
// a status bar, and toasts for feedback.

type Tool struct {
	in  ui.CodeArea
	out ui.CodeArea

	clicks map[string]*widget.Clickable
	host   tool.Host

	rightOpen bool
	rightTab  int
	rightTabs [2]widget.Clickable
	rightList widget.List
	panelW    int // dp
	split     ui.Splitter

	urlSafe   bool
	wrap      bool
	dataURI   bool
	lineNums  bool
	err       string
	state     string // last result, for the status bar
	stateLvl  ui.Level
	outIsText bool

	imgBar    bool
	picking   <-chan filepick.Result
	imgEditor widget.Editor
	imgFocus  bool
	imgErr    string
	imageName string
	imageMime string
	imageData []byte
	img       image.Image
	imgOp     paint.ImageOp
	// loading delivers an image read and decoded on a background goroutine,
	// so a large image never freezes the window.
	loading <-chan imageLoad
}

type imageLoad struct {
	path string
	data []byte
	img  image.Image
	err  string
}

// maxImage is the largest image Encode accepts: its Base64 text (a third
// larger) goes into the output text box, which holds the whole text.
const maxImage = 32 << 20

func New() tool.Tool {
	t := &Tool{urlSafe: true, rightOpen: true, panelW: 260, state: "Ready", stateLvl: ui.LevelInfo}
	t.in.Editor.InputHint = key.HintText
	t.in.Editor.WrapPolicy = text.WrapGraphemes
	t.out.Editor.ReadOnly = true
	t.out.Editor.InputHint = key.HintText
	t.out.Editor.WrapPolicy = text.WrapGraphemes
	t.imgEditor.SingleLine = true
	t.imgEditor.Submit = true
	t.rightList.Axis = layout.Vertical
	if p, err := prefs.Load(); err == nil {
		t.urlSafe = !p.Base64Standard
		t.wrap = p.Base64Wrap
		t.lineNums = p.Base64LineNumbers
		if p.Base64PanelWidth >= 200 {
			t.panelW = p.Base64PanelWidth
		}
	}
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

func (t *Tool) btn(id string) *widget.Clickable {
	if t.clicks == nil {
		t.clicks = map[string]*widget.Clickable{}
	}
	c, ok := t.clicks[id]
	if !ok {
		c = new(widget.Clickable)
		t.clicks[id] = c
	}
	return c
}

func (t *Tool) notify(msg string, l ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, l)
	}
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if t.host != nil {
		t.host.CaptureTab(env.Active && !t.imgBar)
	}
	t.keys(gtx)
	t.loadResult(gtx)
	if env.Active && !t.imgBar && !gtx.Focused(&t.in.Editor) && !gtx.Focused(&t.out.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.in.Editor})
	}
	th := env.Theme
	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, th.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})

	if w, changed, ended := t.split.Update(gtx, t.panelW, -1); changed || ended {
		if changed {
			t.panelW = min(max(w, 200), 460)
		}
		if ended {
			if p, err := prefs.Load(); err == nil {
				p.Base64PanelWidth = t.panelW
				_ = prefs.Save(p)
			}
		}
	}

	barH := gtx.Dp(ui.ToolbarH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	y := barH
	if t.imgBar {
		imgH := gtx.Dp(unit.Dp(52))
		env.UI.PromptBarWith(gtx, image.Rect(0, y, W, y+imgH), ui.PromptBarStyle{
			Title: "Image", Hint: "Path to a PNG, JPEG or GIF, or Browse…", Err: t.imgErr,
			RightHint: "Enter load", Browse: t.btn("img.browse"), Close: t.btn("img.close"), BrowseBusy: t.picking != nil,
		}, &t.imgEditor)
		y += imgH
	}
	sH := gtx.Dp(ui.StatusH)
	body := image.Rect(0, y, W, H-sH)
	if body.Dy() > 0 {
		panelW := 0
		if t.rightOpen {
			panelW = min(gtx.Dp(unit.Dp(t.panelW)), max(W-gtx.Dp(unit.Dp(420)), gtx.Dp(ui.SidePanelMn)))
		}
		split := W - panelW
		paneW := split / 2
		inRect := image.Rect(0, body.Min.Y, paneW, body.Max.Y)
		outRect := image.Rect(paneW, body.Min.Y, split, body.Max.Y)
		t.pane(gtx, env, inRect, true)
		t.pane(gtx, env, outRect, false)
		ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(paneW, body.Min.Y, paneW+1, body.Max.Y))
		if panelW > 0 {
			ui.Region(gtx, image.Rect(split, body.Min.Y, W, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(W-split, body.Dy()))
				t.rightPanel(gtx, env)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(split, body.Min.Y, split+1, body.Max.Y))
			env.UI.Splitter(gtx, &t.split, split, body.Min.Y, body.Max.Y)
		}
	}
	t.statusBar(gtx, env, image.Rect(0, H-sH, W, H))
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u := env.UI
	for t.btn("encode").Clicked(gtx) {
		t.encode()
	}
	for t.btn("decode").Clicked(gtx) {
		t.decode()
	}
	for t.btn("swap").Clicked(gtx) {
		t.swap()
	}
	for t.btn("clear").Clicked(gtx) {
		t.clear()
	}
	for t.btn("image").Clicked(gtx) {
		t.toggleImageBar(gtx)
	}
	for t.btn("copy").Clicked(gtx) {
		if t.out.Editor.Len() > 0 {
			u.Confirm(gtx, t.btn("copy"))
		}
		t.copy(gtx)
	}
	for t.btn("panel").Clicked(gtx) {
		t.rightOpen = !t.rightOpen
	}
	gap := gtx.Dp(6)
	c := true
	panelIcon := ui.IconPanelRight
	if t.rightOpen {
		panelIcon = ui.IconPanelRightOn
	}
	left := []ui.ToolbarItem{
		u.GroupItem(gtx, 0, 0, c,
			ui.Segment{Label: "Encode", Click: t.btn("encode")},
			ui.Segment{Label: "Decode", Click: t.btn("decode")}),
		u.ButtonItem(gtx, 2, gap, t.btn("swap"), ui.ButtonStyle{Label: "Swap input and output", Shortcut: ui.Key("Shift+X"), Compact: c, Variant: ui.BtnGhost, Icon: ui.IconSwap, IconOnly: true}),
		u.DividerItem(gtx, 3, gap),
		u.ButtonItem(gtx, 3, gap, t.btn("image"), ui.ButtonStyle{Label: "Open image", Shortcut: ui.Key("I"), Compact: c, Icon: ui.IconImage, Active: t.imgBar}),
		u.ButtonItem(gtx, 4, gap, t.btn("clear"), ui.ButtonStyle{Label: "Clear both panes", Compact: c, Variant: ui.BtnGhost, Icon: ui.IconClear, IconOnly: true}),
	}
	right := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, t.btn("copy"), ui.ButtonStyle{Label: "Copy", Compact: c, Variant: ui.BtnPrimary, Icon: ui.IconCopy, Disabled: t.out.Editor.Len() == 0}),
		u.ButtonItem(gtx, 0, gap, t.btn("panel"), ui.ButtonStyle{Label: "Panel", Shortcut: ui.Key("\\"), Compact: c, Variant: ui.BtnGhost, Active: t.rightOpen, Icon: panelIcon, IconOnly: true}),
	}
	u.Toolbar(gtx, rect, left, right)
}

// pane draws the input or output: a header strip and the text.
func (t *Tool) pane(gtx layout.Context, env tool.Env, rect image.Rectangle, input bool) {
	th := env.Theme
	area := &t.out
	label := "Output"
	hint := "Result appears here · Encode " + ui.Key("E") + " / Decode " + ui.Key("D")
	if input {
		area = &t.in
		label = "Input"
		hint = "Paste or type text, or Base64 to decode…"
	}
	stripH := gtx.Dp(ui.StripH)
	strip := image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+stripH)
	env.UI.Strip(gtx, strip, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, label, th.Type.Small, th.Palette.Muted, false)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				meta := fmt.Sprintf("%d chars", area.Editor.Len())
				if input && t.imageData != nil && area.Editor.Len() == 0 {
					meta = "image · " + formatBytes(len(t.imageData))
				}
				return env.UI.Label(gtx, meta, th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
	body := image.Rect(rect.Min.X, strip.Max.Y, rect.Max.X, rect.Max.Y)
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		if input && t.img != nil && area.Editor.Len() == 0 {
			return t.imageView(gtx, env)
		}
		return env.UI.CodeArea(gtx, area, ui.CodeAreaStyle{LineNumbers: t.lineNums, Hint: hint})
	})
}

// imageView shows a loaded image in the input pane.
func (t *Tool) imageView(gtx layout.Context, env tool.Env) layout.Dimensions {
	return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return widget.Image{Src: t.imgOp, Fit: widget.Contain, Position: layout.N}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return env.UI.LabelMax(gtx, t.imageName+" · type to replace it with text", env.Theme.Type.Micro, env.Theme.Palette.Faint, false, 2)
				})
			}),
		)
	})
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Chip(gtx, t.state, t.stateLvl)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				alpha := "URL-safe"
				if !t.urlSafe {
					alpha = "Standard"
				}
				if t.wrap {
					alpha += " · wrap 76"
				}
				if t.dataURI {
					alpha += " · data URI"
				}
				return env.UI.Label(gtx, alpha, th.Type.Micro, th.Palette.Faint, false)
			}),
		)
	})
}

func (t *Tool) setState(s string, l ui.Level) {
	t.state, t.stateLvl = s, l
}

// openImageBar shows the image bar and the system file picker; the bar
// stays for typing or pasting a path.
func (t *Tool) openImageBar() {
	t.imgBar = true
	t.imgFocus = true
	t.imgErr = ""
	if t.host != nil {
		t.host.CaptureKeyboard(true)
	}
	t.browse()
}

func (t *Tool) closeImageBar(gtx layout.Context) {
	t.imgBar = false
	t.imgFocus = false
	t.imgErr = ""
	// A system dialog cannot be cancelled programmatically. Drop the result
	// when it eventually returns instead of leaving a stale channel that
	// blocks the next Open image click.
	t.picking = nil
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
}

func (t *Tool) toggleImageBar(gtx layout.Context) {
	if t.imgBar {
		t.closeImageBar(gtx)
	} else {
		t.openImageBar()
	}
}

// browse opens the system file picker unless it is already open.
func (t *Tool) browse() {
	if t.picking != nil {
		return
	}
	var inv func()
	if t.host != nil {
		inv = t.host.Invalidate
	}
	t.picking = filepick.Async("Choose an image to encode", filepick.Images, inv)
}

// pickResult applies a finished file picker.
func (t *Tool) pickResult(gtx layout.Context) {
	if t.picking == nil {
		return
	}
	select {
	case res := <-t.picking:
		t.picking = nil
		switch {
		case res.Err == nil:
			t.imgEditor.SetText(res.Path)
			t.tryLoadImage(gtx)
		case errors.Is(res.Err, filepick.ErrCancelled):
			// Nothing chosen and nothing typed: the user is done here.
			if t.imgBar && strings.TrimSpace(t.imgEditor.Text()) == "" {
				t.closeImageBar(gtx)
			}
		default:
			t.imgErr = res.Err.Error() + " · type a path instead"
			t.imgFocus = true
		}
	default:
	}
}

func (t *Tool) clear() {
	t.in.SetText("")
	t.out.SetText("")
	t.err = ""
	t.imageData = nil
	t.imageName = ""
	t.img = nil
	t.imgOp = paint.ImageOp{}
	t.setState("Ready", ui.LevelInfo)
}

func (t *Tool) keys(gtx layout.Context) {
	t.pickResult(gtx)
	for t.btn("img.close").Clicked(gtx) {
		t.closeImageBar(gtx)
	}
	for t.btn("img.browse").Clicked(gtx) {
		t.browse()
	}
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
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: "I", Required: key.ModShortcut})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.closeImageBar(gtx)
			}
		}
		return
	}
	for {
		ev, ok := t.in.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			t.in.TextChanged()
			if t.imageData != nil && t.in.Editor.Len() > 0 {
				t.imageData = nil
				t.imageName = ""
				t.imageMime = ""
				t.img = nil
				t.imgOp = paint.ImageOp{}
			}
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "E", Required: key.ModShortcut},
			key.Filter{Name: "D", Required: key.ModShortcut},
			key.Filter{Name: "C", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "X", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "I", Required: key.ModShortcut},
			key.Filter{Name: "\\", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case "E":
			t.encode()
		case "D":
			t.decode()
		case "C":
			t.copy(gtx)
		case "X":
			t.swap()
		case "I":
			t.toggleImageBar(gtx)
		case "\\":
			t.rightOpen = !t.rightOpen
		}
	}
}

func (t *Tool) encode() {
	var raw []byte
	mime := "text/plain;charset=utf-8"
	if t.imageData != nil && t.in.Editor.Len() == 0 {
		raw = t.imageData
		mime = t.imageMime
	} else {
		raw = []byte(t.in.Editor.Text())
	}
	if len(raw) == 0 {
		t.notify("Nothing to encode · paste or type text first", ui.LevelInfo)
		return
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
	t.out.SetText(out)
	t.err = ""
	msg := fmt.Sprintf("Encoded %s → %d chars", formatBytes(len(raw)), len(out))
	t.setState("Encoded", ui.LevelSuccess)
	t.notify(msg, ui.LevelSuccess)
}

func (t *Tool) decode() {
	src := strings.TrimSpace(t.in.Editor.Text())
	if src == "" {
		t.notify("Nothing to decode · paste Base64 first", ui.LevelInfo)
		return
	}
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
		t.out.SetText("")
		t.err = "That is not valid Base64."
		t.setState("Not valid Base64", ui.LevelError)
		t.notify("That is not valid Base64", ui.LevelError)
		return
	}
	if mime == "" {
		mime = http.DetectContentType(out)
	}
	if strings.HasPrefix(mime, "image/") {
		img, _, derr := image.Decode(bytes.NewReader(out))
		if derr == nil {
			t.img = img
			t.imgOp = paint.NewImageOp(img)
			t.imageData = out
			t.imageMime = mime
			t.imageName = fmt.Sprintf("Decoded %s · %s", mime, formatBytes(len(out)))
			t.rightOpen = true
			t.rightTab = 0
			t.out.SetText("")
			t.err = ""
			t.setState("Decoded image", ui.LevelSuccess)
			t.notify("Decoded an image · preview in the panel", ui.LevelSuccess)
			return
		}
	}
	t.img = nil
	t.imageData = nil
	t.imageName = ""
	t.out.SetText(string(out))
	t.err = ""
	t.setState("Decoded", ui.LevelSuccess)
	t.notify(fmt.Sprintf("Decoded %s", formatBytes(len(out))), ui.LevelSuccess)
}

func (t *Tool) copy(gtx layout.Context) {
	s := t.out.Editor.Text()
	if s == "" {
		t.notify("Nothing to copy yet · Encode or Decode first", ui.LevelInfo)
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	t.notify(fmt.Sprintf("Copied %d chars", len(s)), ui.LevelSuccess)
}

func (t *Tool) swap() {
	in, out := t.in.Editor.Text(), t.out.Editor.Text()
	t.in.SetText(out)
	t.out.SetText(in)
	t.err = ""
}

func (t *Tool) tryLoadImage(gtx layout.Context) {
	path := strings.TrimSpace(t.imgEditor.Text())
	if path == "" || t.loading != nil {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.imgErr = err.Error()
		return
	}
	if info.Size() > maxImage {
		t.imgErr = fmt.Sprintf("Image is %s · its Base64 text would be too large for the output box (images up to %s)", formatBytes(int(info.Size())), formatBytes(maxImage))
		return
	}
	ch := make(chan imageLoad, 1)
	t.loading = ch
	t.imgErr = ""
	t.setState("Loading image…", ui.LevelInfo)
	host := t.host
	go func() {
		res := imageLoad{path: path}
		data, err := os.ReadFile(path)
		switch {
		case err != nil:
			res.err = err.Error()
		default:
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				res.err = "Not a supported image"
			} else {
				res.data, res.img = data, img
			}
		}
		ch <- res
		if host != nil {
			host.Invalidate()
		}
	}()
}

// loadResult applies a finished background image load.
func (t *Tool) loadResult(gtx layout.Context) {
	if t.loading == nil {
		return
	}
	var res imageLoad
	select {
	case res = <-t.loading:
		t.loading = nil
	default:
		return
	}
	if res.err != "" {
		t.imgErr = res.err
		t.setState("Ready", ui.LevelInfo)
		return
	}
	data, img := res.data, res.img
	t.imageData = data
	t.imageMime = http.DetectContentType(data)
	t.imageName = fmt.Sprintf("%s · %dx%d · %s", filepath.Base(res.path), img.Bounds().Dx(), img.Bounds().Dy(), formatBytes(len(data)))
	t.img = img
	t.imgOp = paint.NewImageOp(img)
	t.imgEditor.SetText("")
	t.closeImageBar(gtx)
	t.in.SetText("")
	t.setState("Image loaded · Encode to convert", ui.LevelInfo)
	t.notify("Loaded "+filepath.Base(res.path)+" · Encode to convert", ui.LevelSuccess)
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

func formatBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// Package stacktrace finds the Java stack traces in a pasted log and shows
// each with its root cause first, the reader's own code in front and the
// library lines folded away.
package stacktrace

import (
	"image"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type Tool struct {
	host tool.Host

	src      string // the text as pasted
	got      Reading
	who      owner
	found    string // packages taken as the reader's own
	packages string // the ones they named
	loading  chan loaded

	original bool // showing the text instead of the traces
	area     ui.CodeArea
	inArea   bool // area holds src
	edited   bool // area was changed after the last reading
	areaLen  int

	sel    int
	all    bool // library lines unfolded
	open   map[int]bool
	rows   []row
	clicks []widget.Clickable // one per row

	list, errors widget.List
	errClicks    []widget.Clickable
	view         [2]widget.Clickable

	paste, unfold, clear, pkgs, short, full, edit widget.Clickable

	pasteTag int
	pkgBar   bool
	pkgFocus bool
	pkgClose widget.Clickable
	pkgEd    widget.Editor
}

type loaded struct {
	src string
	got Reading
}

const (
	// maxText is more than any terminal keeps.
	maxText = 16 << 20
	// inFrame is read at once; longer texts are read in the background.
	inFrame = 128 << 10
	// maxArea keeps the text editor fast.
	maxArea = 1 << 20
	// pasted tells a paste into the editor from typing.
	pasted = 40
)

func New() tool.Tool {
	t := &Tool{open: map[int]bool{}}
	t.list.Axis, t.errors.Axis = layout.Vertical, layout.Vertical
	t.area.Editor.InputHint = key.HintText
	t.pkgEd.SingleLine, t.pkgEd.Submit = true, true
	if p, err := prefs.Load(); err == nil {
		t.packages = p.StackTracePackages
	}
	return t
}

func (t *Tool) ID() string            { return "stacktrace" }
func (t *Tool) Name() string          { return "Stack trace" }
func (t *Tool) Hint() string          { return "Find the root cause of a Java error in a log" }
func (t *Tool) Icon() tool.Icon       { return tool.Icon{Glyph: "at"} }
func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return t.layout(gtx, env) }
}

// editing reports whether the text editor is on screen: it is while there is
// nothing to show yet, or when asked for.
func (t *Tool) editing() bool { return t.original || t.src == "" && t.loading == nil }

func (t *Tool) trace() *Trace {
	if t.sel < len(t.got.Traces) {
		return t.got.Traces[t.sel]
	}
	return nil
}

// load reads a new text and shows what is in it.
func (t *Tool) load(src string) {
	t.src, t.inArea, t.edited = src, false, false
	t.original = false
	t.got, t.sel, t.rows, t.loading = Reading{}, 0, nil, nil
	if strings.TrimSpace(src) == "" {
		t.src = ""
		t.fillArea()
		return
	}
	if len(src) <= inFrame {
		t.show(read(src))
		return
	}
	ch, host := make(chan loaded, 1), t.host
	t.loading = ch
	go func() {
		ch <- loaded{src, read(src)}
		if host != nil {
			host.Invalidate()
		}
	}()
}

func (t *Tool) show(r Reading) {
	t.got = r
	t.errClicks = make([]widget.Clickable, len(r.Traces))
	t.errors.Position = layout.Position{}
	t.regroup()
	t.pick(0)
}

// regroup works out again which lines are the reader's own.
func (t *Tool) regroup() {
	t.who = newOwner(t.packages, t.got.Traces)
	t.found = t.who.found(t.got.Traces)
}

func (t *Tool) pick(i int) {
	t.sel, t.open = i, map[int]bool{}
	t.list.Position = layout.Position{}
	t.build()
}

func (t *Tool) fillArea() {
	s := t.src
	t.area.Editor.ReadOnly = len(s) > maxArea
	if len(s) > maxArea {
		s = s[:maxArea]
		for !utf8.ValidString(s[len(s)-1:]) && len(s) > maxArea-4 {
			s = s[:len(s)-1]
		}
	}
	t.area.SetText(clean(s))
	t.areaLen, t.inArea = t.area.Editor.Len(), true
}

func (t *Tool) showOriginal(on bool) {
	if on == t.original {
		return
	}
	if on {
		t.original = true
		if !t.inArea {
			t.fillArea()
		}
		return
	}
	if t.edited {
		t.load(t.area.Editor.Text())
		return
	}
	t.original = false
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	if t.loading != nil {
		select {
		case l := <-t.loading:
			t.loading = nil
			t.show(l.got)
		default:
		}
	}
	t.events(gtx, env)
	editing := t.editing()
	if t.host != nil {
		t.host.CaptureTab(env.Active && editing && !t.pkgBar)
	}
	if env.Active && editing && !t.pkgBar && !gtx.Focused(&t.area.Editor) {
		gtx.Execute(key.FocusCmd{Tag: &t.area.Editor})
	}

	W, H := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	ui.Fill(gtx, env.Theme.Palette.Bg, image.Rectangle{Max: gtx.Constraints.Max})
	barH, sH := gtx.Dp(ui.ToolbarH), gtx.Dp(ui.StatusH)
	t.toolbar(gtx, env, image.Rect(0, 0, W, barH))
	y := barH
	if t.pkgBar {
		h := gtx.Dp(unit.Dp(52))
		hint := "com.example.booking, com.example.common"
		if t.found != "" && t.packages == "" {
			hint = "Found by itself: " + t.found
		}
		right := "Enter saves"
		if W > gtx.Dp(720) {
			right = "Empty finds them itself · Enter saves"
		}
		env.UI.PromptBarWith(gtx, image.Rect(0, y, W, y+h), ui.PromptBarStyle{Title: "Your packages", Hint: hint, RightHint: right, Close: &t.pkgClose}, &t.pkgEd)
		y += h
	}
	if body := image.Rect(0, y, W, H-sH); body.Dy() > 0 {
		if editing {
			ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(body.Size())
				return env.UI.CodeArea(gtx, &t.area, ui.CodeAreaStyle{Hint: "Paste a Java error, or the whole log it is in…"})
			})
		} else {
			t.reader(gtx, env, body)
		}
	}
	t.statusBar(gtx, env, image.Rect(0, H-sH, W, H))
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (t *Tool) events(gtx layout.Context, env tool.Env) {
	for t.paste.Clicked(gtx) {
		t.requestPaste(gtx)
	}
	for t.unfold.Clicked(gtx) {
		t.toggleAll()
	}
	for t.clear.Clicked(gtx) {
		t.load("")
	}
	for t.edit.Clicked(gtx) {
		t.showOriginal(true)
	}
	for t.pkgs.Clicked(gtx) {
		t.togglePackages(gtx)
	}
	for t.pkgClose.Clicked(gtx) {
		t.closePackages(gtx)
	}
	for t.short.Clicked(gtx) {
		t.copyShort(gtx, env.UI)
	}
	for t.full.Clicked(gtx) {
		t.copyFull(gtx, env.UI)
	}
	for i := range t.view {
		for t.view[i].Clicked(gtx) {
			t.showOriginal(i == 1)
		}
	}
	for i := range t.errClicks {
		for t.errClicks[i].Clicked(gtx) {
			t.pick(i)
			break // pick may have replaced the clicks
		}
	}
	for i := 0; i < len(t.clicks) && i < len(t.rows); i++ {
		if t.clicks[i].Clicked(gtx) {
			t.activate(gtx, env.UI, i)
			break
		}
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &t.pasteTag, Type: "application/text"})
		if !ok {
			break
		}
		if de, ok := ev.(transfer.DataEvent); ok {
			r := de.Open()
			b, err := io.ReadAll(io.LimitReader(r, maxText+1))
			r.Close()
			if err != nil || strings.TrimSpace(string(b)) == "" {
				t.notify("Nothing to paste · copy an error or a log first", ui.LevelInfo)
				continue
			}
			if len(b) > maxText {
				b = b[:maxText]
				t.notify("Only the first 16 MB were pasted", ui.LevelWarning)
			}
			t.load(string(b))
		}
	}
	if t.pkgBar {
		t.packageKeys(gtx)
		return
	}
	if !env.Active {
		return
	}
	t.keys(gtx, env)
	for {
		ev, ok := t.area.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); !ok {
			continue
		}
		t.area.TextChanged()
		n := t.area.Editor.Len()
		grown := n - t.areaLen
		t.areaLen, t.edited, t.original = n, true, true
		if n == 0 {
			t.load("")
		} else if grown > pasted {
			t.load(t.area.Editor.Text())
			t.inArea = true
			break
		}
	}
}

func (t *Tool) keys(gtx layout.Context, env tool.Env) {
	editing := t.editing()
	filters := []key.Filter{
		{Name: "V", Required: key.ModShortcut | key.ModShift},
		{Name: "C", Required: key.ModShortcut | key.ModShift},
		{Name: "E", Required: key.ModShortcut},
		{Name: "E", Required: key.ModShortcut | key.ModShift},
		{Name: "P", Required: key.ModShortcut},
	}
	if editing && t.replaces() {
		// Nothing of the old text stays: read the new one straight away,
		// without laying out a long log in the editor first.
		filters = append(filters, key.Filter{Focus: &t.area.Editor, Name: "V", Required: key.ModShortcut})
	}
	if !editing {
		filters = append(filters, key.Filter{Name: "V", Required: key.ModShortcut})
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
			filters = append(filters, key.Filter{Name: n})
		}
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
			switch e.Name {
			case "V":
				t.requestPaste(gtx)
			case "C":
				t.copyShort(gtx, env.UI)
			case "E":
				if e.Modifiers.Contain(key.ModShift) {
					t.toggleAll()
				} else if t.src != "" {
					t.showOriginal(!t.original)
				}
			case "P":
				t.togglePackages(gtx)
			case key.NameUpArrow, key.NameDownArrow:
				d := 1
				if e.Name == key.NameUpArrow {
					d = -1
				}
				if n := len(t.got.Traces); n > 1 {
					if i := min(max(t.sel+d, 0), n-1); i != t.sel {
						t.pick(i)
						t.errors.ScrollTo(max(i-2, 0))
					}
				} else {
					t.scroll(d * gtx.Dp(60))
				}
			case key.NamePageUp:
				t.scroll(-gtx.Constraints.Max.Y * 3 / 4)
			case key.NamePageDown:
				t.scroll(gtx.Constraints.Max.Y * 3 / 4)
			case key.NameHome:
				t.list.Position = layout.Position{}
			case key.NameEnd:
				t.list.Position = layout.Position{First: len(t.rows)}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

// replaces reports whether a paste into the editor would replace all of it.
func (t *Tool) replaces() bool {
	a, b := t.area.Editor.Selection()
	return max(a, b)-min(a, b) == t.area.Editor.Len()
}

func (t *Tool) scroll(px int) {
	t.list.Position.BeforeEnd = true
	t.list.Position.Offset += px
}

func (t *Tool) requestPaste(gtx layout.Context) {
	gtx.Execute(clipboard.ReadCmd{Tag: &t.pasteTag})
}

func (t *Tool) togglePackages(gtx layout.Context) {
	if t.pkgBar {
		t.closePackages(gtx)
		return
	}
	t.pkgBar, t.pkgFocus = true, true
	t.pkgEd.SetText(t.packages)
	n := t.pkgEd.Len()
	t.pkgEd.SetCaret(n, n)
	if t.host != nil {
		t.host.CaptureKeyboard(true)
	}
}

func (t *Tool) closePackages(gtx layout.Context) {
	t.pkgBar = false
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
}

func (t *Tool) packageKeys(gtx layout.Context) {
	if t.pkgFocus {
		t.pkgFocus = false
		gtx.Execute(key.FocusCmd{Tag: &t.pkgEd})
	}
	for {
		ev, ok := t.pkgEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			t.setPackages(strings.TrimSpace(t.pkgEd.Text()))
			t.closePackages(gtx)
			return
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: "P", Required: key.ModShortcut})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			t.closePackages(gtx)
			return
		}
	}
}

func (t *Tool) setPackages(s string) {
	t.packages = s
	if p, err := prefs.Load(); err == nil {
		p.StackTracePackages = s
		_ = prefs.Save(p)
	}
	t.regroup()
	t.build()
}

func (t *Tool) toggleAll() {
	t.all, t.open = !t.all, map[int]bool{}
	t.build()
}

// activate is a click on a row: a folded group opens, a stack line is copied
// the way an IDE's "go to file" takes it.
func (t *Tool) activate(gtx layout.Context, u *ui.Renderer, i int) {
	switch r := t.rows[i]; r.kind {
	case rowFold, rowMessage:
		t.open[r.id] = !t.open[r.id]
		t.build()
	case rowFrame:
		s := r.frame.place()
		if s == "" {
			s = r.frame.Class
		}
		t.copy(gtx, s)
		if u != nil {
			u.Confirm(gtx, &t.clicks[i])
		}
		t.notify("Copied "+s, ui.LevelSuccess)
	}
}

func (t *Tool) copy(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
}

func (t *Tool) copyShort(gtx layout.Context, u *ui.Renderer) {
	x := t.trace()
	if x == nil {
		t.notify("Nothing to copy · paste an error first", ui.LevelInfo)
		return
	}
	t.copy(gtx, x.Short(t.who.own))
	if u != nil {
		u.Confirm(gtx, &t.short)
	}
	t.notify("Copied the root cause and your lines", ui.LevelSuccess)
}

func (t *Tool) copyFull(gtx layout.Context, u *ui.Renderer) {
	x := t.trace()
	if x == nil {
		return
	}
	t.copy(gtx, x.Text())
	if u != nil {
		u.Confirm(gtx, &t.full)
	}
	t.notify("Copied the full trace", ui.LevelSuccess)
}

func (t *Tool) notify(msg string, l ui.Level) {
	if t.host != nil {
		t.host.Notify(msg, l)
	}
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u := env.UI
	gap := gtx.Dp(6)
	none := t.trace() == nil || t.editing()
	active := 0
	if t.editing() {
		active = 1
	}
	fold, foldTip := ui.IconExpandAll, "Show library lines"
	if t.all {
		fold, foldTip = ui.IconCollapseAll, "Fold library lines"
	}
	segs := []ui.Segment{{Label: "Trace", Click: &t.view[0]}, {Label: "Original", Click: &t.view[1]}}
	left := []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, &t.paste, ui.ButtonStyle{Label: "Paste", Shortcut: ui.Key("Shift+V"), Compact: true, Icon: ui.IconPaste}),
	}
	if t.src != "" {
		left = append(left, ui.ToolbarItem{GapL: gap, Width: u.SegmentedWidth(gtx, 0, segs...), Draw: func(gtx layout.Context) layout.Dimensions {
			return u.Segmented(gtx, ui.ControlCompactH, 0, active, segs...)
		}})
	}
	left = append(left,
		u.ButtonItem(gtx, 1, gap, &t.unfold, ui.ButtonStyle{Label: foldTip, Shortcut: ui.Key("Shift+E"), Compact: true, Variant: ui.BtnGhost, Icon: fold, IconOnly: true, Active: t.all, Disabled: none}),
		u.ButtonItem(gtx, 1, gap, &t.clear, ui.ButtonStyle{Label: "Clear", Compact: true, Variant: ui.BtnGhost, Icon: ui.IconClear, IconOnly: true, Disabled: t.src == "" && t.area.Editor.Len() == 0}),
	)
	right := []ui.ToolbarItem{
		u.ButtonItem(gtx, 3, 0, &t.pkgs, ui.ButtonStyle{Label: "Your packages", Compact: true, Variant: ui.BtnGhost, Active: t.pkgBar}),
		u.ButtonItem(gtx, 2, gap, &t.full, ui.ButtonStyle{Label: "Copy all", Compact: true, Disabled: none}),
		u.ButtonItem(gtx, 0, gap, &t.short, ui.ButtonStyle{Label: "Copy short", Compact: true, Variant: ui.BtnPrimary, Icon: ui.IconCopy, Disabled: none}),
	}
	u.Toolbar(gtx, rect, left, right)
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	msg, level := t.status()
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return env.UI.Chip(gtx, msg, level)
	})
}

func (t *Tool) status() (string, ui.Level) {
	switch {
	case t.loading != nil:
		return "Reading…", ui.LevelInfo
	case t.editing():
		if len(t.src) > maxArea {
			return "Showing the first 1 MB of the text", ui.LevelInfo
		}
		if t.edited {
			return "Open Trace to read the changes", ui.LevelInfo
		}
		return "Other log lines around the error are fine", ui.LevelInfo
	case len(t.got.Traces) == 0:
		return "No Java stack trace in " + count(t.got.Lines, "line"), ui.LevelError
	case t.got.Bare:
		return "Only the name of the exception is in the text", ui.LevelWarning
	}
	n, partly := 0, 0
	for _, x := range t.got.Traces {
		n += x.Count
		if len(problems(x)) > 0 {
			partly++
		}
	}
	msg := count(n, "stack trace") + " in " + count(t.got.Lines, "line")
	if d := len(t.got.Traces); d < n {
		msg += " · " + count(d, "different one")
	}
	if t.got.Reversed {
		msg += " · the newest line was first, turned around"
	}
	if partly > 0 {
		return msg + " · " + count(partly, "trace") + " only partly read", ui.LevelWarning
	}
	return msg, ui.LevelSuccess
}

// count is plural with a comma in long numbers.
func count(n int, s string) string {
	w := plural(n, s)
	if n < 1000 {
		return w
	}
	d := strconv.Itoa(n)
	return d[:len(d)-3] + "," + w[len(d)-3:]
}

// problems says what is missing from a trace, in full sentences.
func problems(x *Trace) []string {
	var out []string
	if x.CutStart {
		out = append(out, "The start is missing: no exception name stands before the first line.")
	}
	if x.CutEnd {
		out = append(out, "The end is cut off, so the real root cause may be missing. Copy the log a bit further down.")
	}
	if x.Unread > 0 {
		out = append(out, count(x.Unread, "line")+" in this trace could not be read. Original shows the text as it was pasted.")
	}
	if x.Dropped > 0 {
		out = append(out, "The logger left out "+count(x.Dropped, "line")+" of this trace.")
	}
	missing := 0
	x.each(func(e *Exception) { missing = max(missing, e.missing) })
	if missing > 0 {
		out = append(out, "\u201c... "+strconv.Itoa(missing)+" more\u201d points to lines that are not in the text.")
	}
	return out
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	none := t.trace() == nil
	view := "Show the original text"
	if t.original {
		view = "Show the trace"
	}
	fold, icon := "Show library lines", ui.IconExpandAll
	if t.all {
		fold, icon = "Fold library lines", ui.IconCollapseAll
	}
	return []tool.Command{
		{Label: "Paste a log", Shortcut: ui.Key("Shift+V"), Icon: ui.IconPaste, Run: t.requestPaste},
		{Label: "Copy short", Shortcut: ui.Key("Shift+C"), Icon: ui.IconCopy, Disabled: none, Run: func(gtx layout.Context) { t.copyShort(gtx, nil) }},
		{Label: "Copy the full trace", Icon: ui.IconCopy, Disabled: none, Run: func(gtx layout.Context) { t.copyFull(gtx, nil) }},
		{Label: fold, Shortcut: ui.Key("Shift+E"), Icon: icon, Disabled: none, Run: func(layout.Context) { t.toggleAll() }},
		{Label: view, Shortcut: ui.Key("E"), Icon: ui.IconFile, Disabled: t.src == "", Run: func(layout.Context) { t.showOriginal(!t.original) }},
		{Label: "Your packages…", Shortcut: ui.Key("P"), Icon: ui.IconFolder, Run: t.togglePackages},
		{Label: "Clear", Icon: ui.IconClear, Disabled: t.src == "", Run: func(layout.Context) { t.load("") }},
	}
}

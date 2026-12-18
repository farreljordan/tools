package json

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"

	"gioui.org/f32"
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

	"github.com/farreljordan/tools/internal/filepick"
	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

func rectLayout(gtx layout.Context, rect image.Rectangle, w layout.Widget) layout.Dimensions {
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())
	return w(gtx)
}

func (t *Tool) pathBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	env.UI.PromptBarWith(gtx, rect, ui.PromptBarStyle{
		Title: "Open", Hint: "Path to a .json file, or Browse…", Err: t.openErr, RightHint: "Enter open",
		Browse: &t.openBrowse, Close: &t.openClose, BrowseBusy: t.openPick != nil,
	}, &t.pathEd)
}

// browseOpen shows the system file picker for a JSON file.
func (t *Tool) browseOpen() {
	if t.openPick != nil {
		return
	}
	var inv func()
	if t.host != nil {
		inv = t.host.Invalidate
	}
	t.openPick = filepick.Async("Open a JSON file", filepick.JSON, inv)
}

// openBarEvents handles the Open bar's buttons and a finished file picker.
func (t *Tool) openBarEvents(gtx layout.Context) {
	for t.openClose.Clicked(gtx) {
		t.closePathBar(gtx)
	}
	for t.openBrowse.Clicked(gtx) {
		t.browseOpen()
	}
	if t.openPick == nil {
		return
	}
	select {
	case res := <-t.openPick:
		t.openPick = nil
		switch {
		case res.Err == nil:
			t.pathEd.SetText(res.Path)
			t.tryOpen()
		case errors.Is(res.Err, filepick.ErrCancelled):
			if t.openBar && strings.TrimSpace(t.pathEd.Text()) == "" {
				t.closePathBar(gtx)
			}
		default:
			t.openErr = res.Err.Error() + " · type a path instead"
			t.pathFocus = true
		}
	default:
	}
}

func materialEditor(env tool.Env, ed *widget.Editor, hint string) material.EditorStyle {
	style := material.Editor(env.UI.Material, ed, hint)
	style.Color = env.Theme.Palette.Fg
	style.HintColor = env.Theme.Palette.Faint
	style.SelectionColor = env.Theme.Palette.Selection
	style.TextSize = env.Theme.Type.Body
	style.Font = ui.Face(false)
	return style
}

func (t *Tool) tree(gtx layout.Context, env tool.Env, d *Document) {
	// Matches are marked word by word: the find-bar query while it is open,
	// otherwise the query of the last search jump.
	t.treeQuery = t.hlQuery
	if t.findOpen {
		_, _, _, q := t.findSnapshot()
		t.treeQuery = strings.ToLower(q)
	}
	if len(t.rows) == 0 {
		return
	}
	t.gutter = 0
	if t.lineNums {
		t.gutter = env.UI.GutterWidth(gtx, len(t.rows))
	}
	if len(t.rowClicks) < len(t.rows) {
		t.rowClicks = append(t.rowClicks, make([]widget.Clickable, len(t.rows)-len(t.rowClicks))...)
	}
	env.UI.List(gtx, &t.list, len(t.rows), func(gtx layout.Context, i int) layout.Dimensions {
		return t.drawRow(gtx, env, d, i)
	})
	t.treeContextMenu()
	t.applyInlinePending(gtx)
	// Mutating rows inside List.Layout changes its count mid-pass. Apply
	// clicks that fold or load more only after the list has finished.
	if t.hasPendingToggle {
		n := t.pendingToggle
		t.hasPendingToggle = false
		t.toggle(n)
	}
	if t.hasPendingMore {
		n := t.pendingMore
		t.hasPendingMore = false
		t.loadMore(n)
	}
}

func (t *Tool) drawRow(gtx layout.Context, env tool.Env, d *Document, i int) layout.Dimensions {
	if i < 0 || i >= len(t.rows) {
		return layout.Dimensions{}
	}
	th := env.Theme
	row := t.rows[i]
	h := gtx.Dp(unit.Dp(26))
	rect := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, h)}
	selected := i == t.selRow
	if selected {
		ui.Fill(gtx, th.Palette.Selection, rect)
		ui.Fill(gtx, th.Palette.Accent, image.Rect(0, 0, gtx.Dp(2), h))
	}
	for {
		click, ok := t.rowClicks[i].Update(gtx)
		if !ok {
			break
		}
		if t.ie.active && row.Node.Start != t.ie.start {
			// Clicking another row saves the open field first.
			t.iePending = ieCommit
		}
		if click.NumClicks >= 2 && row.Kind == rowNode && !row.Node.Kind.container() {
			t.selRow = i
			if !t.ie.active {
				t.beginEdit(fieldValue)
			}
			continue
		}
		if selected && row.Kind == rowNode && row.Node.Kind.container() {
			t.pendingToggle = row.Node
			t.hasPendingToggle = true
		} else if row.Kind == rowMore {
			t.pendingMore = row.Node
			t.hasPendingMore = true
		} else if row.Kind == rowNode {
			t.selRow = i
			t.invalidate()
		}
	}
	t.rowClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		t.drawTreeLineNumber(gtx, env, i, h, selected)
		indent := t.gutter + gtx.Dp(unit.Dp(12)) + row.Depth*gtx.Dp(unit.Dp(16))
		// Depth guides.
		for depth := 0; depth < row.Depth; depth++ {
			x := t.gutter + gtx.Dp(unit.Dp(12)) + depth*gtx.Dp(unit.Dp(16)) + gtx.Dp(unit.Dp(5))
			ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(x, 0, x+1, h))
		}
		switch row.Kind {
		case rowClose:
			x := t.text(gtx, env, indent, 5, closeGlyph(row.Node.Kind), th.Palette.Punct, true, rect.Max.X)
			_ = x
		case rowMore:
			if row.Hidden {
				t.text(gtx, env, indent, 5, "… hidden siblings  (Enter to show all)", th.Palette.Faint, false, rect.Max.X)
			} else {
				kids, done := d.Children(row.Node)
				msg := fmt.Sprintf("… load %d more", indexChunk)
				if done {
					msg = "…"
				} else if d.Blocked(row.Node) {
					msg = fmt.Sprintf("… %d loaded, more after a large entry (Enter)", len(kids))
				} else if len(kids) > 0 {
					msg = fmt.Sprintf("… %d loaded, %d more (Enter)", len(kids), indexChunk)
				}
				t.text(gtx, env, indent, 5, msg, th.Palette.Accent, false, rect.Max.X)
			}
		case rowNode:
			n := row.Node
			x := indent
			if n.Kind.container() {
				triangle(gtx, th.Palette.Faint, x-1, h/2, gtx.Dp(unit.Dp(7)), row.Expanded)
			}
			x += gtx.Dp(unit.Dp(10))
			editing := t.ie.active && t.ie.start == n.Start
			if editing && t.ie.field == fieldKey {
				t.inlineField(gtx, env, x, rect.Max.X-gtx.Dp(12), h)
				break
			}
			if key := t.rowKey(d, row); key != "" {
				x = t.textHL(gtx, env, x, 5, key, th.Palette.Key, rect.Max.X)
				x = t.text(gtx, env, x, 5, ": ", th.Palette.Punct, true, rect.Max.X)
			}
			switch {
			case editing && t.ie.field == fieldValue:
				t.inlineField(gtx, env, x, rect.Max.X-gtx.Dp(12), h)
			case n.Kind.container():
				if row.Expanded {
					glyph := "{"
					if n.Kind == Array {
						glyph = "["
					}
					t.text(gtx, env, x, 5, glyph, th.Palette.Punct, true, rect.Max.X)
				} else {
					kids, done := d.Children(n)
					open, closec, noun := "{", "}", "keys"
					if n.Kind == Array {
						open, closec, noun = "[", "]", "items"
					}
					if done && len(kids) == 0 {
						t.text(gtx, env, x, 5, open+closec, th.Palette.Punct, true, rect.Max.X)
					} else {
						summary := fmt.Sprintf("%s … %s", open, closec)
						x = t.text(gtx, env, x, 5, summary, th.Palette.Punct, true, rect.Max.X)
						if len(kids) > 0 {
							count := fmt.Sprintf(" %d", len(kids))
							if !done {
								count += "+"
							}
							if len(kids) == 1 && done {
								noun = noun[:len(noun)-1]
							}
							x = t.text(gtx, env, x, 5, count+" "+noun, th.Palette.Faint, false, rect.Max.X)
						}
					}
				}
			case n.Kind == String:
				x = t.textHL(gtx, env, x, 5, t.stringText(d, n), th.Palette.String, rect.Max.X)
			case n.Kind == Number:
				t.textHL(gtx, env, x, 5, t.rawValue(d, n), th.Palette.Number, rect.Max.X)
			case n.Kind == Bool:
				t.textHL(gtx, env, x, 5, t.rawValue(d, n), th.Palette.Bool, rect.Max.X)
			case n.Kind == Null:
				t.textHL(gtx, env, x, 5, "null", th.Palette.Null, rect.Max.X)
			}
		}
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(t.rowLabel(d, row)).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
	return layout.Dimensions{Size: rect.Size()}
}

func (t *Tool) text(gtx layout.Context, env tool.Env, x, y int, s string, col color.NRGBA, mono bool, maxX int) int {
	if x >= maxX {
		return x
	}
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(maxX-x, gtx.Dp(unit.Dp(18)))}
	d := env.UI.Label(gtx, s, env.Theme.Type.Code, col, mono)
	return x + d.Size.X
}

// textHL draws mono text like text, with a match-coloured box behind every
// case-insensitive occurrence of the current tree query.
func (t *Tool) textHL(gtx layout.Context, env tool.Env, x, y int, s string, col color.NRGBA, maxX int) int {
	q := t.treeQuery
	if q != "" && x < maxX {
		lower := asciiLower(s)
		h := gtx.Dp(unit.Dp(18))
		for from := 0; from < len(lower); {
			i := strings.Index(lower[from:], q)
			if i < 0 {
				break
			}
			i += from
			x0 := x + t.measure(gtx, env, s[:i])
			x1 := x + t.measure(gtx, env, s[:i+len(q)])
			if x0 >= maxX {
				break
			}
			ui.RRect(gtx, env.Theme.Palette.MatchBg, image.Rect(x0-1, y-1, min(x1+1, maxX), y+h-1), gtx.Dp(2))
			from = i + len(q)
		}
	}
	return t.text(gtx, env, x, y, s, col, true, maxX)
}

// measure returns the width of mono code text without drawing it. It goes
// through ui.Measure, the same shaper that draws the label, so fractional
// glyph advances at 125/150% scaling produce highlight boxes that line up with
// the glyphs instead of a guessed constant character width.
func (t *Tool) measure(gtx layout.Context, env tool.Env, s string) int {
	if s == "" {
		return 0
	}
	key := fmt.Sprintf("%.3f/%.1f/%s", gtx.Metric.PxPerSp, env.Theme.Type.Code, s)
	if w, ok := t.measureCache[key]; ok {
		return w
	}
	w := env.UI.Measure(gtx, s, env.Theme.Type.Code, true).X
	if len(t.measureCache) > 8192 {
		t.measureCache = map[string]int{}
	}
	t.measureCache[key] = w
	return w
}

func closeGlyph(k Kind) string {
	if k == Array {
		return "]"
	}
	return "}"
}

func triangle(gtx layout.Context, col color.NRGBA, x, cy, size int, down bool) {
	var p clip.Path
	p.Begin(gtx.Ops)
	if down {
		p.MoveTo(f32.Pt(float32(x), float32(cy-size/4)))
		p.LineTo(f32.Pt(float32(x+size), float32(cy-size/4)))
		p.LineTo(f32.Pt(float32(x+size/2), float32(cy+size/2)))
	} else {
		p.MoveTo(f32.Pt(float32(x), float32(cy-size/2)))
		p.LineTo(f32.Pt(float32(x+size), float32(cy)))
		p.LineTo(f32.Pt(float32(x), float32(cy+size/2)))
	}
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

func (t *Tool) rowKey(d *Document, r Row) string {
	if r.Key != "" {
		return r.Key
	}
	if r.Node.KeyStart >= 0 {
		return t.keyText(d, r.Node)
	}
	return ""
}

func (t *Tool) keyText(d *Document, n Node) string {
	if n.KeyStart < 0 || n.KeyEnd <= n.KeyStart+1 || n.KeyEnd > len(d.Data()) {
		return ""
	}
	raw := previewToken(d.Data()[n.KeyStart:n.KeyEnd])
	if t.unescaped {
		return truncateClean(decodeStringString(raw), 40)
	}
	return truncateClean(string(raw[1:len(raw)-1]), 40)
}

// previewLimit bounds how much of a string token a row label decodes: rows
// show at most ~100 runes, so a multi-megabyte value must not be copied (and
// decoded) in full on every frame.
const previewLimit = 1024

// previewToken returns a string token cut to previewLimit bytes, still
// quoted, never ending inside an escape sequence.
func previewToken(raw []byte) []byte {
	if len(raw) <= previewLimit {
		return raw
	}
	// Walk escapes from the start so the cut never splits \n or \uXXXX.
	cut := 1
	for i := 1; i < previewLimit; {
		step := 1
		if raw[i] == '\\' {
			step = 2
			if i+1 < len(raw) && raw[i+1] == 'u' {
				step = 6
			}
		}
		if i+step > previewLimit {
			break
		}
		i += step
		cut = i
	}
	out := make([]byte, 0, cut+1)
	out = append(out, raw[:cut]...)
	return append(out, '"')
}

func (t *Tool) stringText(d *Document, n Node) string {
	raw := previewToken(d.Data()[n.Start:n.End])
	if !t.unescaped {
		return `"` + truncateClean(string(raw[1:len(raw)-1]), 100) + `"`
	}
	return `"` + truncateClean(decodeStringString(raw), 100) + `"`
}

func (t *Tool) rawValue(d *Document, n Node) string {
	end := n.End
	if end <= n.Start || end > len(d.Data()) {
		end = n.Start
	}
	return truncateClean(string(d.Data()[n.Start:end]), 100)
}

func (t *Tool) rowLabel(d *Document, r Row) string {
	switch r.Kind {
	case rowMore:
		return "load more children"
	case rowClose:
		return "closing bracket"
	}
	n := r.Node
	key := ""
	if k := t.rowKey(d, r); k != "" {
		key = k + ": "
	}
	switch {
	case n.Kind.container():
		if r.Expanded {
			return key + n.Kind.String() + " (expanded)"
		}
		kids, done := d.Children(n)
		s := fmt.Sprintf("%s %s, %d children", key, n.Kind, len(kids))
		if !done {
			s += "+"
		}
		return s
	case n.Kind == String:
		return key + t.stringText(d, n)
	default:
		return key + t.rawValue(d, n)
	}
}

func (t *Tool) openPathBar(gtx layout.Context) {
	t.openBar = true
	t.pathFocus = true
	t.openErr = ""
	t.pathEd.SetText("")
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
	t.browseOpen()
}

func (t *Tool) closePathBar(gtx layout.Context) {
	t.openBar = false
	t.openErr = ""
	t.pathFocus = false
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) tryOpen() {
	path := strings.TrimSpace(t.pathEd.Text())
	if path == "" {
		return
	}
	if err := t.OpenFile(path); err != nil {
		t.openErr = err.Error()
		t.invalidate()
		return
	}
	t.openBar = false
	t.pathFocus = false
	t.pathEd.SetText("")
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
	t.selRow = 0
	t.dirty = true
	t.rebuild()
	t.invalidate()
}

func (t *Tool) moveSelection(delta int) {
	if len(t.rows) == 0 {
		return
	}
	i := t.selRow
	for n := 0; n < abs(delta); n++ {
		step := 1
		if delta < 0 {
			step = -1
		}
		for {
			i += step
			if i < 0 || i >= len(t.rows) {
				i -= step
				break
			}
			if t.rows[i].Kind != rowClose {
				break
			}
		}
	}
	t.selRow = i
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) selectEdge(end bool) {
	if len(t.rows) == 0 {
		return
	}
	if end {
		t.selRow = len(t.rows) - 1
		for t.selRow > 0 && t.rows[t.selRow].Kind == rowClose {
			t.selRow--
		}
	} else {
		t.selRow = 0
	}
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) collapseOrParent() {
	row, ok := t.selectedRow()
	if !ok {
		return
	}
	if row.Kind == rowNode && row.Node.Kind.container() && row.Expanded {
		t.toggle(row.Node)
		return
	}
	if row.ParentStart >= 0 && row.ParentStart != row.Node.Start {
		if i := t.rowIndex(row.ParentStart); i >= 0 {
			t.selRow = i
			t.scrollSelected()
			t.invalidate()
		}
	}
}

func (t *Tool) expandOrChild() {
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if row.Node.Kind.container() && !row.Expanded {
		t.toggle(row.Node)
		return
	}
	if row.Expanded && t.selRow+1 < len(t.rows) {
		t.selRow++
		t.scrollSelected()
		t.invalidate()
	}
}

func (t *Tool) switchTab(delta int) {
	if !t.commitRaw() {
		return
	}
	t.mu.Lock()
	n := len(t.docs)
	if n == 0 {
		t.mu.Unlock()
		return
	}
	t.active = (t.active + delta + n) % n
	t.mu.Unlock()
	t.selRow = 0
	t.dirty = true
	t.rebuild()
	t.invalidate()
}

func (t *Tool) copySelected(gtx layout.Context) {
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	d := t.Active()
	if d == nil {
		return
	}
	n := row.Node
	var s string
	switch n.Kind {
	case String:
		raw := d.Data()[n.Start:n.End]
		if t.unescaped {
			s = decodeStringString(raw)
		} else {
			s = string(raw[1 : len(raw)-1])
		}
	case Object, Array:
		if n.Size() > 0 && n.Size() <= clipboardLimit {
			s = string(d.Data()[n.Start:n.End])
		}
	default:
		s = string(d.Data()[n.Start:n.End])
	}
	if s == "" {
		if n.Kind.container() {
			t.notify(clipboardTooBig, ui.LevelWarning)
		}
		return
	}
	t.writeClipboard(gtx, s)
	t.notify(fmt.Sprintf("Copied %s · %s", n.Kind.String(), formatBytes(len(s))), ui.LevelSuccess)
}

// clipboardLimit is the most text put on the clipboard at once. The system
// clipboard holds its own full copy (and Gio another while handing it
// over), so beyond this a file is the better way to move the data.
const clipboardLimit = 256 << 20

const clipboardTooBig = "Too large for the clipboard (over 256MB) · Save it to a file or the Library instead"

// writeClipboard puts text on the system clipboard.
func (t *Tool) writeClipboard(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
}

func formatBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// copyRaw copies exactly what the Raw pane shows: the escaped source, the
// edited buffer, or the document bytes in read-only mode.
func (t *Tool) copyRaw(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	var s string
	switch {
	case t.rawEscaped && d.EscapedSource() != nil:
		s = string(d.EscapedSource())
	case t.editing:
		s = t.rawArea.Editor.Text()
	default:
		s = t.rawArea.Editor.Text()
		if s == "" {
			s = string(d.Data())
		}
	}
	if s == "" {
		return
	}
	t.writeClipboard(gtx, s)
	label := "Copied"
	switch {
	case t.rawEscaped:
		label = "Copied original escaped text"
	case len(s) > 0 && s[0] == '"':
		label = "Copied escaped string"
	}
	t.notify(fmt.Sprintf("%s · %s", label, formatBytes(len(s))), ui.LevelSuccess)
}

func searchShortcut() string {
	return ui.Key("K")
}

func (t *Tool) setDefaultView(raw bool) {
	t.defaultRaw = raw
	if p, err := prefs.Load(); err == nil {
		if raw {
			p.JSONView = "raw"
		} else {
			p.JSONView = "tree"
		}
		_ = prefs.Save(p)
	}
	t.setNotice("Default view: "+map[bool]string{true: "Raw", false: "Tree"}[raw], false)
}

// setDefaultEditable persists whether Raw starts editable.
func (t *Tool) setDefaultEditable(editable bool) {
	t.defaultEditable = editable
	if p, err := prefs.Load(); err == nil {
		p.JSONEditable = editable
		_ = prefs.Save(p)
	}
	t.setNotice("Raw starts "+map[bool]string{true: "editable", false: "read-only"}[editable], false)
}

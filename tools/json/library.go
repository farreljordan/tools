package json

import (
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type libFile struct {
	Name string
	Path string
	Size int64
	Mod  time.Time
}

type libGroup struct {
	Name  string
	Files []libFile
}

type libRow struct {
	group bool
	name  string
	path  string
	mod   time.Time
	size  int64
	count int
}

func (t *Tool) refreshLibrary() {
	dir, err := libraryDir()
	if err != nil {
		t.saveErr = err.Error()
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.saveErr = err.Error()
		return
	}
	groups := map[string]*libGroup{}
	get := func(name string) *libGroup {
		g := groups[name]
		if g == nil {
			g = &libGroup{Name: name}
			groups[name] = g
		}
		return g
	}
	for _, e := range entries {
		if e.IsDir() {
			g := get(e.Name())
			files, err := os.ReadDir(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || filepath.Ext(f.Name()) != ".json" {
					continue
				}
				info, err := f.Info()
				if err != nil {
					continue
				}
				g.Files = append(g.Files, libFile{
					Name: f.Name(), Path: filepath.Join(dir, e.Name(), f.Name()),
					Size: info.Size(), Mod: info.ModTime(),
				})
			}
		}
	}
	root := get("Inbox")
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		root.Files = append(root.Files, libFile{Name: e.Name(), Path: filepath.Join(dir, e.Name()), Size: info.Size(), Mod: info.ModTime()})
	}
	var names []string
	for name, g := range groups {
		if len(g.Files) == 0 {
			delete(groups, name)
			continue
		}
		sort.Slice(g.Files, func(i, j int) bool { return g.Files[i].Mod.After(g.Files[j].Mod) })
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == "Inbox" {
			return true
		}
		if names[j] == "Inbox" {
			return false
		}
		return names[i] < names[j]
	})
	t.libGroups = t.libGroups[:0]
	for _, name := range names {
		t.libGroups = append(t.libGroups, *groups[name])
	}
	if len(t.libGroups) > 0 && len(t.libOpen) == 0 {
		t.libOpen[t.libGroups[0].Name] = true
	}
	t.rebuildLibRows()
}

func (t *Tool) rebuildLibRows() {
	t.libRows = t.libRows[:0]
	for _, g := range t.libGroups {
		t.libRows = append(t.libRows, libRow{group: true, name: g.Name, count: len(g.Files)})
		if !t.libOpen[g.Name] {
			continue
		}
		for _, f := range g.Files {
			t.libRows = append(t.libRows, libRow{name: f.Name, path: f.Path, mod: f.Mod, size: f.Size})
		}
	}
	if t.libSel >= len(t.libRows) {
		t.libSel = len(t.libRows) - 1
	}
	if t.libSel < 0 {
		t.libSel = 0
	}
}

func (t *Tool) openLibrary(gtx layout.Context) {
	t.refreshLibrary()
	t.libraryOpen = true
	t.libSel = 0
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeLibrary(gtx layout.Context) {
	t.libraryOpen = false
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) libraryKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameReturn},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			t.closeLibrary(gtx)
			return
		case key.NameUpArrow:
			if t.libSel > 0 {
				t.libSel--
			}
		case key.NameDownArrow:
			if t.libSel < len(t.libRows)-1 {
				t.libSel++
			}
		case key.NameReturn, key.NameEnter:
			t.activateLibRow(gtx)
		}
	}
}

func (t *Tool) activateLibRow(gtx layout.Context) {
	if t.libSel < 0 || t.libSel >= len(t.libRows) {
		return
	}
	r := t.libRows[t.libSel]
	if r.group {
		t.libOpen[r.name] = !t.libOpen[r.name]
		t.rebuildLibRows()
		return
	}
	if err := t.openLibraryFile(r.path, groupOf(r.path), r.mod); err != nil {
		t.saveErr = err.Error()
		return
	}
	t.closeLibrary(gtx)
}

func groupOf(path string) string {
	dir := filepath.Dir(path)
	if filepath.Base(dir) == "library" {
		return "Inbox"
	}
	return filepath.Base(dir)
}

func (t *Tool) libraryOverlay(gtx layout.Context, env tool.Env) {
	th := env.Theme
	// Scrim over the content pane.
	sz := gtx.Constraints.Max
	for t.libScrim.Clicked(gtx) {
		t.closeLibrary(gtx)
	}
	t.libScrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		ui.Fill(gtx, th.Palette.Scrim, image.Rectangle{Max: sz})
		return layout.Dimensions{Size: sz}
	})

	w := gtx.Dp(unit.Dp(600))
	if w > sz.X-gtx.Dp(unit.Dp(40)) {
		w = sz.X - gtx.Dp(unit.Dp(40))
	}
	h := gtx.Dp(unit.Dp(430))
	if h > sz.Y-gtx.Dp(unit.Dp(60)) {
		h = sz.Y - gtx.Dp(unit.Dp(60))
	}
	x := (sz.X - w) / 2
	y := gtx.Dp(unit.Dp(48))
	rect := image.Rect(x, y, x+w, y+h)
	ui.RRect(gtx, th.Palette.Panel, rect, gtx.Dp(12))
	ui.Border(gtx, th.Palette.Border, rect, gtx.Dp(12), 1)

	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Exact(rect.Size())

	headH := gtx.Dp(unit.Dp(56))
	func() {
		defer clip.Rect(image.Rect(0, 0, w, headH)).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(18), Right: unit.Dp(14), Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Library", th.Type.Large, th.Palette.Fg, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dir, _ := libraryDir()
					return env.UI.Label(gtx, ui.Ellipsis(dir, 70), th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}()
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, headH, w, headH+1))

	listRect := image.Rect(6, headH+6, w-6, h-gtx.Dp(unit.Dp(48)))
	if len(t.libRows) == 0 {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, "Nothing saved yet. Paste JSON and press Ctrl/Cmd+S.", th.Type.Body, th.Palette.Muted, false)
		})
	} else {
		off := op.Offset(listRect.Min).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(listRect.Size())
		if len(t.libClicks) < len(t.libRows) {
			t.libClicks = append(t.libClicks, make([]widget.Clickable, len(t.libRows)-len(t.libClicks))...)
		}
		t.libList.Layout(gtx, len(t.libRows), func(gtx layout.Context, i int) layout.Dimensions {
			return t.libRow(gtx, env, i)
		})
		off.Pop()
	}

	foot := image.Rect(0, h-gtx.Dp(unit.Dp(42)), w, h)
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(foot.Min.X, foot.Min.Y, foot.Max.X, foot.Min.Y+1))
	rectLayout(gtx, foot, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = foot.Dy()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "↑↓ move   ↵ open / fold   esc close", th.Type.Micro, th.Palette.Faint, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for t.revealClick.Clicked(gtx) {
						dir, _ := libraryDir()
						if err := revealFolder(dir); err != nil {
							t.setNotice("Could not open folder: "+err.Error(), true)
						}
					}
					return t.revealClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, "Open folder", th.Type.Small, th.Palette.Accent, false)
					})
				}),
			)
		})
	})
}

func (t *Tool) libRow(gtx layout.Context, env tool.Env, i int) layout.Dimensions {
	th := env.Theme
	r := t.libRows[i]
	h := gtx.Dp(unit.Dp(34))
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, h)
	if i == t.libSel {
		ui.RRect(gtx, th.Palette.Selection, rect, gtx.Dp(6))
	}
	for t.libClicks[i].Clicked(gtx) {
		t.libSel = i
		t.activateLibRow(gtx)
	}
	d := t.libClicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.group {
						glyph := "›"
						if t.libOpen[r.name] {
							glyph = "⌄"
						}
						return env.UI.Label(gtx, glyph, th.Type.Body, th.Palette.Faint, false)
					}
					return env.UI.Label(gtx, "  ", th.Type.Body, th.Palette.Faint, false)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					c := th.Palette.Muted
					if r.group {
						c = th.Palette.Fg
					}
					return env.UI.Label(gtx, r.name, th.Type.Body, c, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.group {
						return env.UI.Label(gtx, fmt.Sprintf("%d", r.count), th.Type.Small, th.Palette.Faint, false)
					}
					return env.UI.Label(gtx, formatBytes(int(r.size))+"  ·  "+r.mod.Format("Jan 2 15:04"), th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(r.name).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
	return d
}

func revealFolder(path string) error {
	if path == "" {
		return fmt.Errorf("no library folder")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("explorer", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

func (t *Tool) requestPaste(gtx layout.Context) {
	gtx.Execute(clipboard.ReadCmd{Tag: &t.pasteTag})
}

func (t *Tool) receivePaste(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &t.pasteTag, Type: "application/text"})
		if !ok {
			break
		}
		de, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		r := de.Open()
		data, err := readLimited(r, pasteLimit+1)
		r.Close()
		if err != nil {
			t.setNotice("Paste failed: "+err.Error(), true)
			continue
		}
		if len(data) > pasteLimit {
			t.setNotice("Paste failed: clipboard is larger than 128MB", true)
			continue
		}
		t.mu.Lock()
		id := t.nextID
		t.nextID++
		t.mu.Unlock()
		d, err := openPasted(id, data)
		if err != nil {
			t.setNotice("Paste failed: "+err.Error(), true)
			continue
		}
		t.addDocument(d)
	}
}

func (t *Tool) setNotice(msg string, isErr bool) {
	t.copyNote = msg
	t.copyAt = time.Now()
	t.copyErr = isErr
	t.invalidate()
}

func readLimited(r io.Reader, limit int) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, int64(limit)))
}

func (t *Tool) startSave(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	folder := d.libraryGroup
	if folder == "" {
		if p, err := prefs.Load(); err == nil && p.LastSaveFolder != "" {
			folder = p.LastSaveFolder
		} else {
			folder = "Inbox"
		}
	}
	t.saveBar = true
	t.saveFocus = true
	t.saveErr = ""
	t.saveFolder.SetText(folder)
	t.saveFolder.SetCaret(0, len(folder))
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) trySave(gtx layout.Context) {
	if err := t.saveActive(t.saveFolder.Text()); err != nil {
		t.saveErr = err.Error()
		t.setNotice("Save failed: "+err.Error(), true)
		t.invalidate()
		return
	}
	t.saveBar = false
	t.saveFocus = false
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) closeSave(gtx layout.Context) {
	t.saveBar = false
	t.saveFocus = false
	t.saveErr = ""
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) saveBarView(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	th := env.Theme
	ui.Fill(gtx, th.Palette.Panel, rect)
	ui.Fill(gtx, th.Palette.Border, image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y))
	func() {
		defer clip.Rect(rect).Push(gtx.Ops).Pop()
		layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Save to", th.Type.Small, th.Palette.Muted, false)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					ed := materialEditor(env, &t.saveFolder, "Folder name, e.g. Project X")
					return ed.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t.saveErr != "" {
						return env.UI.Label(gtx, ui.Ellipsis(t.saveErr, 60), th.Type.Micro, th.Palette.Error, false)
					}
					return env.UI.Label(gtx, "↵ save   esc cancel", th.Type.Micro, th.Palette.Faint, false)
				}),
			)
		})
	}()
}

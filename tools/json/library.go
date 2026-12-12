package json

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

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
		sort.Slice(g.Files, func(i, j int) bool { return g.Files[i].Mod.After(g.Files[j].Mod) })
		names = append(names, name)
	}
	if _, ok := groups["Inbox"]; !ok {
		groups["Inbox"] = &libGroup{Name: "Inbox"}
		names = append(names, "Inbox")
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
	t.libMode = 0
	t.libSel = 0
	t.libNewFolder = false
	t.libConfirmDel = false
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) openSaveLibrary(gtx layout.Context) {
	if t.Active() == nil {
		return
	}
	t.refreshLibrary()
	t.libraryOpen = true
	t.libMode = 1
	t.libSel = 0
	t.libNewFolder = false
	t.libConfirmDel = false
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeLibrary(gtx layout.Context) {
	t.libraryOpen = false
	t.libNewFolder = false
	t.libConfirmDel = false
	if t.host != nil {
		t.host.CaptureKeyboard(false)
		t.host.Invalidate()
	}
}

func (t *Tool) libraryKeys(gtx layout.Context) {
	if t.libNewFolder {
		if t.libFolderFocus {
			t.libFolderFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.libFolderEd})
		}
		for {
			ev, ok := t.libFolderEd.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.tryCreateFolder(gtx)
			}
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				t.libNewFolder = false
				t.libFolderErr = ""
				gtx.Execute(key.FocusCmd{})
			}
		}
		return
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameReturn},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameDeleteBackward},
			key.Filter{Name: key.NameDeleteForward},
			key.Filter{Name: "N"},
			key.Filter{Name: "D"},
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
				t.libConfirmDel = false
			}
		case key.NameDownArrow:
			if t.libSel < len(t.libRows)-1 {
				t.libSel++
				t.libConfirmDel = false
			}
		case key.NameReturn, key.NameEnter:
			t.activateLibRow(gtx)
		case key.NameDeleteBackward, key.NameDeleteForward, "D":
			t.deleteLibSelected(gtx)
		case "N":
			t.startNewFolder(gtx)
		}
	}
}

func (t *Tool) startNewFolder(gtx layout.Context) {
	t.libNewFolder = true
	t.libFolderFocus = true
	t.libFolderErr = ""
	t.libFolderEd.SetText("")
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) tryCreateFolder(gtx layout.Context) {
	name := sanitizeName(t.libFolderEd.Text())
	if name == "" {
		t.libFolderErr = "Enter a folder name"
		return
	}
	dir, err := libraryDir()
	if err != nil {
		t.libFolderErr = err.Error()
		return
	}
	full := filepath.Join(dir, name)
	if _, err := os.Stat(full); err == nil {
		t.libFolderErr = "Folder already exists"
		return
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.libFolderErr = err.Error()
		return
	}
	t.libOpen[name] = true
	t.libNewFolder = false
	t.libFolderErr = ""
	t.refreshLibrary()
	for i, r := range t.libRows {
		if r.group && r.name == name {
			t.libSel = i
			break
		}
	}
	gtx.Execute(key.FocusCmd{})
	t.invalidate()
}

func (t *Tool) deleteLibSelected(gtx layout.Context) {
	if t.libSel < 0 || t.libSel >= len(t.libRows) {
		return
	}
	r := t.libRows[t.libSel]
	if !t.libConfirmDel {
		t.libConfirmDel = true
		t.setNotice("Press Delete again to remove "+r.name, true)
		return
	}
	t.libConfirmDel = false
	dir, err := libraryDir()
	if err != nil {
		t.libFolderErr = err.Error()
		return
	}
	if r.group {
		if r.name == "Inbox" {
			t.libFolderErr = "Inbox cannot be deleted"
			return
		}
		err = os.RemoveAll(filepath.Join(dir, r.name))
	} else if r.path != "" {
		err = os.Remove(r.path)
	}
	if err != nil && !os.IsNotExist(err) {
		t.libFolderErr = err.Error()
		return
	}
	t.refreshLibrary()
	if t.libSel >= len(t.libRows) {
		t.libSel = len(t.libRows) - 1
	}
	t.invalidate()
}

func (t *Tool) activateLibRow(gtx layout.Context) {
	if t.libSel < 0 || t.libSel >= len(t.libRows) {
		return
	}
	r := t.libRows[t.libSel]
	if r.group {
		if t.libMode == 1 {
			if err := t.saveActive(r.name); err != nil {
				t.libFolderErr = err.Error()
				t.setNotice("Save failed: "+err.Error(), true)
				return
			}
			t.closeLibrary(gtx)
			t.setNotice("Saved to "+r.name, false)
			return
		}
		t.libOpen[r.name] = !t.libOpen[r.name]
		t.rebuildLibRows()
		return
	}
	if t.libMode == 1 {
		return
	}
	if err := t.openLibraryFile(r.path, groupOf(r.path), r.mod); err != nil {
		t.libFolderErr = err.Error()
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
	h := gtx.Dp(unit.Dp(440))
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

	headH := gtx.Dp(unit.Dp(58))
	for t.libNewClick.Clicked(gtx) {
		t.startNewFolder(gtx)
	}
	ui.CenterRow(gtx, image.Rect(0, 0, w, headH), unit.Dp(18), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				title := "Library"
				sub := "App storage · list, pick, create or delete folders"
				if t.libMode == 1 {
					title = "Save to folder"
					sub = "Pick a folder, or create a new one"
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, title, th.Type.Large, th.Palette.Fg, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, sub, th.Type.Micro, th.Palette.Faint, false)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, &t.libNewClick, ui.ButtonStyle{Label: "New folder", Shortcut: "N"})
			}),
		)
	})
	ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(0, headH, w, headH+1))

	listTop := headH + 1
	if t.libNewFolder {
		barH := gtx.Dp(unit.Dp(50))
		barRect := image.Rect(0, listTop, w, listTop+barH)
		env.UI.PromptBar(gtx, barRect, "New folder", "Folder name", t.libFolderErr, "↵ create   esc cancel", &t.libFolderEd)
		listTop += barH
	}

	listRect := image.Rect(6, listTop+4, w-6, h-gtx.Dp(unit.Dp(44)))
	if len(t.libRows) == 0 {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return env.UI.Label(gtx, "No saved files yet. Create a folder, then save a document into it.", th.Type.Body, th.Palette.Muted, false)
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
	for t.libDeleteClick.Clicked(gtx) {
		t.deleteLibSelected(gtx)
	}
	ui.CenterRow(gtx, foot, unit.Dp(16), unit.Dp(10), func(gtx layout.Context) layout.Dimensions {
		hint := "↑↓ move   ↵ open / fold   n new folder   d delete   esc close"
		if t.libMode == 1 {
			hint = "↑↓ move   ↵ save into folder   n new folder   d delete   esc close"
		}
		if t.libConfirmDel {
			hint = "Press Delete again to confirm"
		}
		if t.libFolderErr != "" {
			hint = t.libFolderErr
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				col := th.Palette.Faint
				if t.libConfirmDel || t.libFolderErr != "" {
					col = th.Palette.Error
				}
				return env.UI.Label(gtx, hint, th.Type.Micro, col, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, &t.libDeleteClick, ui.ButtonStyle{Label: "Delete", Variant: ui.BtnDanger, Compact: true})
			}),
		)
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
	t.openSaveLibrary(gtx)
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
	env.UI.PromptBar(gtx, rect, "Save to", "Folder name, e.g. Project X", t.saveErr, "↵ save   esc cancel", &t.saveFolder)
}

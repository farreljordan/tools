package json

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
	group string
	Name  string
	Path  string
	Size  int64
	Mod   time.Time
}

type libGroup struct {
	Name  string
	Files []libFile
}

type libRow struct {
	group  bool
	empty  bool
	folder string
	name   string
	path   string
	mod    time.Time
	size   int64
	count  int // folders: files inside, including subfolders
	// folders is how many folders a folder row holds directly; depth is
	// the row's nesting level (0 = top).
	folders int
	depth   int
}

// Library folders can nest. A folder's name is its path under the library
// directory with "/" separators ("clients/agoda"); Default is the top level.

// libParent is the folder holding name, "" for a top-level folder.
func libParent(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return ""
}

// libBase is the folder's own name, without its parents.
func libBase(name string) string {
	return name[strings.LastIndexByte(name, '/')+1:]
}

// libFolderDir is the folder's directory on disk.
func libFolderDir(dir, name string) string {
	if name == "" || isDefaultGroup(name) {
		return dir
	}
	return filepath.Join(dir, filepath.FromSlash(name))
}

// sanitizeFolder cleans every segment of a folder path.
func sanitizeFolder(name string) string {
	var parts []string
	for _, seg := range strings.Split(filepath.ToSlash(name), "/") {
		if seg = sanitizeName(seg); seg != "" {
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}

func (t *Tool) refreshLibrary() {
	dir, err := libraryDir()
	if err != nil {
		t.saveErr = err.Error()
		return
	}
	groups := map[string]*libGroup{libDefault: {Name: libDefault}}
	get := func(name string) *libGroup {
		g := groups[name]
		if g == nil {
			g = &libGroup{Name: name}
			groups[name] = g
		}
		return g
	}
	err = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil || rel == "." {
			return nil
		}
		if strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			get(rel)
			return nil
		}
		if filepath.Ext(e.Name()) != ".json" {
			return nil
		}
		info, ierr := e.Info()
		if ierr != nil {
			return nil
		}
		folder := libParent(rel)
		if folder == "" {
			folder = libDefault
		}
		g := get(folder)
		g.Files = append(g.Files, libFile{Name: e.Name(), Path: path, Size: info.Size(), Mod: info.ModTime()})
		return nil
	})
	if err != nil {
		t.saveErr = err.Error()
		return
	}
	var names []string
	for name, g := range groups {
		sort.Slice(g.Files, func(i, j int) bool { return g.Files[i].Mod.After(g.Files[j].Mod) })
		names = append(names, name)
	}
	// Default first, then folders in path order, so a parent always comes
	// before its children.
	sort.Slice(names, func(i, j int) bool {
		if names[i] == libDefault || names[j] == libDefault {
			return names[i] == libDefault && names[j] != libDefault
		}
		a, b := strings.Split(names[i], "/"), strings.Split(names[j], "/")
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	t.libGroups = t.libGroups[:0]
	for _, name := range names {
		t.libGroups = append(t.libGroups, *groups[name])
	}
	if _, seen := t.libOpen[libDefault]; !seen {
		t.libOpen[libDefault] = true
	}
	t.rebuildLibRows()
}

// openLibAncestors expands every folder above name so its row is visible.
func (t *Tool) openLibAncestors(name string) {
	for p := libParent(name); p != ""; p = libParent(p) {
		t.libOpen[p] = true
	}
}

// libDefault names the Library's top level: files saved directly in the
// library folder rather than in a subfolder. It is only a label; nothing on
// disk is called that. Earlier versions called it "Root".
const libDefault = "Default"

// isDefaultGroup reports whether name means the top level, including the
// old "Root" label still found in saved preferences.
func isDefaultGroup(name string) bool {
	return strings.EqualFold(name, libDefault) || strings.EqualFold(name, "Root")
}

// libRow kinds.
const (
	libRowFolder = iota
	libRowFile
	libRowEmpty
)

func (t *Tool) rebuildLibRows() {
	t.libRows = t.libRows[:0]
	byName := map[string]*libGroup{}
	kids := map[string][]string{}
	var top []string
	for i := range t.libGroups {
		g := &t.libGroups[i]
		byName[g.Name] = g
		if g.Name == libDefault {
			top = append(top, g.Name)
			continue
		}
		if p := libParent(g.Name); p == "" {
			top = append(top, g.Name)
		} else {
			kids[p] = append(kids[p], g.Name)
		}
	}
	// total counts the files in a folder and every folder inside it.
	var total func(name string) int
	total = func(name string) int {
		n := len(byName[name].Files)
		for _, k := range kids[name] {
			n += total(k)
		}
		return n
	}
	var emit func(name string, depth int)
	emit = func(name string, depth int) {
		g := byName[name]
		if g == nil {
			return
		}
		t.libRows = append(t.libRows, libRow{group: true, name: name, count: total(name), folders: len(kids[name]), depth: depth})
		if !t.libOpen[name] {
			return
		}
		if len(g.Files) == 0 && len(kids[name]) == 0 {
			t.libRows = append(t.libRows, libRow{empty: true, name: name, depth: depth + 1})
			return
		}
		for _, k := range kids[name] {
			emit(k, depth+1)
		}
		for _, f := range g.Files {
			t.libRows = append(t.libRows, libRow{name: f.Name, path: f.Path, mod: f.Mod, size: f.Size, folder: name, depth: depth + 1})
		}
	}
	for _, name := range top {
		emit(name, 0)
	}
	if t.libSel >= len(t.libRows) {
		t.libSel = len(t.libRows) - 1
	}
	if t.libSel < 0 {
		t.libSel = 0
	}
	if t.libSel < len(t.libRows) && t.libRows[t.libSel].empty && t.libSel > 0 {
		t.libSel--
	}
}

func (t *Tool) libFileCount() int {
	n := 0
	for _, g := range t.libGroups {
		n += len(g.Files)
	}
	return n
}

// libTarget is the folder the selected row belongs to (save destination).
func (t *Tool) libTarget() string {
	if t.libSel >= 0 && t.libSel < len(t.libRows) {
		r := t.libRows[t.libSel]
		if r.group || r.empty {
			return r.name
		}
		return r.folder
	}
	return libDefault
}

func (t *Tool) openLibrary(gtx layout.Context) {
	if t.rawView && t.editDirty && !t.commitRaw() {
		return
	}
	t.refreshLibrary()
	t.libraryOpen = true
	t.libMode = 0
	t.libSel = 0
	for i, r := range t.libRows {
		if !r.group && !r.empty {
			t.libSel = i
			break
		}
	}
	t.libNewFolder = false
	t.libConfirmDel = false
	t.libFolderErr = ""
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

// openSaveLibrary opens the Library as a save dialog: a name field plus the
// folder list. The last used folder is preselected.
func (t *Tool) openSaveLibrary(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	if !t.commitRaw() {
		return
	}
	d = t.Active()
	t.refreshLibrary()
	t.libraryOpen = true
	t.libMode = 1
	t.libSel = 0
	t.libNewFolder = false
	t.libConfirmDel = false
	t.libFolderErr = ""
	last := d.libraryGroup
	if last == "" {
		if p, err := prefs.Load(); err == nil {
			last = p.LastSaveFolder
			if isDefaultGroup(last) {
				last = libDefault
			}
		}
	}
	t.openLibAncestors(last)
	t.rebuildLibRows()
	for i, r := range t.libRows {
		if r.group && r.name == last {
			t.libSel = i
		}
	}
	name := suggestName(d)
	t.saveNameEd.SetText(name)
	t.saveNameEd.SetCaret(len([]rune(name)), 0)
	t.saveNameFocus = true
	if t.host != nil {
		t.host.CaptureKeyboard(true)
		t.host.Invalidate()
	}
}

func (t *Tool) closeLibrary(gtx layout.Context) {
	t.libraryOpen = false
	t.libNewFolder = false
	t.libConfirmDel = false
	t.libFolderErr = ""
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(t.rawView && t.editing)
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
				if t.libMode == 1 {
					t.saveNameFocus = true
				}
			}
		}
		return
	}
	if t.libMode == 1 {
		if t.saveNameFocus {
			t.saveNameFocus = false
			gtx.Execute(key.FocusCmd{Tag: &t.saveNameEd})
		}
		for {
			ev, ok := t.saveNameEd.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				t.saveToLibrary(gtx)
			}
		}
	}
	filters := []event.Filter{
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
		key.Filter{Name: key.NameReturn},
		key.Filter{Name: key.NameEnter},
		key.Filter{Name: key.NameEscape},
		key.Filter{Name: "N", Required: key.ModShortcut, Optional: key.ModShift},
	}
	// Letter shortcuts only when no text field is in use.
	if t.libMode == 0 {
		filters = append(filters,
			key.Filter{Name: key.NameDeleteBackward},
			key.Filter{Name: key.NameDeleteForward},
			key.Filter{Name: "N"},
		)
	}
	for {
		ev, ok := gtx.Event(filters...)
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
			t.moveLibSel(-1)
		case key.NameDownArrow:
			t.moveLibSel(1)
		case key.NameReturn, key.NameEnter:
			if t.libMode == 1 {
				t.saveToLibrary(gtx)
			} else {
				t.activateLibRow(gtx)
			}
		case key.NameDeleteBackward, key.NameDeleteForward:
			t.deleteLibSelected(gtx)
		case "N":
			t.startNewFolder(gtx)
		}
	}
}

func (t *Tool) moveLibSel(delta int) {
	i := t.libSel
	for {
		i += delta
		if i < 0 || i >= len(t.libRows) {
			return
		}
		if !t.libRows[i].empty {
			break
		}
	}
	t.libSel = i
	t.libConfirmDel = false
	t.libFolderErr = ""
	t.libList.ScrollTo(i)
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
	// The new folder goes inside the selected folder (or the folder of the
	// selected file); at the top level when Default is selected.
	parent := t.libTarget()
	if isDefaultGroup(parent) {
		parent = ""
	}
	if parent == "" && isDefaultGroup(name) {
		t.libFolderErr = "A folder named " + name + " already exists"
		return
	}
	if parent != "" {
		name = parent + "/" + name
	}
	full := libFolderDir(dir, name)
	if _, err := os.Stat(full); err == nil {
		t.libFolderErr = "A folder named " + libBase(name) + " already exists here"
		return
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.libFolderErr = err.Error()
		return
	}
	t.openLibAncestors(name)
	if parent != "" {
		t.libOpen[parent] = true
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
	if t.libMode == 1 {
		t.saveNameFocus = true
	}
	t.notify("Created folder "+name, ui.LevelSuccess)
	t.invalidate()
}

func (t *Tool) deleteLibSelected(gtx layout.Context) {
	if t.libSel < 0 || t.libSel >= len(t.libRows) {
		return
	}
	r := t.libRows[t.libSel]
	if r.empty {
		return
	}
	def := r.group && isDefaultGroup(r.name)
	if !t.libConfirmDel {
		t.libConfirmDel = true
		t.libFolderErr = ""
		if def {
			t.notify("Delete every file in Default? Press Delete again to confirm.", ui.LevelWarning)
		}
		return
	}
	t.libConfirmDel = false
	dir, err := libraryDir()
	if err != nil {
		t.libFolderErr = err.Error()
		return
	}
	if def {
		entries, rerr := os.ReadDir(dir)
		err = rerr
		if err == nil {
			for _, e := range entries {
				if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
					continue
				}
				if rerr := os.Remove(filepath.Join(dir, e.Name())); rerr != nil && err == nil {
					err = rerr
				}
			}
		}
	} else if r.group {
		err = os.RemoveAll(libFolderDir(dir, r.name))
	} else if r.path != "" {
		err = os.Remove(r.path)
	}
	if err != nil && !os.IsNotExist(err) {
		t.libFolderErr = err.Error()
		t.notify("Delete failed: "+err.Error(), ui.LevelError)
		return
	}
	// An open tab of a deleted file stays open but is no longer stored.
	t.mu.RLock()
	for _, d := range t.docs {
		inFolder := r.group && (d.libraryGroup == r.name || strings.HasPrefix(d.libraryGroup, r.name+"/"))
		if d.libraryPath != "" && (d.libraryPath == r.path || inFolder) {
			d.libraryPath, d.libraryGroup, d.modified = "", "", true
		}
	}
	t.mu.RUnlock()
	t.refreshLibrary()
	t.recentAt = time.Time{}
	if r.group {
		t.notify("Deleted folder "+r.name, ui.LevelSuccess)
	} else {
		t.notify("Deleted "+trimJSON(r.name), ui.LevelSuccess)
	}
	t.invalidate()
}

func (t *Tool) activateLibRow(gtx layout.Context) {
	if t.libSel < 0 || t.libSel >= len(t.libRows) {
		return
	}
	r := t.libRows[t.libSel]
	if r.empty {
		return
	}
	if r.group {
		t.libOpen[r.name] = !t.libOpen[r.name]
		t.rebuildLibRows()
		return
	}
	if t.libMode == 1 {
		t.saveNameEd.SetText(trimJSON(r.name))
		return
	}
	if err := t.openLibraryFile(r.path, groupOf(r.path), r.mod); err != nil {
		t.libFolderErr = err.Error()
		t.notify("Open failed: "+err.Error(), ui.LevelError)
		return
	}
	t.closeLibrary(gtx)
	t.notify("Opened "+trimJSON(r.name), ui.LevelSuccess)
}

// saveToLibrary is the save dialog's primary action.
func (t *Tool) saveToLibrary(gtx layout.Context) {
	d := t.Active()
	if d == nil {
		return
	}
	name := sanitizeName(strings.TrimSuffix(strings.TrimSpace(t.saveNameEd.Text()), ".json"))
	if name == "" {
		t.libFolderErr = "Enter a name"
		return
	}
	folder := t.libTarget()
	dir, err := libraryDir()
	if err != nil {
		t.libFolderErr = err.Error()
		return
	}
	target := filepath.Join(libFolderDir(dir, folder), name+".json")
	// The confirmation is for this exact target: changing the name or
	// folder after the warning must ask again.
	if _, err := os.Stat(target); err == nil && target != d.libraryPath && !(t.libConfirmDel && t.libConfirmTarget == target) {
		t.libConfirmDel = true
		t.libConfirmTarget = target
		t.libFolderErr = name + " already exists in " + folder + " · press Save again to replace it"
		return
	}
	t.libConfirmDel = false
	t.libConfirmTarget = ""
	fromDisk := ""
	if d.diskPath != "" {
		fromDisk = filepath.Base(d.diskPath)
	}
	if err := t.saveActiveAs(folder, name); err != nil {
		t.libFolderErr = err.Error()
		t.notify("Save failed: "+err.Error(), ui.LevelError)
		return
	}
	t.closeLibrary(gtx)
	t.recentAt = time.Time{}
	if fromDisk != "" {
		t.notifySaved("Saved a copy to Library · " + folder + " / " + name + " · " + fromDisk + " is unchanged")
		return
	}
	t.notifySaved("Saved · " + folder + " / " + name)
}

// groupOf is the Library folder a stored file is in.
func groupOf(path string) string {
	if dir, err := libraryDir(); err == nil {
		if rel, err := filepath.Rel(dir, filepath.Dir(path)); err == nil && !strings.HasPrefix(rel, "..") {
			if rel == "." {
				return libDefault
			}
			return filepath.ToSlash(rel)
		}
	}
	dir := filepath.Dir(path)
	if filepath.Base(dir) == "library" {
		return libDefault
	}
	return filepath.Base(dir)
}

func (t *Tool) libraryOverlay(gtx layout.Context, env tool.Env) {
	th := env.Theme
	p := th.Palette
	sz := gtx.Constraints.Max
	saving := t.libMode == 1
	for t.libNewClick.Clicked(gtx) {
		t.startNewFolder(gtx)
	}
	for t.libDeleteClick.Clicked(gtx) {
		t.deleteLibSelected(gtx)
	}
	for t.btn("lib.cancel").Clicked(gtx) {
		t.closeLibrary(gtx)
	}
	for t.btn("lib.close").Clicked(gtx) {
		t.closeLibrary(gtx)
	}
	for t.btn("lib.primary").Clicked(gtx) {
		if saving {
			t.saveToLibrary(gtx)
		} else {
			t.activateLibRow(gtx)
		}
	}
	if !t.libraryOpen {
		return
	}

	w := gtx.Dp(unit.Dp(660))
	if w > sz.X-gtx.Dp(unit.Dp(40)) {
		w = sz.X - gtx.Dp(unit.Dp(40))
	}
	h := gtx.Dp(unit.Dp(500))
	if h > sz.Y-gtx.Dp(unit.Dp(48)) {
		h = sz.Y - gtx.Dp(unit.Dp(48))
	}
	x := (sz.X - w) / 2
	y := (sz.Y - h) / 2
	rect := image.Rect(x, y, x+w, y+h)
	if t.libScrim.Clicked(gtx, rect) {
		t.closeLibrary(gtx)
		return
	}
	defer env.UI.FadeIn(gtx, &t.libList)()
	ui.Fill(gtx, p.Scrim, image.Rectangle{Max: sz})
	rad := gtx.Dp(10)
	ui.RRect(gtx, p.Shadow, rect.Add(image.Pt(0, gtx.Dp(4))).Inset(-gtx.Dp(2)), rad+gtx.Dp(2))
	ui.Box(gtx, rect, rad, p.Panel, p.Border)
	off := op.Offset(rect.Min).Push(gtx.Ops)
	defer off.Pop()
	defer clip.RRect{Rect: image.Rectangle{Max: rect.Size()}, NW: rad, NE: rad, SW: rad, SE: rad}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(rect.Size())

	// Header.
	headH := gtx.Dp(unit.Dp(60))
	ui.CenterRow(gtx, image.Rect(0, 0, w, headH), unit.Dp(20), unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				title, sub := "Library", "Documents you saved in the app"
				if saving {
					title, sub = "Save to Library", "Name it, pick a folder, press Save"
					if d := t.Active(); d != nil && d.diskPath != "" {
						sub = "Saves a copy · from then on this tab edits the copy, never " + filepath.Base(d.diskPath)
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Strong(gtx, title, th.Type.Medium, p.Fg, false)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, sub, th.Type.Small, p.Faint, false)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, &t.libNewClick, ui.ButtonStyle{Label: "New folder", Icon: ui.IconNewFolder, Compact: true})
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.IconBtn(gtx, t.btn("lib.close"), ui.IconClose, "Close", "Esc", 28, false)
			}),
		)
	})
	yy := headH
	ui.Fill(gtx, p.BorderSoft, image.Rect(0, yy-1, w, yy))
	if saving {
		rowH := gtx.Dp(unit.Dp(56))
		ui.CenterRow(gtx, image.Rect(0, yy, w, yy+rowH), unit.Dp(20), unit.Dp(20), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(12)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, "Name", th.Type.Small, p.Muted, false)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Input(gtx, &t.saveNameEd, "File name", false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, ".json", th.Type.Small, p.Faint, true)
				}),
			)
		})
		yy += rowH
		ui.Fill(gtx, p.BorderSoft, image.Rect(0, yy-1, w, yy))
	}
	if t.libNewFolder {
		barH := gtx.Dp(promptH)
		title := "New folder"
		if parent := t.libTarget(); !isDefaultGroup(parent) {
			title = "New folder in " + ui.Ellipsis(parent, 40)
		}
		env.UI.PromptBar(gtx, image.Rect(0, yy, w, yy+barH), title, "Folder name", t.libFolderErr, "Enter create   Esc cancel", &t.libFolderEd)
		yy += barH
	}

	// Column header.
	colH := gtx.Dp(unit.Dp(30))
	sizeW, dateW := gtx.Dp(unit.Dp(76)), gtx.Dp(unit.Dp(128))
	padL, padR := gtx.Dp(unit.Dp(20)), gtx.Dp(unit.Dp(20))
	ui.Fill(gtx, p.Rail, image.Rect(0, yy, w, yy+colH))
	col := func(txt string, x0, x1 int, right bool) {
		rectLayout(gtx, image.Rect(x0, yy, x1, yy+colH), func(gtx layout.Context) layout.Dimensions {
			return ui.AlignV(gtx, right, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, txt, th.Type.Micro, p.Faint, false)
			})
		})
	}
	col("Name", padL, w-padR-sizeW-dateW, false)
	col("Size", w-padR-sizeW-dateW, w-padR-dateW, true)
	col("Modified", w-padR-dateW, w-padR, true)
	yy += colH
	ui.Fill(gtx, p.BorderSoft, image.Rect(0, yy-1, w, yy))

	footH := gtx.Dp(unit.Dp(58))
	listRect := image.Rect(0, yy+gtx.Dp(4), w, h-footH)
	if t.libFileCount() == 0 && !saving && len(t.libGroups) <= 1 {
		rectLayout(gtx, listRect, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.IconBox(gtx, ui.IconFolder, p.Faint, 32)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, "Your Library is empty", th.Type.Medium, p.Fg, false)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Label(gtx, "Press Save ("+ui.Key("S")+") on any document · create folders to group them", th.Type.Small, p.Faint, false)
					}),
				)
			})
		})
	} else {
		if len(t.libClicks) < len(t.libRows) {
			t.libClicks = append(t.libClicks, make([]widget.Clickable, len(t.libRows)-len(t.libClicks))...)
		}
		rectLayout(gtx, listRect, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return env.UI.List(gtx, &t.libList, len(t.libRows), func(gtx layout.Context, i int) layout.Dimensions {
					return t.libRow(gtx, env, i, sizeW, dateW)
				})
			})
		})
		if t.hasPendingLibToggle {
			name := t.pendingLibToggle
			t.hasPendingLibToggle = false
			t.libOpen[name] = !t.libOpen[name]
			t.rebuildLibRows()
		}
	}

	// Footer: status on the left, actions on the right.
	foot := image.Rect(0, h-footH, w, h)
	ui.Fill(gtx, p.Rail, foot)
	ui.Fill(gtx, p.BorderSoft, image.Rect(0, foot.Min.Y, w, foot.Min.Y+1))
	var sel libRow
	hasSel := t.libSel >= 0 && t.libSel < len(t.libRows)
	if hasSel {
		sel = t.libRows[t.libSel]
	}
	ui.CenterRow(gtx, foot, unit.Dp(20), unit.Dp(16), func(gtx layout.Context) layout.Dimensions {
		hint, hintCol := "↑↓ move   Enter open   N new folder   Del delete", p.Faint
		if saving {
			hint = "Saving into " + t.libTarget()
		}
		if t.libConfirmDel && !saving {
			what := trimJSON(sel.name)
			if sel.group && isDefaultGroup(sel.name) {
				what = fmt.Sprintf("all %d file(s) in %s", sel.count, sel.name)
			} else if sel.group {
				what = fmt.Sprintf("folder %s and its %d file(s)", sel.name, sel.count)
				if sel.folders > 0 {
					what = fmt.Sprintf("folder %s with its subfolders and %d file(s)", sel.name, sel.count)
				}
			}
			hint, hintCol = "Delete "+what+"? This cannot be undone.", p.Error
		}
		if t.libFolderErr != "" {
			hint, hintCol = t.libFolderErr, p.Error
		}
		primary, primaryIcon := "Open", ui.IconOpenFile
		if saving {
			primary, primaryIcon = "Save", ui.IconSave
		} else if hasSel && sel.group {
			primary, primaryIcon = "Expand", ui.IconExpandAll
			if t.libOpen[sel.name] {
				primary, primaryIcon = "Collapse", ui.IconCollapseAll
			}
		}
		delLabel := "Delete"
		if t.libConfirmDel && !saving {
			delLabel = "Confirm delete"
		}
		if hasSel && sel.group && isDefaultGroup(sel.name) {
			delLabel = "Delete all"
			if t.libConfirmDel && !saving {
				delLabel = "Confirm delete all"
			}
		}
		canDelete := hasSel && !sel.empty
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(8)}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, hint, th.Type.Small, hintCol, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if saving {
					return layout.Dimensions{}
				}
				return env.UI.Button(gtx, &t.libDeleteClick, ui.ButtonStyle{Label: delLabel, Icon: ui.IconDelete, Variant: ui.BtnDanger, Disabled: !canDelete})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, t.btn("lib.cancel"), ui.ButtonStyle{Label: "Cancel", Variant: ui.BtnGhost})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return env.UI.Button(gtx, t.btn("lib.primary"), ui.ButtonStyle{Label: primary, Icon: primaryIcon, Variant: ui.BtnPrimary, Disabled: !hasSel && !saving})
			}),
		)
	})
}

func (t *Tool) libRow(gtx layout.Context, env tool.Env, i, sizeW, dateW int) layout.Dimensions {
	th := env.Theme
	p := th.Palette
	r := t.libRows[i]
	h := gtx.Dp(unit.Dp(34))
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, h)
	indent := gtx.Dp(unit.Dp(20)) * r.depth
	if r.empty {
		rectLayout(gtx, image.Rect(min(gtx.Dp(unit.Dp(46))+indent, w), 0, w, h), func(gtx layout.Context) layout.Dimensions {
			return ui.AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
				return env.UI.Label(gtx, "Empty folder", th.Type.Small, p.Faint, false)
			})
		})
		return layout.Dimensions{Size: rect.Size()}
	}
	c := &t.libClicks[i]
	for {
		click, ok := c.Update(gtx)
		if !ok {
			break
		}
		t.libSel = i
		t.libConfirmDel = false
		t.libFolderErr = ""
		if r.group {
			t.pendingLibToggle = r.name
			t.hasPendingLibToggle = true
		} else if click.NumClicks >= 2 {
			t.activateLibRow(gtx)
		} else if t.libMode == 1 {
			t.saveNameEd.SetText(trimJSON(r.name))
		}
	}
	selected := i == t.libSel
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		switch {
		case selected:
			ui.RRect(gtx, p.Selection, rect, gtx.Dp(6))
		case c.Hovered():
			ui.RRect(gtx, p.PanelRaised, rect, gtx.Dp(6))
		}
		padR := gtx.Dp(unit.Dp(12))
		nameR := image.Rect(min(gtx.Dp(unit.Dp(12))+indent, w-padR-sizeW-dateW), 0, w-padR-sizeW-dateW, h)
		rectLayout(gtx, nameR, func(gtx layout.Context) layout.Dimensions {
			return ui.AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !r.group {
							return layout.Dimensions{Size: image.Pt(gtx.Dp(unit.Dp(26)), 1)}
						}
						sz := gtx.Dp(unit.Dp(16))
						triangle(gtx, p.Faint, gtx.Dp(3), sz/2, gtx.Dp(unit.Dp(7)), t.libOpen[r.name])
						return layout.Dimensions{Size: image.Pt(sz+gtx.Dp(4), sz)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.group {
							return ui.IconBox(gtx, folderIcon(t.libOpen[r.name]), p.AccentText, 18)
						}
						return ui.IconBox(gtx, ui.IconFile, p.Faint, 18)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						name := libBase(r.name)
						if !r.group {
							name = trimJSON(r.name)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return env.UI.Label(gtx, name, th.Type.Body, p.Fg, false)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !r.group {
									return layout.Dimensions{}
								}
								n := fmt.Sprintf("%d files", r.count)
								if r.count == 1 {
									n = "1 file"
								}
								if r.folders == 1 {
									n = "1 folder · " + n
								} else if r.folders > 1 {
									n = fmt.Sprintf("%d folders · %s", r.folders, n)
								}
								return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, n, th.Type.Small, p.Faint, false)
								})
							}),
						)
					}),
				)
			})
		})
		if !r.group {
			rectLayout(gtx, image.Rect(w-padR-sizeW-dateW, 0, w-padR-dateW, h), func(gtx layout.Context) layout.Dimensions {
				return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, formatBytes(int(r.size)), th.Type.Small, p.Muted, false)
				})
			})
			rectLayout(gtx, image.Rect(w-padR-dateW, 0, w-padR, h), func(gtx layout.Context) layout.Dimensions {
				return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
					return env.UI.Label(gtx, friendlyTime(r.mod), th.Type.Small, p.Muted, false)
				})
			})
		}
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(r.name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Dimensions{Size: rect.Size()}
	})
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
			t.setNotice("Paste failed: clipboard is larger than "+formatBytes(pasteLimit), true)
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
		switch {
		case d.EscapedSource() != nil:
			t.notify(fmt.Sprintf("Pasted escaped JSON · unescaped automatically · %s", formatBytes(d.Size())), ui.LevelSuccess)
		case d.Err() != nil:
			t.notify("Pasted, but it is not valid JSON · see the highlighted line", ui.LevelWarning)
		default:
			t.notify(fmt.Sprintf("Pasted · %s", formatBytes(d.Size())), ui.LevelSuccess)
		}
	}
}

func readLimited(r io.Reader, limit int) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, int64(limit)))
}

// startSave opens the Library save dialog (Save as…, Cmd/Ctrl+Shift+S).
func (t *Tool) startSave(gtx layout.Context) {
	t.openSaveLibrary(gtx)
}

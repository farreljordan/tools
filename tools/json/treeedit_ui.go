package json

import (
	"bytes"
	"errors"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// Inline editing in the tree: one row at a time shows a text field in place
// of its key or value. Enter or Tab saves, Esc cancels, clicking elsewhere
// saves (or keeps the field open if the text is not acceptable yet).

const (
	fieldValue = iota
	fieldKey
)

const (
	ieNone = iota
	ieCommit
	ieCancel
)

type inlineEdit struct {
	active   bool
	start    int // Start of the row's node
	field    int
	err      string
	focusReq bool
	focused  bool
	isNew    bool // the entry was just added; Esc removes it again
	chain    bool // after the key, go on to the value
}

// treeEditBlock says why the tree cannot be edited now ("" if it can).
func (t *Tool) treeEditBlock(d *Document) string {
	switch {
	case d == nil:
		return "No document is open"
	case d.Err() != nil:
		return "Fix the JSON first (Raw), then edit in Tree"
	}
	return ""
}

func (t *Tool) parentOf(row Row) (Node, bool) {
	if row.ParentStart < 0 {
		return Node{}, false
	}
	if i := t.rowIndex(row.ParentStart); i >= 0 {
		return t.rows[i].Node, true
	}
	return Node{}, false
}

// siblingKeys lists the keys of parent's children, except the one at except.
func (t *Tool) siblingKeys(d *Document, parent Node, except int) map[string]bool {
	taken := map[string]bool{}
	if parent.Kind != Object {
		return taken
	}
	// Scan the object's bytes directly: the lazy child index is capped per
	// call and stops at blocked children, which let a duplicate key through
	// on objects with more than a few hundred keys.
	data := d.Data()
	if parent.Start < 0 || parent.Start >= len(data) || data[parent.Start] != '{' {
		return taken
	}
	i := skipWS(data, parent.Start+1)
	for i < len(data) && data[i] == '"' {
		ke := stringEnd(data, i)
		j := skipWS(data, ke)
		if j >= len(data) || data[j] != ':' {
			break
		}
		vs := skipWS(data, j+1)
		if vs >= len(data) {
			break
		}
		if vs != except {
			taken[decodeStringString(data[i:ke])] = true
		}
		i = skipWS(data, valueEnd(data, vs))
		if i >= len(data) || data[i] != ',' {
			break
		}
		i = skipWS(data, i+1)
	}
	return taken
}

var errBreaksJSON = errors.New("that edit would break the JSON")

// applyTreeEdit applies one splice, refusing anything that would not parse,
// and selects the edited node. parent (if any) is opened so the result shows.
func (t *Tool) applyTreeEdit(e spliceEdit, parent *Node, msg string) bool {
	d := t.Active()
	if d == nil {
		return false
	}
	// The edited document is streamed to its version file and checked
	// there, so edits work on documents of any size.
	err := t.replaceWith(e.writeTo(d.Data()), func(next []byte) error {
		if validate(next) != nil {
			return errBreaksJSON
		}
		return nil
	}, nil, e.remap, true)
	if errors.Is(err, errBreaksJSON) {
		t.notify("That edit would break the JSON · nothing changed", ui.LevelError)
		return false
	}
	if err != nil {
		t.notify("Edit failed: "+err.Error(), ui.LevelError)
		return false
	}
	nd := t.Active()
	if parent != nil {
		nd.SetExpanded(parent.Start, true)
	}
	t.dirty = true
	t.rebuild()
	if e.selStart >= 0 {
		if t.rowIndex(e.selStart) < 0 && parent != nil {
			p := *parent
			loadUntil(nd, p, e.selStart, 1<<20)
			t.dirty = true
			t.rebuild()
		}
		if i := t.rowIndex(e.selStart); i >= 0 {
			t.selRow = i
		}
	}
	t.selRow = min(max(t.selRow, 0), max(len(t.rows)-1, 0))
	t.scrollSelected()
	t.valueFor = -1
	t.valueDoc = nil
	if msg != "" {
		t.notify(msg, ui.LevelSuccess)
	}
	t.invalidate()
	return true
}

// beginEdit opens the inline field on the selected row.
func (t *Tool) beginEdit(field int) {
	d := t.Active()
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if why := t.treeEditBlock(d); why != "" {
		t.notify(why, ui.LevelWarning)
		return
	}
	n := row.Node
	data := d.Data()
	var text string
	switch field {
	case fieldKey:
		if n.KeyStart < 0 {
			t.notify("Array items have no key · edit the value instead", ui.LevelInfo)
			return
		}
		text = decodeStringString(data[n.KeyStart:n.KeyEnd])
	default:
		if n.Kind.container() {
			t.notify("Objects and arrays: add, rename or delete entries here, or edit the text in Raw ("+ui.Key("E")+")", ui.LevelInfo)
			return
		}
		end, ok := nodeEnd(data, n)
		if !ok || end-n.Start > valueEditLimit {
			t.notify("This value is too long to edit inline · use Raw ("+ui.Key("E")+")", ui.LevelInfo)
			return
		}
		text = string(data[n.Start:end])
	}
	t.ie = inlineEdit{active: true, start: n.Start, field: field, focusReq: true}
	t.ieEd.SetText(text)
	t.ieEd.SetCaret(t.ieEd.Len(), 0)
	if t.host != nil {
		t.host.CaptureKeyboard(true)
	}
	t.invalidate()
}

func (t *Tool) endInline(gtx layout.Context) {
	t.ie = inlineEdit{}
	gtx.Execute(key.FocusCmd{})
	if t.host != nil {
		t.host.CaptureKeyboard(false)
	}
	t.invalidate()
}

// commitInline saves the field. On bad input it keeps the field open with
// the reason and returns false.
func (t *Tool) commitInline(gtx layout.Context) bool {
	if !t.ie.active {
		return true
	}
	d := t.Active()
	i := t.rowIndex(t.ie.start)
	if d == nil || i < 0 {
		t.endInline(gtx)
		return true
	}
	row := t.rows[i]
	n := row.Node
	data := d.Data()
	text := t.ieEd.Text()
	ie := t.ie
	switch ie.field {
	case fieldKey:
		if text == decodeStringString(data[n.KeyStart:n.KeyEnd]) {
			break
		}
		parent, _ := t.parentOf(row)
		e, err := editKey(data, n, text, t.siblingKeys(d, parent, n.Start))
		if err != nil {
			t.ie.err = err.Error()
			t.ie.focusReq = true
			return false
		}
		if !t.applyTreeEdit(e, nil, "Renamed key to "+ui.Ellipsis(text, 30)) {
			return false
		}
		n.Start = e.selStart
	default:
		lit, _, err := parseValueInput(text)
		if err != nil {
			t.ie.err = err.Error()
			t.ie.focusReq = true
			return false
		}
		end, _ := nodeEnd(data, n)
		if bytes.Equal(lit, data[n.Start:end]) {
			break
		}
		e, err := editValue(data, n, lit)
		if err != nil {
			t.ie.err = err.Error()
			return false
		}
		label := t.rowKey(d, row)
		if label == "" {
			label = "value"
		}
		if !t.applyTreeEdit(e, nil, "Updated "+label) {
			return false
		}
	}
	t.endInline(gtx)
	if ie.chain {
		if j := t.rowIndex(n.Start); j >= 0 {
			t.selRow = j
			t.beginEdit(fieldValue)
		}
	}
	return true
}

// cancelInline drops the field; a just-added entry is removed again.
func (t *Tool) cancelInline(gtx layout.Context) {
	isNew := t.ie.isNew
	t.endInline(gtx)
	if isNew {
		t.undoTransform(gtx)
		t.notify("Add cancelled", ui.LevelInfo)
	}
}

// addEntry adds a new entry below the selected row, or inside it (as the last
// entry) when inside is set or the row is the root.
func (t *Tool) addEntry(inside bool) {
	d := t.Active()
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if why := t.treeEditBlock(d); why != "" {
		t.notify(why, ui.LevelWarning)
		return
	}
	data := d.Data()
	n := row.Node
	parent, hasParent := t.parentOf(row)
	if inside || !hasParent {
		if !n.Kind.container() {
			t.notify("Only objects and arrays can hold entries · use Add below", ui.LevelInfo)
			return
		}
		parent = n
	}
	key := ""
	if parent.Kind == Object {
		key = uniqueKey("newKey", t.siblingKeys(d, parent, -1))
	}
	item, off := entry(parent.Kind, key, keySep(data, n), []byte("null"))
	var e spliceEdit
	var err error
	if parent.Start == n.Start {
		e, err = appendInto(data, n, item, off)
	} else {
		e, err = insertAfter(data, n, item, off)
	}
	if err != nil {
		t.notify("Add failed: "+err.Error(), ui.LevelError)
		return
	}
	if !t.applyTreeEdit(e, &parent, "") {
		return
	}
	if parent.Kind == Object {
		t.beginEdit(fieldKey)
		t.ie.chain = true
	} else {
		t.beginEdit(fieldValue)
	}
	t.ie.isNew = true
}

// duplicateEntry copies the selected entry right below itself; in objects
// the copy gets a free key (name2, name3…).
func (t *Tool) duplicateEntry() {
	d := t.Active()
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if why := t.treeEditBlock(d); why != "" {
		t.notify(why, ui.LevelWarning)
		return
	}
	parent, ok := t.parentOf(row)
	if !ok {
		t.notify("The root has no siblings · use Add inside", ui.LevelInfo)
		return
	}
	data := d.Data()
	n := row.Node
	end, ok := nodeEnd(data, n)
	if !ok || end-n.Start > clipboardLimit {
		t.notify("This entry is over "+formatBytes(clipboardLimit)+" · too large to duplicate in one step", ui.LevelInfo)
		return
	}
	key := ""
	if parent.Kind == Object {
		if n.KeyStart < 0 || n.KeyEnd > len(data) || n.KeyEnd <= n.KeyStart {
			// Rows reached by a search jump past a large sibling list
			// carry no key offsets.
			t.notify("Can't duplicate this entry here · collapse and reopen its parent, or use Raw", ui.LevelInfo)
			return
		}
		key = uniqueKey(decodeStringString(data[n.KeyStart:n.KeyEnd]), t.siblingKeys(d, parent, -1))
	}
	item, off := entry(parent.Kind, key, keySep(data, n), data[n.Start:end])
	e, err := insertAfter(data, n, item, off)
	if err != nil {
		t.notify("Duplicate failed: "+err.Error(), ui.LevelError)
		return
	}
	msg := "Duplicated"
	if key != "" {
		msg += " as " + ui.Ellipsis(key, 30)
	}
	t.applyTreeEdit(e, &parent, msg)
}

// deleteSelectedEntry removes the selected entry (Undo brings it back).
func (t *Tool) deleteSelectedEntry() {
	d := t.Active()
	row, ok := t.selectedRow()
	if !ok || row.Kind != rowNode {
		return
	}
	if why := t.treeEditBlock(d); why != "" {
		t.notify(why, ui.LevelWarning)
		return
	}
	parent, ok := t.parentOf(row)
	if !ok {
		t.notify("The root can't be deleted · edit its entries instead", ui.LevelInfo)
		return
	}
	label := t.rowKey(d, row)
	if label == "" {
		label = "item"
	}
	idx := t.selRow
	e, err := deleteEntry(d.Data(), parent, row.Node)
	if err != nil {
		t.notify("Delete failed: "+err.Error(), ui.LevelError)
		return
	}
	e.selStart = -1
	if t.applyTreeEdit(e, nil, "Deleted "+label+" · "+ui.Key("Z")+" to undo") {
		t.selRow = min(idx, len(t.rows)-1)
		if t.selRow > 0 && t.rows[t.selRow].Kind != rowNode {
			t.selRow--
		}
	}
}

// inlineKeys handles Esc/Tab while the inline field has focus. It returns
// true when it owns the keyboard this frame.
func (t *Tool) inlineKeys(gtx layout.Context) bool {
	if !t.ie.active || !gtx.Focused(&t.ieEd) {
		return false
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &t.ieEd, Name: key.NameEscape},
			key.Filter{Focus: &t.ieEd, Name: key.NameTab},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			t.cancelInline(gtx)
		} else {
			t.commitInline(gtx)
		}
		return true
	}
	return true
}

// inlineField draws the editor for the row being edited, from x to maxX.
func (t *Tool) inlineField(gtx layout.Context, env tool.Env, x, maxX, h int) {
	th := env.Theme
	p := th.Palette
	for {
		ev, ok := t.ieEd.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			t.iePending = ieCommit
		case widget.ChangeEvent:
			t.ie.err = ""
			t.hlQuery = ""
		}
	}
	if t.ie.focusReq {
		gtx.Execute(key.FocusCmd{Tag: &t.ieEd})
		t.ie.focusReq = false
		t.ie.focused = false
	} else if gtx.Focused(&t.ieEd) {
		t.ie.focused = true
	} else if t.ie.focused && t.iePending == ieNone {
		// Clicked away: save (bad input keeps the field open).
		t.iePending = ieCommit
	}
	hint := t.ie.err
	hintCol := p.Error
	if hint == "" {
		hintCol = p.Faint
		if t.ie.field == fieldKey {
			hint = "key"
		} else if _, kind, err := parseValueInput(t.ieEd.Text()); err == nil {
			hint = "→ " + kind
		}
	}
	maxX = max(maxX, x+gtx.Dp(120))
	box := image.Rect(x-gtx.Dp(4), gtx.Dp(2), maxX, h-gtx.Dp(2))
	border := p.AccentText
	if t.ie.err != "" {
		border = p.Error
	}
	ui.Box(gtx, box, gtx.Dp(4), p.Bg, border)
	hw := env.UI.Measure(gtx, hint, th.Type.Micro, false).X
	if hw > box.Dx()/2 {
		hw = box.Dx() / 2
	}
	edRect := image.Rect(x, box.Min.Y, box.Max.X-hw-gtx.Dp(14), box.Max.Y)
	rectLayout(gtx, edRect, func(gtx layout.Context) layout.Dimensions {
		return ui.AlignV(gtx, false, func(gtx layout.Context) layout.Dimensions {
			ed := materialEditor(env, &t.ieEd, "")
			ed.TextSize = th.Type.Code
			ed.Font = ui.Face(true)
			return ed.Layout(gtx)
		})
	})
	hintRect := image.Rect(box.Max.X-hw-gtx.Dp(8), box.Min.Y, box.Max.X-gtx.Dp(6), box.Max.Y)
	rectLayout(gtx, hintRect, func(gtx layout.Context) layout.Dimensions {
		return ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
			return env.UI.LabelMax(gtx, hint, th.Type.Micro, hintCol, false, 1)
		})
	})
}

// applyInlinePending runs a save/cancel requested while the list was being
// laid out (rows must not change mid-layout).
func (t *Tool) applyInlinePending(gtx layout.Context) {
	switch t.iePending {
	case ieCommit:
		t.iePending = ieNone
		t.commitInline(gtx)
	case ieCancel:
		t.iePending = ieNone
		t.cancelInline(gtx)
	}
}

// structureItems are the add/duplicate/delete actions for a row, shared by
// the right-click menu and the Inspect panel.
func (t *Tool) structureItems(row Row) []menuAction {
	n := row.Node
	_, hasParent := t.parentOf(row)
	var items []menuAction
	if !n.Kind.container() {
		items = append(items, menuAction{label: "Edit value", icon: ui.IconEdit, hint: "Enter", run: func(gtx layout.Context) { t.beginEdit(fieldValue) }})
	}
	if n.KeyStart >= 0 {
		items = append(items, menuAction{label: "Rename key", icon: ui.IconRename, hint: "F2", run: func(gtx layout.Context) { t.beginEdit(fieldKey) }})
	}
	if hasParent {
		label := "Add item below"
		if p, _ := t.parentOf(row); p.Kind == Object {
			label = "Add key below"
		}
		items = append(items, menuAction{label: label, icon: ui.IconAdd, hint: "N", run: func(gtx layout.Context) { t.addEntry(false) }})
	}
	if n.Kind.container() {
		label := "Add item inside"
		if n.Kind == Object {
			label = "Add key inside"
		}
		items = append(items, menuAction{label: label, icon: ui.IconInside, hint: "Shift+N", run: func(gtx layout.Context) { t.addEntry(true) }})
	}
	if hasParent {
		items = append(items,
			menuAction{label: "Duplicate", icon: ui.IconDuplicate, hint: "D", run: func(gtx layout.Context) { t.duplicateEntry() }},
			menuAction{label: "Delete", icon: ui.IconDelete, danger: true, hint: "Del", run: func(gtx layout.Context) { t.deleteSelectedEntry() }},
		)
	}
	return items
}

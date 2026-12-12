package json

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
)

type rowKind uint8

const (
	rowNode rowKind = iota
	rowMore
	rowClose
)

type Row struct {
	Node        Node
	ParentStart int
	Depth       int
	Kind        rowKind
	Expanded    bool
	Key         string
	Index       int
	IsIndex     bool
	Hidden      bool
	Focused     bool
}

// Tool is the JSON module: documents, lazy tree state, search provider and
// view. Nothing here is referenced by the shell.
type Tool struct {
	mu     sync.RWMutex
	docs   []*Document
	active int
	nextID uint64

	// UI state. Only touched from the UI goroutine.
	rows          []Row
	rowClicks     []widget.Clickable
	dirty         bool
	selRow        int
	pendingClose  int
	list          layout.List
	tabs          []widget.Clickable
	tabClose      []widget.Clickable
	openClick     widget.Clickable
	homeOpen      widget.Clickable
	unescapeClick widget.Clickable
	sourceClick   widget.Clickable
	copyClick     widget.Clickable
	saveClick     widget.Clickable
	libraryClick  widget.Clickable
	pasteClick    widget.Clickable
	revealClick   widget.Clickable
	searchClick   widget.Clickable
	findClick     widget.Clickable
	editClick     widget.Clickable
	treeClick     widget.Clickable
	rawClick      widget.Clickable
	escapedClick  widget.Clickable
	fabCopy       widget.Clickable
	fabFold       widget.Clickable
	fabFormat     widget.Clickable
	fabEdit       widget.Clickable
	fabEscaped    widget.Clickable
	undoClick     widget.Clickable
	redoClick     widget.Clickable
	doneClick     widget.Clickable
	discardClick  widget.Clickable
	menuClick     widget.Clickable

	menuOpen   bool
	menuSel    int
	menuClicks []widget.Clickable
	menuScrim  widget.Clickable

	newMenuOpen   bool
	newMenuSel    int
	newMenuClicks []widget.Clickable
	newMenuScrim  widget.Clickable
	newMenuAnchor image.Point

	renameBar    bool
	renameEditor widget.Editor
	renameFocus  bool
	renameErr    string

	deleteConfirm bool

	editOriginal string

	pasteTag struct{}

	saveBar    bool
	saveFolder widget.Editor
	saveFocus  bool
	saveErr    string

	libraryOpen    bool
	libMode        int
	libGroups      []libGroup
	libOpen        map[string]bool
	libSel         int
	libClicks      []widget.Clickable
	libRows        []libRow
	libList        layout.List
	libScrim       widget.Clickable
	libNewFolder   bool
	libFolderEd    widget.Editor
	libFolderFocus bool
	libFolderErr   string
	libConfirmDel  bool
	libNewClick    widget.Clickable
	libDeleteClick widget.Clickable
	copyErr        bool

	rawView         bool
	rawEscaped      bool
	escapedSrc      bool
	rawDocID        uint64
	defaultRaw      bool
	defaultEditable bool

	editing    bool
	editEditor widget.Editor
	editErr    error
	editDirty  bool
	undoStack  []string
	redoStack  []string
	lastSnap   string
	lastSnapAt time.Time

	pendingToggle    Node
	hasPendingToggle bool
	pendingMore      Node
	hasPendingMore   bool

	findOpen   bool
	findEditor widget.Editor
	findFocus  bool
	findQuery  string
	findMu     sync.Mutex
	findHits   []tool.Hit
	findSeq    int
	findCancel context.CancelFunc
	findSel    int
	findDone   bool
	findRender map[int]bool
	findPrev   widget.Clickable
	findNext   widget.Clickable
	findClose  widget.Clickable

	unescaped bool
	openBar   bool
	pathEd    widget.Editor
	pathFocus bool
	openErr   string
	copyNote  string
	copyAt    time.Time

	rightOpen    bool
	rightTab     int
	rightTabs    [3]widget.Clickable
	rightList    layout.List
	panelClicks  []widget.Clickable
	rightClose   widget.Clickable
	panelOpen    widget.Clickable
	defTreeClick widget.Clickable
	defRawClick  widget.Clickable
	defReadClick widget.Clickable
	defEditClick widget.Clickable

	detailW     int
	detailDrag  bool
	detailDragX int
	detailDragW int
	detailTag   struct{}

	host tool.Host
}

func New(initial ...string) *Tool {
	t := &Tool{unescaped: true, dirty: true, pendingClose: -1, libOpen: map[string]bool{}, detailW: 270, rightOpen: true, nextID: 1}
	t.list.Axis = layout.Vertical
	t.pathEd.SingleLine = true
	t.pathEd.Submit = true
	t.saveFolder.SingleLine = true
	t.saveFolder.Submit = true
	t.saveFolder.SetText("Root")
	t.libList.Axis = layout.Vertical
	t.rightList.Axis = layout.Vertical
	t.editEditor.SingleLine = false
	t.editEditor.InputHint = key.HintText
	t.findEditor.SingleLine = true
	t.findEditor.Submit = true
	t.findEditor.InputHint = key.HintText
	if p, err := prefs.Load(); err == nil {
		if p.DetailWidth >= 180 {
			t.detailW = p.DetailWidth
		}
		t.defaultRaw = p.JSONView == "raw"
		t.defaultEditable = p.JSONEditable
	}
	t.renameEditor.SingleLine = true
	t.renameEditor.Submit = true
	t.libFolderEd.SingleLine = true
	t.libFolderEd.Submit = true
	for _, p := range initial {
		if p == "" {
			continue
		}
		if err := t.OpenFile(p); err != nil {
			slog.Warn("json: open failed", "path", p, "err", err)
		}
	}
	return t
}

func (t *Tool) ID() string   { return "json" }
func (t *Tool) Name() string { return "JSON" }
func (t *Tool) Hint() string { return "Memory-mapped JSON: fold, unescape, search all open files" }
func (t *Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "{}"}
}

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return t.layout(gtx, env)
	}
}

// OpenFile maps a JSON document and adds a tab. It is safe to call before the
// first frame (command-line arguments) and from the UI path field.
func (t *Tool) OpenFile(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("empty path")
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	t.mu.Lock()
	id := t.nextID
	t.nextID++
	d, err := openDocument(id, path)
	if err != nil {
		t.mu.Unlock()
		return err
	}
	t.docs = append(t.docs, d)
	t.active = len(t.docs) - 1
	t.mu.Unlock()
	t.dirty = true
	t.selRow = 0
	t.applyDefaultView(d)
	slog.Info("json: opened", "path", path, "bytes", d.Size(), "mmap", true)
	t.invalidate()
	return nil
}

func (t *Tool) addDocument(d *Document) {
	t.mu.Lock()
	t.docs = append(t.docs, d)
	t.active = len(t.docs) - 1
	t.mu.Unlock()
	t.dirty = true
	t.selRow = 0
	t.copyNote = ""
	t.applyDefaultView(d)
	t.invalidate()
}

func (t *Tool) invalidate() {
	if t.host != nil {
		t.host.Invalidate()
	}
}

func (t *Tool) DocCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.docs)
}

func (t *Tool) Active() *Document {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.active < 0 || t.active >= len(t.docs) {
		return nil
	}
	return t.docs[t.active]
}

func (t *Tool) docByID(id uint64) (*Document, int, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for i, d := range t.docs {
		if d.ID == id {
			return d, i, true
		}
	}
	return nil, -1, false
}

func (t *Tool) closeDoc(i int) {
	t.mu.Lock()
	if i < 0 || i >= len(t.docs) {
		t.mu.Unlock()
		return
	}
	d := t.docs[i]
	t.docs = append(t.docs[:i], t.docs[i+1:]...)
	if len(t.docs) == 0 {
		t.active = 0
	} else if i < t.active {
		t.active--
	} else if t.active >= len(t.docs) {
		t.active = len(t.docs) - 1
	}
	t.mu.Unlock()
	d.Close()
	t.dirty = true
	t.selRow = 0
	t.invalidate()
}

func (t *Tool) retainDocs() []*Document {
	t.mu.RLock()
	snapshot := append([]*Document(nil), t.docs...)
	t.mu.RUnlock()
	out := snapshot[:0]
	for _, d := range snapshot {
		if d.retain() {
			out = append(out, d)
		}
	}
	return out
}

func (t *Tool) releaseDocs(docs []*Document) {
	for _, d := range docs {
		d.release()
	}
}

// jump reveals a search hit: switch tab, expand every ancestor, select the
// node and scroll it into view. It uses offsets from the hit, never re-running
// the search.
func (t *Tool) jump(docID uint64, segs []PathSeg, start int) {
	d, idx, ok := t.docByID(docID)
	if !ok {
		return
	}
	t.mu.Lock()
	t.active = idx
	t.mu.Unlock()
	t.rawView = false
	t.editing = false

	d.ClearFocus()
	parent := d.Root()
	d.SetExpanded(parent.Start, true)
	for i := 1; i < len(segs); i++ {
		seg := segs[i]
		child := Node{Start: seg.Start, Kind: seg.Kind, Depth: parent.Depth + 1, Index: seg.Index, KeyStart: -1, KeyEnd: -1}
		if !seg.Kind.container() {
			if kind, end, err := valueHeaderFast(d.Data(), seg.Start); err == nil {
				child.Kind, child.End = kind, end
			}
		}
		key := seg.Key
		if seg.IsIndex {
			key = fmt.Sprintf("[%d]", seg.Index)
		}
		d.SetFocus(parent.Start, child, key)
		d.SetExpanded(parent.Start, true)
		parent = child
	}
	if parent.Kind.container() {
		d.SetExpanded(parent.Start, true)
		_, _, _ = d.EnsureChildren(parent, indexChunk)
	}
	t.dirty = true
	t.rebuild()
	t.selRow = t.rowIndex(start)
	t.scrollSelected()
	t.invalidate()
}

// toggle expands or collapses a container. Indexing one chunk of children is
// what makes this stay under a millisecond for normal JSON.
func (t *Tool) toggle(n Node) {
	d := t.Active()
	if d == nil || !n.Kind.container() {
		return
	}
	d.ClearFocus()
	on := !d.Expanded(n.Start)
	d.SetExpanded(n.Start, on)
	if on {
		_, _, _ = d.EnsureChildren(n, indexChunk)
	}
	t.dirty = true
	t.rebuild()
	t.selRow = t.rowIndex(n.Start)
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) setExpanded(n Node, on bool) {
	d := t.Active()
	if d == nil || !n.Kind.container() {
		return
	}
	d.SetExpanded(n.Start, on)
	if on {
		_, _, _ = d.EnsureChildren(n, indexChunk)
	}
	t.dirty = true
	t.rebuild()
}

func (t *Tool) loadMore(parent Node) {
	d := t.Active()
	if d == nil {
		return
	}
	kids, _ := d.Children(parent)
	_, _, _ = d.EnsureChildren(parent, len(kids)+indexChunk)
	t.dirty = true
	t.rebuild()
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) rebuild() {
	if !t.dirty {
		return
	}
	t.dirty = false
	t.rows = t.rows[:0]
	d := t.Active()
	if d == nil {
		t.selRow = 0
		return
	}
	t.flatten(d, d.Root(), -1, 0)
	if t.selRow >= len(t.rows) {
		t.selRow = len(t.rows) - 1
	}
	if t.selRow < 0 {
		t.selRow = 0
	}
}

func (t *Tool) flatten(d *Document, n Node, parentStart, depth int) {
	if depth > 4096 {
		return
	}
	expanded := n.Kind.container() && d.Expanded(n.Start)
	if n.Kind.container() {
		// A shallow index gives collapsed rows a real child count without
		// parsing the subtree. Capped by indexChunk.
		kids, complete := d.Children(n)
		if len(kids) == 0 && !complete {
			_, _, _ = d.EnsureChildren(n, indexChunk)
		}
	}
	t.rows = append(t.rows, Row{Node: n, ParentStart: parentStart, Depth: n.Depth, Kind: rowNode, Expanded: expanded})
	if !expanded {
		return
	}
	if focus, ok := d.FocusOf(n.Start); ok {
		if focus.Index > 0 {
			t.rows = append(t.rows, Row{Node: n, ParentStart: n.Start, Depth: n.Depth + 1, Kind: rowMore, Hidden: true})
		}
		t.flattenFocus(d, focus, n.Start, depth+1)
		t.rows = append(t.rows, Row{Node: n, ParentStart: n.Start, Depth: n.Depth + 1, Kind: rowMore, Hidden: true})
		t.rows = append(t.rows, Row{Node: n, ParentStart: parentStart, Depth: n.Depth, Kind: rowClose})
		return
	}
	kids, complete := d.Children(n)
	if len(kids) == 0 && !complete {
		kids, complete, _ = d.EnsureChildren(n, indexChunk)
	}
	for _, c := range kids {
		t.flatten(d, c, n.Start, depth+1)
	}
	if !complete && !d.Blocked(n) {
		t.rows = append(t.rows, Row{Node: n, ParentStart: n.Start, Depth: n.Depth + 1, Kind: rowMore})
	}
	t.rows = append(t.rows, Row{Node: n, ParentStart: parentStart, Depth: n.Depth, Kind: rowClose})
}

func (t *Tool) flattenFocus(d *Document, n Node, parentStart, depth int) {
	expanded := n.Kind.container() && d.Expanded(n.Start)
	row := Row{
		Node: n, ParentStart: parentStart, Depth: n.Depth, Kind: rowNode,
		Expanded: expanded, Key: d.FocusKey(n.Start), Index: n.Index,
		IsIndex: n.KeyStart < 0, Focused: true,
	}
	t.rows = append(t.rows, row)
	if !expanded {
		return
	}
	if focus, ok := d.FocusOf(n.Start); ok {
		t.flattenFocus(d, focus, n.Start, depth+1)
		return
	}
	kids, complete := d.Children(n)
	if len(kids) == 0 && !complete {
		kids, complete, _ = d.EnsureChildren(n, indexChunk)
	}
	for _, c := range kids {
		t.flatten(d, c, n.Start, depth+1)
	}
	if !complete && !d.Blocked(n) {
		t.rows = append(t.rows, Row{Node: n, ParentStart: n.Start, Depth: n.Depth + 1, Kind: rowMore})
	}
	t.rows = append(t.rows, Row{Node: n, ParentStart: parentStart, Depth: n.Depth, Kind: rowClose})
}

func (t *Tool) rowIndex(start int) int {
	for i := range t.rows {
		if t.rows[i].Kind == rowNode && t.rows[i].Node.Start == start {
			return i
		}
	}
	return -1
}

func (t *Tool) scrollSelected() {
	if t.selRow >= 0 && t.selRow < len(t.rows) {
		t.list.ScrollTo(t.selRow)
	}
}

func (t *Tool) selectedRow() (Row, bool) {
	if t.selRow < 0 || t.selRow >= len(t.rows) {
		return Row{}, false
	}
	return t.rows[t.selRow], true
}

// selectedPath walks parent links in the flattened rows.
func (t *Tool) selectedPath(d *Document) []PathSeg {
	r, ok := t.selectedRow()
	if !ok {
		return nil
	}
	var chain []Row
	for {
		chain = append(chain, r)
		if r.ParentStart < 0 || r.ParentStart == r.Node.Start {
			break
		}
		var parent Row
		found := false
		for _, cand := range t.rows {
			if cand.Kind == rowNode && cand.Node.Start == r.ParentStart {
				parent = cand
				found = true
				break
			}
		}
		if !found {
			break
		}
		r = parent
	}
	// chain is selected→root. Build root→selected.
	segs := make([]PathSeg, 0, len(chain))
	for i := len(chain) - 1; i >= 0; i-- {
		row := chain[i]
		seg := PathSeg{Start: row.Node.Start, Kind: row.Node.Kind}
		if i < len(chain)-1 {
			parent := chain[i+1].Node
			if parent.Kind == Array {
				seg.Index = row.Node.Index
				seg.IsIndex = true
			} else if row.Key != "" {
				seg.Key = strings.TrimPrefix(strings.TrimSuffix(row.Key, "]"), "[")
			} else if row.Node.KeyStart >= 0 {
				seg.Key = decodeStringString(d.Data()[row.Node.KeyStart:row.Node.KeyEnd])
			}
		}
		segs = append(segs, seg)
	}
	return segs
}

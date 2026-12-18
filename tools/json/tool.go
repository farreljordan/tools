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
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/diffview"
	"github.com/farreljordan/tools/internal/filepick"
	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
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
	rows         []Row
	rowClicks    []widget.Clickable
	dirty        bool
	selRow       int
	pendingClose int
	list         widget.List
	tabs         []widget.Clickable
	tabClose     []widget.Clickable
	openClick    widget.Clickable
	copyClick    widget.Clickable
	saveClick    widget.Clickable
	findClick    widget.Clickable
	editClick    widget.Clickable
	treeClick    widget.Clickable
	rawClick     widget.Clickable
	escapedClick widget.Clickable
	menuClick    widget.Clickable

	menuOpen   bool
	menuSel    int
	menuClicks []widget.Clickable
	menuScrim  ui.Scrim
	menuList   widget.List

	renameBar    bool
	renameEditor widget.Editor
	renameFocus  bool
	renameErr    string

	deleteConfirm bool

	editOriginal string

	pasteTag struct{}

	saveErr string

	libraryOpen         bool
	libMode             int
	libGroups           []libGroup
	libOpen             map[string]bool
	libSel              int
	libClicks           []widget.Clickable
	libRows             []libRow
	libList             widget.List
	libScrim            ui.Scrim
	libNewFolder        bool
	libFolderEd         widget.Editor
	libFolderFocus      bool
	libFolderErr        string
	libConfirmDel       bool
	libConfirmTarget    string // Library path a "replace?" confirmation is for
	libNewClick         widget.Clickable
	libDeleteClick      widget.Clickable
	pendingLibToggle    string
	hasPendingLibToggle bool

	rawView     bool
	diffView    bool
	diffEscaped bool
	diffList    widget.List
	diffPanel   diffview.View
	// The diff cache is keyed by the current base/current bytes and the
	// JSON/escaped toggle so dragging a splitter never re-runs the O(n*m)
	// diff on every frame.
	diffCache       diffCache
	rawEscaped      bool
	escapedSrc      bool
	rawDocID        uint64
	defaultRaw      bool
	defaultEditable bool

	editing   bool
	rawArea   ui.CodeArea // Raw text: editor + scrollbar + line numbers
	editErr   error
	editDirty bool
	undoStack []string
	// Raw scrollbar state.
	matchSel   [2]int // rune range of the last search selection in Raw
	ptrTag     int
	ptrPos     image.Point // last pointer position in tool coordinates
	ctxPress   bool        // a right-click happened this frame
	rawCtxTag  int
	ctxItems   []menuAction // right-click menu items; nil for the toolbar menu
	ctxAt      image.Point
	rawFocus   bool // focus Raw next frame so a search selection shows
	lineNums   bool // show line numbers (Raw lines, Tree rows)
	gutter     int  // tree gutter width this frame, px
	redoStack  []string
	lastSnap   string
	lastSnapAt time.Time

	pendingToggle    Node
	hasPendingToggle bool
	pendingMore      Node
	hasPendingMore   bool

	findOpen      bool
	findEditor    widget.Editor
	findFocus     bool
	findQuery     string
	findMu        sync.Mutex
	findHits      []tool.Hit
	findTextCount int
	findCur       int // 1-based position of the match on screen; 0 before the first jump // matches in the Raw text
	findSeq       int
	findCancel    context.CancelFunc
	findSel       int
	findDone      bool
	treeQuery     string // query highlighted in Tree this frame
	hlQuery       string // lower-case query of the last search jump, highlighted in Tree
	// findTabs keeps each tab's find bar (open, query) so switching tabs
	// shows that tab's own search; findTabID is the tab the bar shows now.
	findTabs  map[uint64]findTab
	findTabID uint64
	findPrev  widget.Clickable
	findNext  widget.Clickable
	findClose widget.Clickable

	unescaped  bool
	openBar    bool
	pathEd     widget.Editor
	pathFocus  bool
	openErr    string
	openPick   <-chan filepick.Result
	openBrowse widget.Clickable
	openClose  widget.Clickable

	rightOpen    bool
	rightTab     int
	rightTabs    [4]widget.Clickable
	rightList    widget.List
	rightClose   widget.Clickable
	defTreeClick widget.Clickable
	defRawClick  widget.Clickable
	defReadClick widget.Clickable
	defEditClick widget.Clickable

	detailW     int
	detailSplit ui.Splitter

	// Inline value editing in the Inspect panel (Tree mode).
	valueEd   widget.Editor
	ie        inlineEdit // inline key/value field in the tree
	ieEd      widget.Editor
	iePending int
	valueErr  string
	valueFor  int // node start the editor was loaded for; -1 = none
	valueDoc  *Document
	// rw is the Replace tab's form (replace text/values, redact).
	rw           rewriteState
	measureCache map[string]int

	// startOpen shows the paste-first New tab page even when documents are
	// open; it is the page behind the tab strip's + button.
	startOpen   bool
	startRecent []widget.Clickable
	recent      []libFile
	recentAt    time.Time

	// Library save dialog: file name next to the folder list.
	saveNameEd    widget.Editor
	saveNameFocus bool

	// clicks holds the many simple buttons by id so new controls do not each
	// need a struct field.
	clicks map[string]*widget.Clickable

	errLabel    string
	errLabelFor error

	// retired documents were replaced this frame and are closed next frame.
	retired []*Document

	host tool.Host
}

// btn returns the persistent Clickable for a button id.
func (t *Tool) btn(id string) *widget.Clickable {
	if t.clicks == nil {
		t.clicks = map[string]*widget.Clickable{}
	}
	c := t.clicks[id]
	if c == nil {
		c = new(widget.Clickable)
		t.clicks[id] = c
	}
	return c
}

func New(initial ...string) *Tool {
	t := &Tool{unescaped: true, dirty: true, pendingClose: -1, libOpen: map[string]bool{}, detailW: 270, rightOpen: true, nextID: 1, measureCache: map[string]int{}}
	t.detailSplit.Label = "Resize panel"
	t.detailSplit.Min = 200
	t.detailSplit.Max = 720
	t.list.Axis = layout.Vertical
	t.pathEd.SingleLine = true
	t.pathEd.Submit = true
	t.libList.Axis = layout.Vertical
	t.rightList.Axis = layout.Vertical
	t.diffList.Axis = layout.Vertical
	t.menuList.Axis = layout.Vertical
	t.rawArea.Editor.SingleLine = false
	t.rawArea.Editor.WrapPolicy = text.WrapGraphemes
	// Search keeps focus in the find field; the match must still show.
	t.rawArea.Editor.PaintSelectionWhenUnfocused = true
	t.rawArea.OnChange = t.rawEdited
	t.rawArea.Editor.InputHint = key.HintText
	t.findEditor.SingleLine = true
	t.findEditor.Submit = true
	t.findEditor.InputHint = key.HintText
	t.lineNums = true
	if p, err := prefs.Load(); err == nil {
		if p.DetailWidth >= 180 {
			t.detailW = p.DetailWidth
		}
		t.defaultRaw = p.JSONView == "raw"
		t.defaultEditable = p.JSONEditable
		t.lineNums = !p.JSONHideLineNumbers
	}
	t.valueFor = -1
	t.ieEd.SingleLine = true
	t.ieEd.Submit = true
	t.valueEd.SingleLine = true
	t.valueEd.Submit = true
	t.saveNameEd.SingleLine = true
	t.saveNameEd.Submit = true
	t.renameEditor.SingleLine = true
	t.renameEditor.Submit = true
	t.libFolderEd.SingleLine = true
	t.libFolderEd.Submit = true
	t.rw.init()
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
	d.diskPath = path
	t.docs = append(t.docs, d)
	t.active = len(t.docs) - 1
	t.mu.Unlock()
	t.startOpen = false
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
	t.startOpen = false
	t.dirty = true
	t.selRow = 0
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
	delete(t.findTabs, d.ID)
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

// Close releases every mapped document. The shell calls it when the window
// closes, and tests call it before removing their temporary directory: a
// memory-mapped file cannot be deleted on Windows until it is unmapped.
// It is idempotent.
func (t *Tool) Close() {
	t.cancelFind()
	t.mu.Lock()
	docs := t.docs
	t.docs = nil
	t.active = 0
	t.mu.Unlock()
	for _, d := range docs {
		d.Close()
	}
	t.closeRetired()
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

// jumpText opens Raw on a document and selects n bytes at byte offset off.
// It is how search results in documents that are not valid JSON are shown.
func (t *Tool) jumpText(docID uint64, off, n int) {
	d, idx, ok := t.docByID(docID)
	if !ok {
		return
	}
	t.mu.Lock()
	t.active = idx
	t.mu.Unlock()
	t.startOpen = false
	if d.Size() > 32<<20 {
		t.notify("Match is in a file too large for Raw view", ui.LevelWarning)
		return
	}
	if !t.rawView || t.rawDocID != d.ID || t.rawEscaped {
		t.rawView = true
		t.rawEscaped = false
		t.editing = false
		t.loadRawBuffer(d)
	}
	text := t.rawArea.Editor.Text()
	if data := d.Data(); t.editDirty && off+n <= len(data) {
		// The buffer has edits the search did not see: find the nearest
		// match in the live text instead.
		q := strings.ToLower(string(data[off : off+n]))
		if i := strings.Index(strings.ToLower(text), q); i >= 0 {
			off = i
		}
	}
	off = min(off, len(text))
	end := min(off+n, len(text))
	s := utf8.RuneCountInString(text[:off])
	e := s + utf8.RuneCountInString(text[off:end])
	t.rawArea.Editor.SetCaret(e, s)
	t.matchSel = [2]int{s, e}
	t.rawFocus = true
	t.invalidate()
}

// loadUntil indexes parent's children until one starts at start. It gives up
// after limit children so search jumps stay fast on huge containers.
func loadUntil(d *Document, parent Node, start, limit int) bool {
	want := indexChunk
	for {
		kids, complete, err := d.EnsureChildren(parent, want)
		for i := len(kids) - 1; i >= 0; i-- {
			if kids[i].Start == start {
				return true
			}
			if kids[i].Start < start {
				break
			}
		}
		if err == nil && !complete && d.Blocked(parent) && len(kids) < limit &&
			len(kids) > 0 && kids[len(kids)-1].Start < start {
			// The target sits after a child too large to measure while
			// indexing: measure it now rather than hiding the siblings.
			if d.ResolveBlocked(parent) != nil {
				return false
			}
			continue
		}
		if err != nil || complete || len(kids) >= limit || len(kids) < want {
			return false
		}
		want = len(kids) + indexChunk*20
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
	if len(segs) > 0 {
		t.hlQuery = segs[len(segs)-1].Query
	}
	// From Raw, stay in Raw and select just the matched text there.
	if t.rawView && !d.escapedView && d.Size() <= 32<<20 && len(segs) > 0 {
		last := segs[len(segs)-1]
		if last.MatchLen > 0 {
			t.jumpText(docID, last.MatchOff, last.MatchLen)
			return
		}
		end := start + 1
		if _, e, err := valueHeaderFast(d.Data(), last.Start); err == nil && !last.Kind.container() {
			end = e
		}
		t.jumpText(docID, start, end-start)
		return
	}
	if t.rawView && !t.commitRaw() {
		return
	}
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
		d.SetExpanded(parent.Start, true)
		// Open the path and keep siblings visible. Only when the match sits
		// beyond what is cheap to index (huge arrays/objects) does the tree
		// fall back to focus mode, which shows the match and hides siblings.
		if !loadUntil(d, parent, child.Start, 5000) {
			d.SetFocus(parent.Start, child, key)
		}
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

// expandAll opens every container breadth-first, indexing the first chunk of
// each, until a node or time budget is spent so huge files stay responsive.
// It returns how many containers were opened and whether all of them were.
func (t *Tool) expandAll() (int, bool) {
	d := t.Active()
	if d == nil {
		return 0, true
	}
	// Budget: rows shown (not bytes), so a wide flat object expands fully
	// while a 2GB array still opens instantly with its "load more" row.
	const maxRows = 50000
	const perContainer = 5000
	deadline := time.Now().Add(150 * time.Millisecond)
	d.ClearFocus()
	queue := []Node{d.Root()}
	opened, rows, complete := 0, 0, true
	for len(queue) > 0 {
		if rows >= maxRows || time.Now().After(deadline) {
			complete = false
			break
		}
		n := queue[0]
		queue = queue[1:]
		if !n.Kind.container() {
			continue
		}
		d.SetExpanded(n.Start, true)
		opened++
		kids, done, err := d.EnsureChildren(n, min(perContainer, maxRows-rows))
		rows += len(kids)
		if err != nil {
			continue
		}
		if !done {
			complete = false
		}
		for _, k := range kids {
			if k.Kind.container() {
				queue = append(queue, k)
			}
		}
	}
	t.dirty = true
	t.rebuild()
	t.scrollSelected()
	t.invalidate()
	return opened, complete
}

// foldAll is the Expand all / Collapse all action: it shows Tree (applying
// any Raw edits first) and opens or folds every container.
func (t *Tool) foldAll(gtx layout.Context, expand bool) {
	if t.Active() == nil {
		return
	}
	if t.rawView {
		t.setRawView(gtx, false)
		if t.rawView {
			return
		}
	}
	if !expand {
		t.collapseAll()
		return
	}
	if n, all := t.expandAll(); !all {
		t.notify(fmt.Sprintf("Expanded %d containers · the file is large, so some parts show a \"load more\" row", n), ui.LevelInfo)
	}
}

// collapseAll folds everything back to the root's direct children.
func (t *Tool) collapseAll() {
	d := t.Active()
	if d == nil {
		return
	}
	d.ClearFocus()
	d.CollapseAll()
	t.dirty = true
	t.rebuild()
	t.selRow = min(t.selRow, max(len(t.rows)-1, 0))
	t.scrollSelected()
	t.invalidate()
}

func (t *Tool) loadMore(parent Node) {
	d := t.Active()
	if d == nil {
		return
	}
	if d.Blocked(parent) {
		if err := d.ResolveBlocked(parent); err != nil {
			off, msg := parseOff(err)
			line, col, _, _ := LineCol(d.Data(), off)
			t.notify(fmt.Sprintf("Invalid JSON · line %d, col %d · %s", line, col, msg), ui.LevelError)
		}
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
	if !complete {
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
	if !complete {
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

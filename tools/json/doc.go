package json

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

const (
	maxCachedChildren = 300_000
	indexChunk        = 24
)

// Document is one memory-mapped JSON file. Bytes are never copied wholesale;
// nodes are byte spans into the mapping.
type Document struct {
	ID   uint64
	Path string
	Name string

	// serial is unique for every Document instance, and revision changes
	// whenever the bytes Base()/Data() report change in place. The diff view
	// caches by these two numbers; holding slices from a retired mmap would
	// dereference unmapped memory.
	serial   uint64
	revision uint64

	data []byte
	size int
	root Node
	mm   *mapping

	lifeMu sync.Mutex
	refs   int
	closed bool

	cacheMu  sync.Mutex
	caches   map[int]*childrenCache
	expanded map[int]bool
	cached   int
	trimAt   int // next trim threshold after a scan that could not get under the cap
	parseErr error
	// valState tracks the full syntax check of files over validateLimit,
	// which runs in the background (see checkInBackground).
	valState valState
	// errPos caches where parseErr sits (line, column) so the status bar
	// does not recount lines every frame.
	errPosFor       error
	errLine, errCol int

	tempPath      string
	escapedSource []byte
	label         string
	libraryPath   string
	libraryGroup  string
	rootValid     bool
	focus         map[int]Node
	focusKey      map[int]string

	// modified is true after an in-app transform or edit that has not been
	// saved yet. history keeps earlier versions for Undo and future the
	// undone ones for Redo, as version files on disk (versions.go). Each
	// Document holds its own references.
	modified bool
	history  []*snapshot
	future   []*snapshot
	// snap is the version file this document is mapped from, when it is one
	// (after Undo/Redo, or once its temp file became a version).
	snap *snapshot
	// escapedView shows the document as one escaped JSON string in Raw and
	// Copy, while the bytes stay JSON so Tree, Pretty, Minify and search keep
	// working. escapeAt is len(history) when it was turned on, so Undo can
	// turn it off again at the right step.
	escapedView bool
	escapeAt    int
	// base is the clean snapshot for Diff: nil until the first edit, then a
	// copy of the bytes as they were before the first unsaved change. Saving
	// clears it again.
	base *lazyMap
	// diskPath is the user's own file when the document was opened from disk;
	// Save writes back there instead of asking for a Library folder.
	diskPath string
}

type valState uint8

const (
	valPending valState = iota // large file, not checked yet
	valRunning
	valDone
)

type childrenCache struct {
	children []Node
	next     int
	end      int
	complete bool
	blocked  bool
	err      error
}

// docSerial numbers Document instances so a cache can never mistake a reused
// address for the same document.
var docSerial atomic.Uint64

func openDocument(id uint64, path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if st.IsDir() {
		f.Close()
		return nil, &parseError{msg: "path is a directory"}
	}
	if st.Size() > int64(int(^uint(0)>>1)) {
		f.Close()
		return nil, &parseError{msg: "file too large for this platform"}
	}
	size := int(st.Size())
	m, err := mapFile(f, size)
	f.Close()
	if err != nil {
		return nil, err
	}

	data := m.bytes()
	i := 0
	if len(data) >= 3 && data[0] == 0xef && data[1] == 0xbb && data[2] == 0xbf {
		i = 3
	}
	i = skipSpace(data, i)
	d := &Document{
		ID:       id,
		Path:     path,
		Name:     filepath.Base(path),
		serial:   docSerial.Add(1),
		data:     data,
		size:     size,
		mm:       m,
		refs:     1,
		caches:   map[int]*childrenCache{},
		expanded: map[int]bool{},
		focus:    map[int]Node{},
		focusKey: map[int]string{},
	}
	if i >= len(data) {
		d.parseErr = &parseError{off: i, msg: "empty document"}
		return d, nil
	}
	kind, end, err := valueHeader(data, i)
	if err != nil {
		d.parseErr = err
		return d, nil
	}
	root := Node{Start: i, Kind: kind, Depth: 0, Index: -1, KeyStart: -1, KeyEnd: -1}
	if kind.container() {
		root.End = len(data)
	} else {
		root.End = end
	}
	d.root = root
	d.rootValid = true
	d.expanded[root.Start] = true
	if size <= validateLimit {
		if d.parseErr == nil {
			d.parseErr = validate(data)
		}
		d.valState = valDone
	}
	return d, nil
}

func (d *Document) Root() Node { return d.root }

func (d *Document) RootValid() bool { return d.rootValid }

func (d *Document) Data() []byte { return d.data }

func (d *Document) Size() int { return d.size }

func (d *Document) Label() string {
	if d.label != "" {
		return d.label
	}
	return d.Name
}

// DisplayName is the user-facing name. Library and disk documents use their
// real file name; pasted/temporary documents use their label instead of the
// internal paste-*.json path.
func (d *Document) DisplayName() string {
	switch {
	case d.libraryPath != "":
		return filepath.Base(d.libraryPath)
	case d.diskPath != "":
		return filepath.Base(d.diskPath)
	case d.label != "":
		return d.label
	case d.Name != "":
		return d.Name
	default:
		return filepath.Base(d.Path)
	}
}

// checkInBackground runs the full syntax check of a file too large to check
// while opening, without blocking the UI. It runs once per document and
// pins the mapping while it reads; done is called when the result is in.
// The bytes of a Document never change (edits make a new one), so reading
// them from another goroutine is safe.
func (d *Document) checkInBackground(done func()) {
	d.cacheMu.Lock()
	if d.valState != valPending {
		d.cacheMu.Unlock()
		return
	}
	d.valState = valRunning
	d.cacheMu.Unlock()
	if !d.retain() {
		return
	}
	go func() {
		defer d.release()
		err := validate(d.data)
		d.cacheMu.Lock()
		d.valState = valDone
		if d.parseErr == nil {
			d.parseErr = err
		}
		d.cacheMu.Unlock()
		if done != nil {
			done()
		}
	}()
}

// ErrPos returns the current error with its line and column, computed once
// per error.
func (d *Document) ErrPos() (err error, line, col int) {
	d.cacheMu.Lock()
	err = d.parseErr
	if err == nil {
		d.cacheMu.Unlock()
		return nil, 0, 0
	}
	if d.errPosFor == err {
		line, col = d.errLine, d.errCol
		d.cacheMu.Unlock()
		return err, line, col
	}
	d.cacheMu.Unlock()
	off, _ := parseOff(err)
	line, col, _, _ = LineCol(d.data, off)
	d.cacheMu.Lock()
	d.errPosFor, d.errLine, d.errCol = err, line, col
	d.cacheMu.Unlock()
	return err, line, col
}

// Checked reports whether the full syntax check has finished, so a nil Err
// means the whole document is valid JSON.
func (d *Document) Checked() bool {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	return d.valState == valDone
}

func (d *Document) Err() error {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	return d.parseErr
}

func (d *Document) EscapedSource() []byte { return d.escapedSource }

// Base returns the bytes the document had at its last clean point (open,
// paste or save). Before any edit it equals the current bytes, so Diff shows
// nothing until something changes.
func (d *Document) Base() []byte {
	if d.base != nil {
		if b := d.base.bytes(); b != nil {
			return b
		}
	}
	return d.data
}

// clearBase makes the current bytes the clean point (after a save).
func (d *Document) clearBase() {
	if d.base != nil {
		d.base.close()
		d.base = nil
	}
}

// Serial identifies this Document instance; it is never reused, even when a
// transform replaces the document with new bytes.
func (d *Document) Serial() uint64 { return d.serial }

// Revision changes when Base or Data changes in place. A replaced document is
// a new Serial, so a revision bump is only needed when clearing the saved base.
func (d *Document) Revision() uint64 { return d.revision }

// Touch invalidates derived caches that key off this document's bytes.
func (d *Document) Touch() { d.revision++ }

// SetFocus records the single path child to show for a container. Search jumps
// use it to avoid indexing millions of preceding siblings.
func (d *Document) SetFocus(parent int, child Node, key string) {
	d.cacheMu.Lock()
	d.focus[parent] = child
	if key != "" {
		d.focusKey[child.Start] = key
	}
	d.cacheMu.Unlock()
}

func (d *Document) FocusOf(parent int) (Node, bool) {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	n, ok := d.focus[parent]
	return n, ok
}

func (d *Document) FocusKey(start int) string {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	return d.focusKey[start]
}

func (d *Document) ClearFocus() {
	d.cacheMu.Lock()
	d.focus = map[int]Node{}
	d.focusKey = map[int]string{}
	d.cacheMu.Unlock()
}

// retain pins the mapping for a background reader such as global search.
func (d *Document) retain() bool {
	d.lifeMu.Lock()
	defer d.lifeMu.Unlock()
	if d.closed {
		return false
	}
	d.refs++
	return true
}

func (d *Document) release() {
	d.lifeMu.Lock()
	d.refs--
	unmap := d.refs == 0 && d.closed
	d.lifeMu.Unlock()
	if unmap {
		d.unmap()
	}
}

func (d *Document) unmap() {
	_ = d.mm.close()
	if d.tempPath != "" {
		_ = os.Remove(d.tempPath)
	}
	d.snap.release()
	d.snap = nil
	d.clearBase()
	releaseAll(d.history)
	releaseAll(d.future)
	d.history, d.future = nil, nil
}

// Close drops the owner reference. The map is unmapped when background
// readers are done, so closing a tab never yanks bytes out from under search.
func (d *Document) Close() {
	d.lifeMu.Lock()
	if d.closed {
		d.lifeMu.Unlock()
		return
	}
	d.closed = true
	d.refs--
	unmap := d.refs == 0
	d.lifeMu.Unlock()
	if unmap {
		d.unmap()
	}
}

func (d *Document) drop(from, to int) { d.mm.drop(from, to) }

func (d *Document) Expanded(start int) bool {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	return d.expanded[start]
}

func (d *Document) SetExpanded(start int, on bool) {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if on {
		d.expanded[start] = true
	} else {
		delete(d.expanded, start)
	}
}

// CollapseAll folds every container except the root.
func (d *Document) CollapseAll() {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	clear(d.expanded)
	d.expanded[d.root.Start] = true
}

// EnsureChildren indexes immediate children until at least want are cached or
// the container ends. It never parses grandchildren into memory.
func (d *Document) EnsureChildren(parent Node, want int) ([]Node, bool, error) {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	c := d.caches[parent.Start]
	if c == nil {
		c = &childrenCache{next: parent.Start + 1}
		d.caches[parent.Start] = c
	}
	if c.err != nil {
		return c.children, c.complete, c.err
	}
	if len(c.children) >= want || c.complete || c.blocked {
		return c.children, c.complete, nil
	}
	if want > len(c.children)+indexChunk*20 {
		// Callers only ask for the visible window. Refuse pathological jumps
		// that would allocate an unbounded index in one frame; the caller can
		// ask again in chunks.
		want = len(c.children) + indexChunk*20
	}
	data := d.data
	for len(c.children) < want && !c.complete {
		i := skipSpace(data, c.next)
		if i >= len(data) {
			c.err = errAt(i, "unterminated container")
			d.parseErr = c.err
			c.complete = true
			break
		}
		if data[i] == parent.Kind.closeByte() {
			c.end = i + 1
			c.next = i + 1
			c.complete = true
			break
		}
		if len(c.children) > 0 {
			if data[i] != ',' {
				c.err = errAt(i, "expected comma")
				d.parseErr = c.err
				c.complete = true
				break
			}
			i = skipSpace(data, i+1)
		}
		keyStart, keyEnd := -1, -1
		if parent.Kind == Object {
			if i >= len(data) || data[i] != '"' {
				c.err = errAt(i, "expected object key")
				d.parseErr = c.err
				c.complete = true
				break
			}
			end, err := scanString(data, i)
			if err != nil {
				c.err = err
				c.complete = true
				break
			}
			keyStart, keyEnd = i, end
			i = skipSpace(data, end)
			if i >= len(data) || data[i] != ':' {
				c.err = errAt(i, "expected colon")
				d.parseErr = c.err
				c.complete = true
				break
			}
			i = skipSpace(data, i+1)
		}
		kind, end, err := valueHeader(data, i)
		if err != nil {
			c.err = err
			d.parseErr = err
			c.complete = true
			break
		}
		if kind.container() {
			// Do not walk a giant nested container just to find its sibling.
			// The cache stops here; the container can still be expanded.
			if within, ok := compositeEndWithin(data, i, 4<<20); ok {
				end = within
			} else {
				c.children = append(c.children, Node{
					Start: i, Kind: kind, Depth: parent.Depth + 1, Index: len(c.children),
					KeyStart: keyStart, KeyEnd: keyEnd,
				})
				c.blocked = true
				c.next = -1
				d.cached++
				break
			}
		}
		c.children = append(c.children, Node{
			Start: i, End: end, KeyStart: keyStart, KeyEnd: keyEnd,
			Kind: kind, Depth: parent.Depth + 1, Index: len(c.children),
		})
		c.next = end
		d.cached++
	}
	d.trimLocked()
	return c.children, c.complete, c.err
}

// LoadAll indexes every child of a container. It is used by jump-to-search-hit
// when the target is beyond the currently loaded window.
func (d *Document) LoadAll(parent Node) ([]Node, error) {
	for {
		ch, done, err := d.EnsureChildren(parent, len(d.cachedChildren(parent))+indexChunk*20)
		if err != nil {
			return ch, err
		}
		if done {
			return ch, nil
		}
		if d.Blocked(parent) {
			if err := d.ResolveBlocked(parent); err != nil {
				return ch, err
			}
		}
	}
}

// EnsureUntil loads children until the child that starts at start is indexed.
func (d *Document) EnsureUntil(parent Node, start int) (Node, bool, error) {
	for {
		ch, done, err := d.EnsureChildren(parent, len(d.cachedChildren(parent))+indexChunk*20)
		if err != nil {
			return Node{}, false, err
		}
		for _, n := range ch {
			if n.Start == start {
				return n, true, nil
			}
		}
		if done {
			return Node{}, false, nil
		}
		if d.Blocked(parent) {
			if err := d.ResolveBlocked(parent); err != nil {
				return Node{}, false, err
			}
		}
	}
}

func (d *Document) cachedChildren(parent Node) []Node {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if c := d.caches[parent.Start]; c != nil {
		return c.children
	}
	return nil
}

// ResolveBlocked measures the child that stopped indexing (a nested container
// too large to measure while listing its siblings) so the siblings after it
// can be indexed. It walks that child once at memory speed, so it runs on an
// explicit request (load more, jump to a match), never on every frame.
func (d *Document) ResolveBlocked(parent Node) error {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	c := d.caches[parent.Start]
	if c == nil || !c.blocked || len(c.children) == 0 {
		return nil
	}
	last := &c.children[len(c.children)-1]
	end, err := skipComposite(d.data, last.Start)
	if err != nil {
		c.err = err
		d.parseErr = err
		c.complete = true
		c.blocked = false
		return err
	}
	last.End = end
	c.next = end
	c.blocked = false
	return nil
}

func (d *Document) Blocked(parent Node) bool {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if c := d.caches[parent.Start]; c != nil {
		return c.blocked
	}
	return false
}

func (d *Document) Children(parent Node) ([]Node, bool) {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if c := d.caches[parent.Start]; c != nil {
		return c.children, c.complete
	}
	return nil, false
}

// ChildEnd returns the closing-bracket offset once indexing reached it.
func (d *Document) ChildEnd(parent Node) int {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if c := d.caches[parent.Start]; c != nil {
		return c.end
	}
	return 0
}

// trimLocked evicts child indexes of folded containers once the cache holds
// more than maxCachedChildren nodes. It evicts down to three quarters of the
// cap, and when a scan cannot get under the cap (most entries are in use),
// it waits for real growth before scanning again: scanning the whole map on
// every call made opening a 200k-entry array take minutes.
func (d *Document) trimLocked() {
	if d.cached <= max(maxCachedChildren, d.trimAt) {
		return
	}
	low := maxCachedChildren * 3 / 4
	for start, c := range d.caches {
		if d.cached <= low {
			break
		}
		if start == d.root.Start || d.expanded[start] || c.complete {
			continue
		}
		delete(d.caches, start)
		d.cached -= len(c.children)
	}
	d.trimAt = 0
	if d.cached > maxCachedChildren {
		d.trimAt = d.cached + maxCachedChildren/2
	}
}

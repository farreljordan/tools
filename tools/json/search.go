package json

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/farreljordan/tools/internal/tool"
)

// PathSeg identifies one step from the document root to a node. Start is the
// node's byte offset, which is also its identity inside a document.
type PathSeg struct {
	Start   int
	Kind    Kind
	Key     string
	Index   int
	IsIndex bool
}

// Path renders a JSONPath-like location for the UI.
func Path(segs []PathSeg) string {
	var b strings.Builder
	b.WriteByte('$')
	for i, s := range segs {
		if i == 0 {
			continue
		}
		if s.IsIndex {
			fmt.Fprintf(&b, "[%d]", s.Index)
			continue
		}
		if ident(s.Key) {
			b.WriteByte('.')
			b.WriteString(s.Key)
			continue
		}
		b.WriteString("[")
		b.WriteString(quote(s.Key))
		b.WriteString("]")
	}
	return b.String()
}

func ident(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func quote(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\\':
			b = append(b, '\\', s[i])
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			b = append(b, s[i])
		}
	}
	b = append(b, '"')
	return string(b)
}

// Search is the tool.Searcher implementation. The shell owns the field and
// results list; this only walks open documents and yields hits.
func (t *Tool) Search() tool.Searcher { return searchProvider{t} }

type searchProvider struct{ t *Tool }

func (p searchProvider) Search(ctx context.Context, query string, yield tool.Yield) {
	p.t.searchDocs(ctx, query, yield)
}

type sframe struct {
	kind     Kind
	start    int
	keyStart int
	keyEnd   int
	index    int
	count    int
}

func (t *Tool) searchDocs(ctx context.Context, query string, yield tool.Yield) {
	q := strings.ToLower(query)
	if q == "" {
		return
	}
	docs := t.retainDocs()
	defer t.releaseDocs(docs)

	open := map[string]bool{}
	var scratch, lower []byte
	for _, d := range docs {
		if ctx.Err() != nil {
			return
		}
		open[d.Path] = true
		if strings.Contains(strings.ToLower(d.Name), q) {
			root := d.root
			segs := []PathSeg{{Start: root.Start, Kind: root.Kind}}
			if !yield(t.hit(d, root.Start, segs, "file name")) {
				return
			}
		}
		mkHit := func(start int, segs []PathSeg, title string) tool.Hit {
			return t.hit(d, start, segs, title)
		}
		if !searchDocument(t, ctx, d, q, &scratch, &lower, yield, mkHit) {
			return
		}
	}
	t.searchLibraryFiles(ctx, q, open, &scratch, &lower, yield)
}

// searchLibraryFiles searches documents saved in the in-app library that are
// not already open. Hits open the file on demand, so the palette can find every
// stored document, not just the visible tabs.
func (t *Tool) searchLibraryFiles(ctx context.Context, q string, open map[string]bool, scratch, lower *[]byte, yield tool.Yield) {
	dir, err := libraryDir()
	if err != nil {
		return
	}
	_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" || open[path] {
			return nil
		}
		d, err := openDocument(0, path)
		if err != nil {
			return nil
		}
		name := filepath.Base(path)
		if strings.Contains(strings.ToLower(name), q) {
			root := d.Root()
			segs := []PathSeg{{Start: root.Start, Kind: root.Kind}}
			if !yield(t.libraryHit(path, root.Start, segs, "file name")) {
				d.Close()
				return filepath.SkipAll
			}
		}
		mkHit := func(start int, segs []PathSeg, title string) tool.Hit {
			return t.libraryHit(path, start, segs, title)
		}
		ok := searchDocument(t, ctx, d, q, scratch, lower, yield, mkHit)
		d.Close()
		if !ok {
			return filepath.SkipAll
		}
		return nil
	})
}

func searchDocument(t *Tool, ctx context.Context, d *Document, q string, scratch, lower *[]byte, yield tool.Yield, mkHit func(int, []PathSeg, string) tool.Hit) bool {
	data := d.data
	root := d.root
	qb := []byte(q)
	if !root.Kind.container() {
		if matchValue(data[root.Start:root.End], root.Kind, qb, scratch) {
			segs := []PathSeg{{Start: root.Start, Kind: root.Kind}}
			return yield(fakeRootHit(d, mkHit, root, segs))
		}
		return true
	}

	stack := make([]sframe, 1, 32)
	stack[0] = sframe{kind: root.Kind, start: root.Start, keyStart: -1, keyEnd: -1, index: -1}
	i := root.Start + 1
	lastDrop := i
	const dropWindow = 64 << 20
	steps := 0

	for len(stack) > 0 {
		if steps&1023 == 0 && ctx.Err() != nil {
			return false
		}
		steps++
		top := &stack[len(stack)-1]
		i = skipSpace(data, i)
		if i >= len(data) {
			return true
		}
		if data[i] == top.kind.closeByte() {
			i++
			stack = stack[:len(stack)-1]
			continue
		}
		if top.count > 0 {
			if data[i] != ',' {
				return true
			}
			i = skipSpace(data, i+1)
			if i >= len(data) {
				return true
			}
		}
		keyStart, keyEnd := -1, -1
		if top.kind == Object {
			if data[i] != '"' {
				return true
			}
			end, err := skipStringFast(data, i)
			if err != nil {
				return true
			}
			keyStart, keyEnd = i, end
			i = skipSpace(data, end)
			if i >= len(data) || data[i] != ':' {
				return true
			}
			i = skipSpace(data, i+1)
		}
		valStart := i
		kind, end, err := valueHeaderFast(data, valStart)
		if err != nil {
			return true
		}
		keyHit := false
		if keyStart >= 0 && containsString(data[keyStart:keyEnd], qb, scratch) {
			keyHit = true
		}
		path := makePath(data, stack, kind, valStart, keyStart, keyEnd, top.count)
		if keyHit {
			key := decodeStringString(data[keyStart:keyEnd])
			title := "key: " + key
			if !yield(mkHit(valStart, path, title)) {
				return false
			}
		} else if !kind.container() && matchValue(data[valStart:end], kind, qb, scratch) {
			title := preview(data[valStart:end], kind)
			if !yield(mkHit(valStart, path, title)) {
				return false
			}
		}
		top.count++
		if kind.container() {
			stack = append(stack, sframe{
				kind: kind, start: valStart,
				keyStart: keyStart, keyEnd: keyEnd,
				index: top.count - 1,
			})
			i = valStart + 1
		} else {
			i = end
		}
		if i-lastDrop > dropWindow {
			d.drop(lastDrop, i)
			lastDrop = i
		}
	}
	return true
}

func fakeRootHit(d *Document, mkHit func(int, []PathSeg, string) tool.Hit, n Node, segs []PathSeg) tool.Hit {
	h := mkHit(n.Start, segs, "root")
	return h
}

// libraryHit opens a saved library file on demand, then jumps to the match.
func (t *Tool) libraryHit(path string, start int, segs []PathSeg, title string) tool.Hit {
	segsCopy := append([]PathSeg(nil), segs...)
	name := filepath.Base(path)
	return tool.Hit{
		Title:  truncateClean(title, 120),
		Detail: name + " · " + Path(segs),
		Target: start,
		Action: func(h tool.Host) {
			h.SelectTool("json")
			if id := t.openPathForJump(path); id != 0 {
				t.jump(id, segsCopy, start)
			}
		},
	}
}

func (t *Tool) openPathForJump(path string) uint64 {
	t.mu.RLock()
	for _, d := range t.docs {
		if d.Path == path {
			id := d.ID
			t.mu.RUnlock()
			return id
		}
	}
	t.mu.RUnlock()
	t.mu.Lock()
	id := t.nextID
	t.nextID++
	t.mu.Unlock()
	d, err := openDocument(id, path)
	if err != nil {
		return 0
	}
	d.libraryPath = path
	d.libraryGroup = groupOf(path)
	d.label = filepath.Base(path)
	t.addDocument(d)
	return id
}

func (t *Tool) hit(d *Document, start int, segs []PathSeg, title string) tool.Hit {
	path := Path(segs)
	docID := d.ID
	segsCopy := append([]PathSeg(nil), segs...)
	return tool.Hit{
		Title:  truncateClean(title, 120),
		Detail: d.Name + " · " + path,
		Target: start,
		Action: func(h tool.Host) {
			h.SelectTool("json")
			t.jump(docID, segsCopy, start)
		},
	}
}

func (t *Tool) rootHit(d *Document, n Node, segs []PathSeg) tool.Hit {
	return tool.Hit{
		Title:  "root",
		Detail: d.Name + " · $",
		Target: n.Start,
		Action: func(h tool.Host) {
			h.SelectTool("json")
			t.jump(d.ID, segs, n.Start)
		},
	}
}

func makePath(data []byte, stack []sframe, kind Kind, start, keyStart, keyEnd, index int) []PathSeg {
	segs := make([]PathSeg, 0, len(stack)+1)
	for i, f := range stack {
		s := PathSeg{Start: f.start, Kind: f.kind}
		if i > 0 {
			if f.keyStart >= 0 {
				s.Key = decodeStringString(data[f.keyStart:f.keyEnd])
			} else {
				s.Index = f.index
				s.IsIndex = true
			}
		}
		segs = append(segs, s)
	}
	last := PathSeg{Start: start, Kind: kind}
	if keyStart >= 0 {
		last.Key = decodeStringString(data[keyStart:keyEnd])
	} else if stack[len(stack)-1].kind == Array {
		last.Index = index
		last.IsIndex = true
	}
	segs = append(segs, last)
	return segs
}

func containsString(raw, q []byte, scratch *[]byte) bool {
	if bytes.IndexByte(raw, '\\') >= 0 {
		*scratch = decodeString((*scratch)[:0], raw)
		return containsFold(*scratch, q)
	}
	return containsFold(raw, q)
}

func matchValue(raw []byte, kind Kind, q []byte, scratch *[]byte) bool {
	if kind == String {
		return containsString(raw, q, scratch)
	}
	if bytes.Index(raw, q) >= 0 {
		return true
	}
	return containsFold(raw, q)
}

func containsFold(hay []byte, lowerQ []byte) bool {
	n := len(lowerQ)
	if n == 0 || n > len(hay) {
		return false
	}
	first := lowerQ[0]
	upper := first
	if first >= 'a' && first <= 'z' {
		upper = first - ('a' - 'A')
	}
	rest := hay
	for len(rest) >= n {
		i1 := bytes.IndexByte(rest, first)
		i2 := -1
		if upper != first {
			i2 = bytes.IndexByte(rest, upper)
		}
		i := i1
		if i < 0 || (i2 >= 0 && i2 < i) {
			i = i2
		}
		if i < 0 {
			return false
		}
		if i+n <= len(rest) {
			ok := true
			for j := 1; j < n; j++ {
				if lowerByte(rest[i+j]) != lowerQ[j] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
		rest = rest[i+1:]
	}
	return false
}

func lowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func preview(raw []byte, kind Kind) string {
	var s string
	if kind == String {
		s = decodeStringString(raw)
	} else {
		s = string(raw)
	}
	return truncateClean(s, 100)
}

func truncateClean(s string, n int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= n {
			b.WriteRune('…')
			break
		}
		switch {
		case r == '\n':
			b.WriteString("↵")
		case r == '\r':
			b.WriteString("⏎")
		case r == '\t':
			b.WriteString("⇥")
		case r < 0x20:
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
		count++
	}
	return b.String()
}

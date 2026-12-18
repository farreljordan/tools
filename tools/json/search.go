package json

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// PathSeg identifies one step from the document root to a node. Start is the
// node's byte offset, which is also its identity inside a document.
type PathSeg struct {
	Start   int
	Kind    Kind
	Key     string
	Index   int
	IsIndex bool
	// TextLen marks a plain-text hit in a document that is not valid JSON:
	// the only segment, Start is the byte offset and TextLen the match length.
	TextLen int
	// MatchOff/MatchLen are the bytes that matched (set on the last segment
	// of a tree hit) and Query the lower-case query, so a jump can select or
	// highlight just the matched word instead of the whole value.
	MatchOff int
	MatchLen int
	Query    string
}

// matchSpan finds q inside raw (a key or value starting at byte base). For
// strings it looks inside the quotes; when the match only exists after
// decoding escapes it falls back to the whole token.
func matchSpan(raw, q []byte, base int, kind Kind) (int, int) {
	lo, hi := 0, len(raw)
	if kind == String && len(raw) >= 2 {
		lo, hi = 1, len(raw)-1
	}
	if i := indexFold(raw[lo:hi], q); i >= 0 {
		return base + lo + i, len(q)
	}
	return base + lo, hi - lo
}

// markMatch records the match on the last segment of a path.
func markMatch(segs []PathSeg, off, n int, q string) {
	if len(segs) == 0 {
		return
	}
	last := &segs[len(segs)-1]
	last.MatchOff, last.MatchLen, last.Query = off, n, q
}

// textHit reports whether segs is a plain-text hit (see PathSeg.TextLen).
func textHit(segs []PathSeg) (off, n int, ok bool) {
	if len(segs) == 1 && segs[0].TextLen > 0 {
		return segs[0].Start, segs[0].TextLen, true
	}
	return 0, 0, false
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
		if strings.Contains(strings.ToLower(d.DisplayName()), q) {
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
	if d.Err() != nil {
		return searchText(ctx, data, qb, 0, yield, mkHit)
	}
	if !root.Kind.container() {
		if matchValue(data[root.Start:root.End], root.Kind, qb, scratch) {
			segs := []PathSeg{{Start: root.Start, Kind: root.Kind}}
			off, n := matchSpan(data[root.Start:root.End], qb, root.Start, root.Kind)
			markMatch(segs, off, n, q)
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

	// Malformed JSON (a large file not fully checked yet, or one that
	// broke mid-way) must not end the search silently at the bad byte: the
	// rest of the file is still searched as text, from where the structure
	// stopped making sense.
	for len(stack) > 0 {
		if steps&1023 == 0 && ctx.Err() != nil {
			return false
		}
		steps++
		top := &stack[len(stack)-1]
		i = skipSpace(data, i)
		if i >= len(data) {
			return searchText(ctx, data, qb, i, yield, mkHit)
		}
		if data[i] == top.kind.closeByte() {
			i++
			stack = stack[:len(stack)-1]
			continue
		}
		if top.count > 0 {
			if data[i] != ',' {
				return searchText(ctx, data, qb, i, yield, mkHit)
			}
			i = skipSpace(data, i+1)
			if i >= len(data) {
				return searchText(ctx, data, qb, i, yield, mkHit)
			}
		}
		keyStart, keyEnd := -1, -1
		if top.kind == Object {
			if data[i] != '"' {
				return searchText(ctx, data, qb, i, yield, mkHit)
			}
			end, err := skipStringFast(data, i)
			if err != nil {
				return searchText(ctx, data, qb, i, yield, mkHit)
			}
			keyStart, keyEnd = i, end
			i = skipSpace(data, end)
			if i >= len(data) || data[i] != ':' {
				return searchText(ctx, data, qb, i, yield, mkHit)
			}
			i = skipSpace(data, i+1)
		}
		valStart := i
		kind, end, err := valueHeaderFast(data, valStart)
		if err != nil {
			return searchText(ctx, data, qb, i, yield, mkHit)
		}
		keyHit := false
		if keyStart >= 0 && containsString(data[keyStart:keyEnd], qb, scratch) {
			keyHit = true
		}
		path := makePath(data, stack, kind, valStart, keyStart, keyEnd, top.count)
		if keyHit {
			off, n := matchSpan(data[keyStart:keyEnd], qb, keyStart, String)
			markMatch(path, off, n, q)
			key := decodeStringString(data[keyStart:keyEnd])
			title := "key: " + key
			if !yield(mkHit(valStart, path, title)) {
				return false
			}
		} else if !kind.container() && matchValue(data[valStart:end], kind, qb, scratch) {
			off, n := matchSpan(data[valStart:end], qb, valStart, kind)
			markMatch(path, off, n, q)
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
	where := Path(segs)
	off, n, isText := textHit(segs)
	if isText {
		where = "text match"
	}
	return tool.Hit{
		Title:  truncateClean(title, 120),
		Detail: name + " · " + where,
		Target: start,
		Action: func(h tool.Host) {
			h.SelectTool("json")
			if id := t.openPathForJump(path); id != 0 {
				if isText {
					t.jumpText(id, off, n)
					return
				}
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
	d.label = strings.TrimSuffix(filepath.Base(path), ".json")
	t.addDocument(d)
	return id
}

func (t *Tool) hit(d *Document, start int, segs []PathSeg, title string) tool.Hit {
	path := Path(segs)
	docID, serial := d.ID, d.Serial()
	segsCopy := append([]PathSeg(nil), segs...)
	off, n, isText := textHit(segs)
	if isText {
		path = "text match"
	}
	return tool.Hit{
		Title:  truncateClean(title, 120),
		Detail: d.DisplayName() + " · " + path,
		Target: start,
		Action: func(h tool.Host) {
			h.SelectTool("json")
			// Offsets belong to the bytes that were searched. After an
			// edit (same document ID, new bytes) they would point into the
			// middle of other values.
			if cur, _, ok := t.docByID(docID); ok && cur.Serial() != serial {
				t.notify("This result is out of date · the document changed since the search · search again", ui.LevelInfo)
				return
			}
			if isText {
				t.jumpText(docID, off, n)
				return
			}
			t.jump(docID, segsCopy, start)
		},
	}
}

func (t *Tool) rootHit(d *Document, n Node, segs []PathSeg) tool.Hit {
	return tool.Hit{
		Title:  "root",
		Detail: d.DisplayName() + " · $",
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
	return indexFold(hay, lowerQ) >= 0
}

// indexFold is a case-insensitive (ASCII) bytes.Index; lowerQ must be lower case.
func indexFold(hay []byte, lowerQ []byte) int {
	n := len(lowerQ)
	if n == 0 || n > len(hay) {
		return -1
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
			return -1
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
				return len(hay) - len(rest) + i
			}
		}
		rest = rest[i+1:]
	}
	return -1
}

// searchText is the fallback for documents that are not valid JSON yet: a
// plain case-insensitive scan, so search keeps working while a file is being
// fixed. It starts at from: searchDocument hands over the rest of a file
// whose structure broke there. Each hit is titled with its line and opens Raw at the match instead
// of a tree node.
func searchText(ctx context.Context, data, q []byte, from int, yield tool.Yield, mkHit func(int, []PathSeg, string) tool.Hit) bool {
	const maxHits = 200
	line, lineStart, counted := 1, 0, 0
	for off, hits := from, 0; off < len(data) && hits < maxHits; hits++ {
		if ctx.Err() != nil {
			return false
		}
		// Scan in windows so a cancelled search stops quickly on big files.
		const window = 4 << 20
		at := -1
		for at < 0 && off < len(data) {
			if ctx.Err() != nil {
				return false
			}
			end := min(off+window+len(q), len(data))
			if i := indexFold(data[off:end], q); i >= 0 {
				at = off + i
			} else {
				off += window
			}
		}
		if at < 0 {
			return true
		}
		for ; counted < at; counted++ {
			if data[counted] == '\n' {
				line++
				lineStart = counted + 1
			}
		}
		end := bytes.IndexByte(data[at:], '\n')
		if end < 0 {
			end = len(data)
		} else {
			end += at
		}
		from := lineStart
		if at-from > 40 {
			from = at - 40
		}
		snippet := strings.TrimSpace(string(data[from:min(end, at+80)]))
		segs := []PathSeg{{Start: at, TextLen: len(q)}}
		if !yield(mkHit(at, segs, fmt.Sprintf("line %d · %s", line, snippet))) {
			return false
		}
		off = at + len(q)
	}
	return true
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
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
		count++
	}
	return b.String()
}

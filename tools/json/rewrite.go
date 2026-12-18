package json

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Rewrites replace text, replace values and redact values across a whole
// document. They splice new tokens into the original bytes, so key order,
// whitespace and every untouched number keep their exact form, and the result
// is always valid JSON.

type rewriteMode int

const (
	// rewriteText replaces text inside string values (and optionally keys).
	rewriteText rewriteMode = iota
	// rewriteValue replaces the whole value of the matched keys.
	rewriteValue
	// rewriteRedact blanks values: every leaf, or the values of the
	// matched keys.
	rewriteRedact
)

type rewriteOpts struct {
	Mode rewriteMode
	// Keys are key names (any depth) or $-paths such as $.user.email or
	// $.items[*].token. Empty means the whole document.
	Keys []string
	// MatchCase applies to Find and to key names. Paths always match
	// exactly.
	MatchCase bool
	// FirstOnly stops after the first match instead of rewriting all.
	FirstOnly bool

	// rewriteText
	Find   string
	With   string
	InKeys bool

	// Value is the replacement JSON literal for rewriteValue.
	Value []byte
	// To says what each type becomes in rewriteRedact; nil means empty by
	// type: "" 0 false, null stays, {} [].
	To *redactTo
}

// redactTo is the redacted value per original type. A nil scalar entry keeps
// values of that type as they are; a nil Obj/Arr entry redacts inside the
// matched object/array instead (keys and array length stay).
type redactTo struct {
	Str, Num, Bool, Null, Obj, Arr []byte
}

func emptyByType() *redactTo {
	return &redactTo{Str: []byte(`""`), Num: []byte(`0`), Bool: []byte(`false`), Obj: []byte(`{}`), Arr: []byte(`[]`)}
}

// pick is the replacement for a value starting with c.
func (r *redactTo) pick(c byte) []byte {
	switch c {
	case '"':
		return r.Str
	case '{':
		return r.Obj
	case '[':
		return r.Arr
	case 't', 'f':
		return r.Bool
	case 'n':
		return r.Null
	}
	return r.Num
}

func (r *redactTo) valid() error {
	for _, v := range [][]byte{r.Str, r.Num, r.Bool, r.Null, r.Obj, r.Arr} {
		if v != nil && !json.Valid(v) {
			return fmt.Errorf("%s is not a JSON value", v)
		}
	}
	return nil
}

// rewriteResult reports what changed. Edits are sorted, non-overlapping
// splices in the input; they let the caller keep folds open.
// rewriteResult is the input plus the replacements to make in it. The
// output is streamed from those (writeTo), so applying a rewrite never
// builds a second copy of the document in memory.
type rewriteResult struct {
	data  []byte
	Count int
	edits []splice
}

type splice struct {
	start, end int    // replaced span in the input
	n          int    // length of the replacement
	repl       []byte // the replacement
}

// writeTo streams the rewritten document.
func (r rewriteResult) writeTo(w io.Writer) error {
	last := 0
	for _, e := range r.edits {
		if _, err := w.Write(r.data[last:e.start]); err != nil {
			return err
		}
		if _, err := w.Write(e.repl); err != nil {
			return err
		}
		last = e.end
	}
	_, err := w.Write(r.data[last:])
	return err
}

// size is the length of the rewritten document.
func (r rewriteResult) size() int {
	n := len(r.data)
	for _, e := range r.edits {
		n += e.n - (e.end - e.start)
	}
	return n
}

// out builds the rewritten document in memory (for Copy, and tests).
func (r rewriteResult) out() []byte {
	var b bytes.Buffer
	b.Grow(r.size())
	_ = r.writeTo(&b)
	return b.Bytes()
}

// parseKeySpecs splits a comma or newline separated key list.
func parseKeySpecs(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		for _, k := range splitSpecs(line) {
			if k = strings.TrimSpace(k); k != "" {
				out = append(out, k)
			}
		}
	}
	return out
}

// splitSpecs splits on commas that are not inside ["..."] path segments.
func splitSpecs(s string) []string {
	var out []string
	depth, inStr, start := 0, false, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inStr:
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
		case c == '"' && depth > 0:
			inStr = true
		case c == '[':
			depth++
		case c == ']':
			if depth > 0 {
				depth--
			}
		case c == ',' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// pathSeg is one step of a $-path pattern or of the walker's position.
type pathSeg struct {
	key     string
	index   int
	isIndex bool
	any     bool // * or [*]
}

func parsePathSpec(s string) ([]pathSeg, error) {
	if !strings.HasPrefix(s, "$") {
		return nil, fmt.Errorf("path must start with $")
	}
	var segs []pathSeg
	i := 1
	for i < len(s) {
		switch s[i] {
		case '.':
			j := i + 1
			for j < len(s) && s[j] != '.' && s[j] != '[' {
				j++
			}
			name := s[i+1 : j]
			if name == "" {
				return nil, fmt.Errorf("empty key in %s", s)
			}
			if name == "*" {
				segs = append(segs, pathSeg{any: true})
			} else {
				segs = append(segs, pathSeg{key: name})
			}
			i = j
		case '[':
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				return nil, fmt.Errorf("missing ] in %s", s)
			}
			inner := s[i+1 : i+j]
			if strings.HasPrefix(inner, `"`) {
				// A quoted key may itself contain ']': scan for the
				// closing quote first.
				k := i + 2
				for k < len(s) && s[k] != '"' {
					if s[k] == '\\' {
						k++
					}
					k++
				}
				if k+1 >= len(s) || s[k+1] != ']' {
					return nil, fmt.Errorf("bad quoted key in %s", s)
				}
				var key string
				if err := json.Unmarshal([]byte(s[i+1:k+1]), &key); err != nil {
					return nil, fmt.Errorf("bad quoted key in %s", s)
				}
				segs = append(segs, pathSeg{key: key})
				i = k + 2
				continue
			}
			switch {
			case inner == "*":
				segs = append(segs, pathSeg{any: true})
			default:
				n, err := strconv.Atoi(inner)
				if err != nil || n < 0 {
					return nil, fmt.Errorf("bad index [%s] in %s", inner, s)
				}
				segs = append(segs, pathSeg{index: n, isIndex: true})
			}
			i += j + 1
		default:
			return nil, fmt.Errorf("unexpected %q in %s", s[i], s)
		}
	}
	return segs, nil
}

type keyMatcher struct {
	names     map[string]bool
	paths     [][]pathSeg
	matchCase bool
}

func newKeyMatcher(specs []string, matchCase bool) (*keyMatcher, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	m := &keyMatcher{names: map[string]bool{}, matchCase: matchCase}
	for _, s := range specs {
		if strings.HasPrefix(s, "$") {
			p, err := parsePathSpec(s)
			if err != nil {
				return nil, err
			}
			m.paths = append(m.paths, p)
			continue
		}
		if !matchCase {
			s = strings.ToLower(s)
		}
		m.names[s] = true
	}
	return m, nil
}

// match reports whether the value at path (the last segment is the value's
// own key or index) is selected.
func (m *keyMatcher) match(path []pathSeg) bool {
	if len(path) == 0 {
		// The root itself is only selected by "$".
		for _, p := range m.paths {
			if len(p) == 0 {
				return true
			}
		}
		return false
	}
	last := path[len(path)-1]
	if !last.isIndex && len(m.names) > 0 {
		k := last.key
		if !m.matchCase {
			k = strings.ToLower(k)
		}
		if m.names[k] {
			return true
		}
	}
	for _, p := range m.paths {
		if len(p) != len(path) {
			continue
		}
		ok := true
		for i, s := range p {
			g := path[i]
			switch {
			case s.any:
			case s.isIndex:
				ok = g.isIndex && g.index == s.index
			default:
				ok = !g.isIndex && g.key == s.key
			}
			if !ok {
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// rewrite applies o to data, which must be valid JSON.
func rewrite(data []byte, o rewriteOpts) (rewriteResult, error) {
	if err := validate(data); err != nil {
		return rewriteResult{}, fmt.Errorf("not valid JSON · %s", errorSummary(data, err))
	}
	m, err := newKeyMatcher(o.Keys, o.MatchCase)
	if err != nil {
		return rewriteResult{}, err
	}
	w := &rewriter{data: data, o: &o, keys: m}
	switch o.Mode {
	case rewriteText:
		if o.Find == "" {
			return rewriteResult{}, fmt.Errorf("enter the text to find")
		}
		pat := regexp.QuoteMeta(o.Find)
		if !o.MatchCase {
			pat = "(?i)" + pat
		}
		w.re = regexp.MustCompile(pat)
	case rewriteValue:
		if m == nil {
			return rewriteResult{}, fmt.Errorf("enter at least one key")
		}
		if o.Value == nil || !json.Valid(o.Value) {
			return rewriteResult{}, fmt.Errorf("the replacement is not a JSON value")
		}
	case rewriteRedact:
		if o.To == nil {
			o.To = emptyByType()
		}
		if err := o.To.valid(); err != nil {
			return rewriteResult{}, err
		}
	}
	w.pos = skipWS(data, 0)
	w.value(m == nil)
	return rewriteResult{data: data, Count: w.count, edits: w.edits}, nil
}

type rewriter struct {
	data  []byte
	pos   int
	o     *rewriteOpts
	keys  *keyMatcher
	re    *regexp.Regexp
	path  []pathSeg
	count int
	edits []splice
	done  bool
}

func (w *rewriter) emit(start, end int, repl []byte) {
	if bytes.Equal(w.data[start:end], repl) {
		return
	}
	w.edits = append(w.edits, splice{start, end, len(repl), append([]byte(nil), repl...)})
	w.count++
	if w.o.FirstOnly {
		w.done = true
	}
}

// value walks the value at w.pos. selected means it lies inside a match
// (or no keys were given), so the operation applies to it.
func (w *rewriter) value(selected bool) {
	d := w.data
	start := w.pos
	if !selected && w.keys != nil && w.keys.match(w.path) {
		selected = true
		if !w.done && w.applyWhole(start) {
			return
		}
	}
	switch d[start] {
	case '{':
		w.pos++
		w.pos = skipWS(d, w.pos)
		if d[w.pos] == '}' {
			w.pos++
			return
		}
		for {
			ks := w.pos
			ke := stringEnd(d, ks)
			key := decodeKey(d[ks:ke])
			if selected && !w.done && w.o.Mode == rewriteText && w.o.InKeys {
				w.replaceInString(ks, ke)
			}
			w.pos = skipWS(d, ke)
			w.pos = skipWS(d, w.pos+1) // ':'
			w.path = append(w.path, pathSeg{key: key})
			w.value(selected)
			w.path = w.path[:len(w.path)-1]
			w.pos = skipWS(d, w.pos)
			if d[w.pos] == ',' {
				w.pos = skipWS(d, w.pos+1)
				continue
			}
			w.pos++ // '}'
			return
		}
	case '[':
		w.pos++
		w.pos = skipWS(d, w.pos)
		if d[w.pos] == ']' {
			w.pos++
			return
		}
		for i := 0; ; i++ {
			w.path = append(w.path, pathSeg{index: i, isIndex: true})
			w.value(selected)
			w.path = w.path[:len(w.path)-1]
			w.pos = skipWS(d, w.pos)
			if d[w.pos] == ',' {
				w.pos = skipWS(d, w.pos+1)
				continue
			}
			w.pos++ // ']'
			return
		}
	case '"':
		end := stringEnd(d, start)
		w.pos = end
		if selected && !w.done {
			switch w.o.Mode {
			case rewriteText:
				w.replaceInString(start, end)
			case rewriteRedact:
				if r := w.o.To.pick('"'); r != nil {
					w.emit(start, end, r)
				}
			}
		}
	default:
		end := scalarEnd(d, start)
		w.pos = end
		if selected && !w.done && w.o.Mode == rewriteRedact {
			if r := w.o.To.pick(d[start]); r != nil {
				w.emit(start, end, r)
			}
		}
	}
}

// applyWhole handles a matched key whose whole value is replaced. It reports
// true when the value was consumed.
func (w *rewriter) applyWhole(start int) bool {
	var repl []byte
	switch w.o.Mode {
	case rewriteValue:
		repl = w.o.Value
	case rewriteRedact:
		// Scalars are handled as leaves; a nil Obj/Arr means redact
		// inside.
		c := w.data[start]
		if c != '{' && c != '[' {
			return false
		}
		if repl = w.o.To.pick(c); repl == nil {
			return false
		}
	default:
		return false
	}
	end := valueEnd(w.data, start)
	w.pos = end
	w.emit(start, end, repl)
	return true
}

func (w *rewriter) replaceInString(start, end int) {
	raw := w.data[start:end]
	s := decodeKey(raw)
	if !w.re.MatchString(s) {
		return
	}
	var ns string
	if w.o.FirstOnly {
		loc := w.re.FindStringIndex(s)
		ns = s[:loc[0]] + w.o.With + s[loc[1]:]
	} else {
		ns = w.re.ReplaceAllLiteralString(s, w.o.With)
	}
	if ns == s {
		return
	}
	enc, err := escapeString([]byte(ns))
	if err != nil {
		return
	}
	w.emit(start, end, enc)
}

// remap translates offsets in the input to the output; offsets strictly
// inside a replaced span have no counterpart.
func (r rewriteResult) remap() func(int) (int, bool) {
	edits := r.edits
	// prefix[i] is the total size change of edits[:i].
	prefix := make([]int, len(edits)+1)
	for i, e := range edits {
		prefix[i+1] = prefix[i] + e.n - (e.end - e.start)
	}
	return func(k int) (int, bool) {
		// First edit that ends after k.
		i := sort.Search(len(edits), func(i int) bool { return edits[i].end > k })
		if i < len(edits) && k > edits[i].start {
			return 0, false
		}
		return k + prefix[i], true
	}
}

// keyStat is a key the document uses, for the Replace tab's key picker:
// either a key name (matches at any depth) or a $-path with [*] for array
// indices (matches one place).
type keyStat struct {
	Spec  string
	Count int
	Path  bool
}

// discoverKeys lists key names, then paths, in order of first appearance,
// at most limit of each. data must be valid JSON.
func discoverKeys(data []byte, limit int) []keyStat {
	var names, paths []keyStat
	nameAt := map[string]int{}
	pathAt := map[string]int{}
	add := func(list *[]keyStat, at map[string]int, spec string, path bool) {
		if i, ok := at[spec]; ok {
			(*list)[i].Count++
			return
		}
		if len(*list) >= limit {
			return
		}
		at[spec] = len(*list)
		*list = append(*list, keyStat{Spec: spec, Count: 1, Path: path})
	}
	var walk func(i int, path string) int
	walk = func(i int, path string) int {
		switch data[i] {
		case '{':
			i = skipWS(data, i+1)
			if data[i] == '}' {
				return i + 1
			}
			for {
				ke := stringEnd(data, i)
				k := decodeKey(data[i:ke])
				p := path + "." + k
				if !ident(k) {
					p = path + "[" + quote(k) + "]"
				}
				add(&names, nameAt, k, false)
				add(&paths, pathAt, p, true)
				i = skipWS(data, ke)
				i = skipWS(data, i+1)
				i = skipWS(data, walk(i, p))
				if data[i] == ',' {
					i = skipWS(data, i+1)
					continue
				}
				return i + 1
			}
		case '[':
			i = skipWS(data, i+1)
			if data[i] == ']' {
				return i + 1
			}
			for {
				i = skipWS(data, walk(i, path+"[*]"))
				if data[i] == ',' {
					i = skipWS(data, i+1)
					continue
				}
				return i + 1
			}
		}
		return valueEnd(data, i)
	}
	if i := skipWS(data, 0); i < len(data) {
		walk(i, "$")
	}
	return append(names, paths...)
}

// --- low-level scanning over valid JSON -----------------------------------

func skipWS(d []byte, i int) int {
	for i < len(d) {
		switch d[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

// stringEnd returns the offset just past the string starting at i.
func stringEnd(d []byte, i int) int {
	for j := i + 1; j < len(d); j++ {
		switch d[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(d)
}

func scalarEnd(d []byte, i int) int {
	for j := i; j < len(d); j++ {
		switch d[j] {
		case ',', '}', ']', ' ', '\t', '\n', '\r':
			return j
		}
	}
	return len(d)
}

// valueEnd returns the offset just past the value starting at i.
func valueEnd(d []byte, i int) int {
	switch d[i] {
	case '"':
		return stringEnd(d, i)
	case '{', '[':
		depth := 0
		for j := i; j < len(d); j++ {
			switch d[j] {
			case '"':
				j = stringEnd(d, j) - 1
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return j + 1
				}
			}
		}
		return len(d)
	}
	return scalarEnd(d, i)
}

// decodeKey decodes a JSON string token; the fast path skips the decoder
// for plain ASCII without escapes.
func decodeKey(raw []byte) string {
	if len(raw) >= 2 && bytes.IndexByte(raw, '\\') < 0 && utf8.Valid(raw) {
		return string(raw[1 : len(raw)-1])
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return string(bytes.Trim(raw, `"`))
	}
	return s
}

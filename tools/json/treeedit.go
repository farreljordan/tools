package json

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Tree editing works on the document text: every edit is one splice of the
// bytes, built so the result is still valid JSON, then applied through
// replaceData (so Undo, Save and Raw all see it). The functions in this file
// are pure; tree.go-side glue lives in treeedit_ui.go.
//
// Rules that keep the document valid:
//   - values: anything that parses as JSON is used as typed (so 42, true,
//     null, "text", {} and [] all work); anything else is saved as text. Input
//     that starts like JSON ({ [ ") but does not parse is refused, because it
//     is almost always an unfinished edit, not text.
//   - keys: any text, escaped for you; a key may not repeat a sibling's.
//   - the root can be edited but not deleted, and has no siblings.

type spliceEdit struct {
	start, end int    // replaced range in the old bytes
	ins        []byte // replacement
	selStart   int    // Start of the node to select afterwards, in new bytes
}

func (e spliceEdit) apply(data []byte) []byte {
	out := make([]byte, 0, len(data)-(e.end-e.start)+len(e.ins))
	out = append(out, data[:e.start]...)
	out = append(out, e.ins...)
	return append(out, data[e.end:]...)
}

// writeTo streams the edited document (data with the splice applied) to a
// version writer without building it in memory.
func (e spliceEdit) writeTo(data []byte) func(io.Writer) error {
	return func(w io.Writer) error {
		for _, part := range [][]byte{data[:e.start], e.ins, data[e.end:]} {
			if _, err := w.Write(part); err != nil {
				return err
			}
		}
		return nil
	}
}

// remap moves byte offsets from the old bytes to the new ones; offsets inside
// the replaced range are dropped.
func (e spliceEdit) remap(k int) (int, bool) {
	switch {
	case k < e.start:
		return k, true
	case k >= e.end:
		return k + len(e.ins) - (e.end - e.start), true
	}
	return 0, false
}

func isWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// nodeEnd returns the exact end of n (containers' End may be unknown or, for
// the root, include trailing space).
func nodeEnd(data []byte, n Node) (int, bool) {
	if n.Kind.container() {
		return compositeEndWithin(data, n.Start, len(data))
	}
	if n.End > n.Start && n.End <= len(data) {
		return n.End, true
	}
	_, end, err := valueHeaderFast(data, n.Start)
	return end, err == nil
}

// itemStart is where n's entry begins: its key in an object, else the value.
func itemStart(n Node) int {
	if n.KeyStart >= 0 {
		return n.KeyStart
	}
	return n.Start
}

// wsBefore is the whitespace run that ends at i.
func wsBefore(data []byte, i int) []byte {
	k := i
	for k > 0 && isWS(data[k-1]) {
		k--
	}
	return data[k:i]
}

// lineIndent is the leading whitespace of the line containing i.
func lineIndent(data []byte, i int) []byte {
	k := i
	for k > 0 && data[k-1] != '\n' {
		k--
	}
	j := k
	for j < len(data) && (data[j] == ' ' || data[j] == '\t') {
		j++
	}
	return data[k:j]
}

// keySep is the key/value separator to use, copied from n when it has a key
// so new entries match the document's style.
func keySep(data []byte, n Node) []byte {
	if n.KeyStart >= 0 && n.KeyEnd <= n.Start && n.KeyEnd > 0 {
		if sep := data[n.KeyEnd:n.Start]; bytes.Count(sep, []byte(":")) == 1 && len(sep) <= 4 {
			return sep
		}
	}
	if bytes.IndexByte(data, '\n') >= 0 {
		return []byte(": ")
	}
	return []byte(":")
}

// parseValueInput turns what the user typed into a JSON literal.
// kind is a short description shown while typing ("number", "text", ...).
func parseValueInput(in string) (lit []byte, kind string, err error) {
	s := strings.TrimSpace(in)
	if s == "" {
		return []byte(`""`), "empty text", nil
	}
	if validate([]byte(s)) == nil {
		return []byte(s), literalKind(s[0]), nil
	}
	switch s[0] {
	case '{', '[':
		return nil, "", fmt.Errorf("not valid JSON yet · finish it, or use Raw (Cmd+E)")
	case '"':
		return nil, "", fmt.Errorf("unclosed or broken quotes · remove them to save as text")
	}
	out, e := escapeString([]byte(in))
	if e != nil {
		return nil, "", e
	}
	return out, "text", nil
}

func literalKind(c byte) string {
	switch {
	case c == '"':
		return "text"
	case c == '{':
		return "object"
	case c == '[':
		return "array"
	case c == 't' || c == 'f':
		return "true/false"
	case c == 'n':
		return "null"
	}
	return "number"
}

// editValue replaces n's value with lit.
func editValue(data []byte, n Node, lit []byte) (spliceEdit, error) {
	end, ok := nodeEnd(data, n)
	if !ok {
		return spliceEdit{}, fmt.Errorf("cannot find the end of this value")
	}
	return spliceEdit{start: n.Start, end: end, ins: lit, selStart: n.Start}, nil
}

// editKey renames n's key. taken lists sibling keys (excluding n's own).
func editKey(data []byte, n Node, key string, taken map[string]bool) (spliceEdit, error) {
	if n.KeyStart < 0 {
		return spliceEdit{}, fmt.Errorf("array items have no key")
	}
	if taken[key] {
		return spliceEdit{}, fmt.Errorf("%q is already used in this object", key)
	}
	lit, err := escapeString([]byte(key))
	if err != nil {
		return spliceEdit{}, err
	}
	delta := len(lit) - (n.KeyEnd - n.KeyStart)
	return spliceEdit{start: n.KeyStart, end: n.KeyEnd, ins: lit, selStart: n.Start + delta}, nil
}

// entry builds a new entry for a container: `"key": value` or `value`.
// valOff is where the value starts inside it.
func entry(parentKind Kind, key string, sep, value []byte) (item []byte, valOff int) {
	if parentKind != Object {
		return value, 0
	}
	k, _ := escapeString([]byte(key))
	item = append(append(append([]byte(nil), k...), sep...), value...)
	return item, len(k) + len(sep)
}

// insertAfter adds item right after sibling n, copying the whitespace that
// precedes n so pretty documents stay pretty.
func insertAfter(data []byte, n Node, item []byte, valOff int) (spliceEdit, error) {
	end, ok := nodeEnd(data, n)
	if !ok {
		return spliceEdit{}, fmt.Errorf("cannot find the end of this value")
	}
	ws := wsBefore(data, itemStart(n))
	ins := append(append([]byte{','}, ws...), item...)
	return spliceEdit{start: end, end: end, ins: ins, selStart: end + 1 + len(ws) + valOff}, nil
}

// appendInto adds item as the last entry of container c.
func appendInto(data []byte, c Node, item []byte, valOff int) (spliceEdit, error) {
	end, ok := nodeEnd(data, c)
	if !ok || !c.Kind.container() {
		return spliceEdit{}, fmt.Errorf("cannot find the end of this container")
	}
	closeAt := end - 1
	first := skipSpace(data, c.Start+1)
	if first >= closeAt {
		// Empty container: open it up in the document's style.
		if bytes.IndexByte(data, '\n') >= 0 {
			ind := lineIndent(data, itemStart(c))
			unit := []byte("  ")
			if bytes.HasPrefix(ind, []byte("\t")) {
				unit = []byte("\t")
			}
			pre := append(append([]byte{'\n'}, ind...), unit...)
			ins := append(append(append(append([]byte(nil), pre...), item...), '\n'), ind...)
			return spliceEdit{start: c.Start + 1, end: closeAt, ins: ins, selStart: c.Start + 1 + len(pre) + valOff}, nil
		}
		return spliceEdit{start: c.Start + 1, end: closeAt, ins: item, selStart: c.Start + 1 + valOff}, nil
	}
	ws := data[c.Start+1 : first]
	p := closeAt
	for p > c.Start+1 && isWS(data[p-1]) {
		p--
	}
	ins := append(append([]byte{','}, ws...), item...)
	return spliceEdit{start: p, end: p, ins: ins, selStart: p + 1 + len(ws) + valOff}, nil
}

// deleteEntry removes n (with its key and one comma) from parent.
func deleteEntry(data []byte, parent, n Node) (spliceEdit, error) {
	end, ok := nodeEnd(data, n)
	if !ok {
		return spliceEdit{}, fmt.Errorf("cannot find the end of this value")
	}
	is := itemStart(n)
	if j := skipSpace(data, end); j < len(data) && data[j] == ',' {
		// Not last: drop the entry, its comma and the gap to the next one.
		return spliceEdit{start: is, end: skipSpace(data, j+1), selStart: is}, nil
	}
	k := is
	for k > 0 && isWS(data[k-1]) {
		k--
	}
	if k > 0 && data[k-1] == ',' {
		// Last of several: drop the comma before it.
		return spliceEdit{start: k - 1, end: end, selStart: -1}, nil
	}
	pend, ok := nodeEnd(data, parent)
	if !ok {
		return spliceEdit{}, fmt.Errorf("cannot find the end of the parent")
	}
	// Only entry: leave an empty {} or [].
	return spliceEdit{start: parent.Start + 1, end: pend - 1, selStart: parent.Start}, nil
}

// uniqueKey returns base, or base2, base3… if taken.
func uniqueKey(base string, taken map[string]bool) string {
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		if k := fmt.Sprintf("%s%d", base, i); !taken[k] {
			return k
		}
	}
}

// diffRemap maps offsets between two versions of a document that share a
// prefix and a suffix (any single edit). Used by Undo to keep folds open.
func diffRemap(from, to []byte) func(int) (int, bool) {
	p := 0
	for p < len(from) && p < len(to) && from[p] == to[p] {
		p++
	}
	s := 0
	for s < len(from)-p && s < len(to)-p && from[len(from)-1-s] == to[len(to)-1-s] {
		s++
	}
	cut := len(from) - s
	delta := len(to) - len(from)
	return func(k int) (int, bool) {
		switch {
		case k < p:
			return k, true
		case k >= cut:
			return k + delta, true
		}
		return 0, false
	}
}

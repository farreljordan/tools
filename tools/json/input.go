package json

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/farreljordan/tools/internal/prefs"
)

const (
	validateLimit = 48 << 20
	pasteLimit    = 128 << 20
)

func validate(data []byte) error {
	i := 0
	if len(data) >= 3 && data[0] == 0xef && data[1] == 0xbb && data[2] == 0xbf {
		i = 3
	}
	i = skipSpace(data, i)
	if i >= len(data) {
		return errAt(i, "empty document")
	}
	end, err := validateValue(data, i, 0)
	if err != nil {
		return err
	}
	if j := skipSpace(data, end); j < len(data) {
		return errAt(j, "unexpected data after the top-level value")
	}
	return nil
}

func validateValue(data []byte, i, depth int) (int, error) {
	if depth > 512 {
		return i, errAt(i, "nesting is deeper than 512 levels")
	}
	kind, end, err := valueHeader(data, i)
	if err != nil {
		return i, err
	}
	if !kind.container() {
		return end, nil
	}
	closeCh := kind.closeByte()
	i++ // opening bracket
	i = skipSpace(data, i)
	if i < len(data) && data[i] == closeCh {
		return i + 1, nil
	}
	for {
		if kind == Object {
			if i >= len(data) || data[i] != '"' {
				return i, errAt(i, "expected a quoted object key")
			}
			keyEnd, err := scanString(data, i)
			if err != nil {
				return i, err
			}
			i = skipSpace(data, keyEnd)
			if i >= len(data) || data[i] != ':' {
				return i, errAt(i, "expected ':' after object key")
			}
			i = skipSpace(data, i+1)
		}
		if i >= len(data) {
			return i, errAt(i, "expected a value")
		}
		end, err = validateValue(data, i, depth+1)
		if err != nil {
			return i, err
		}
		i = skipSpace(data, end)
		if i >= len(data) {
			return i, errAt(i, "unterminated %s", kind.String())
		}
		switch data[i] {
		case ',':
			i = skipSpace(data, i+1)
			if i < len(data) && data[i] == closeCh {
				return i, errAt(i, "trailing comma before closing bracket")
			}
		case closeCh:
			return i + 1, nil
		default:
			return i, errAt(i, "expected ',' or '%c'", closeCh)
		}
	}
}

// LineCol converts a byte offset to 1-based line/column plus the line bounds.
func LineCol(data []byte, off int) (line, col, start, end int) {
	if off < 0 {
		off = 0
	}
	if off > len(data) {
		off = len(data)
	}
	// bytes.Count and IndexByte are vectorised: this stays fast on errors
	// deep inside multi-gigabyte files.
	line = 1 + bytes.Count(data[:off], []byte{'\n'})
	start = bytes.LastIndexByte(data[:off], '\n') + 1
	col = off - start + 1
	end = len(data)
	if i := bytes.IndexByte(data[start:], '\n'); i >= 0 {
		end = start + i
	}
	return
}

// normalizePaste accepts normal JSON, a JSON string containing JSON, or raw
// text with escaped quotes/newlines. It returns the JSON tree to display, the
// original escaped form when one was unwrapped, and whether unwrapping was
// needed.
func normalizePaste(raw []byte) (payload []byte, escaped []byte, wasEscaped bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil, false
	}
	// A single JSON string whose contents are themselves JSON.
	if trimmed[0] == '"' {
		if end, err := scanString(trimmed, 0); err == nil && skipSpace(trimmed, end) == len(trimmed) {
			decoded := decodeString(make([]byte, 0, len(trimmed)), trimmed)
			if validate(decoded) == nil {
				return decoded, trimmed, true
			}
		}
	}
	if validate(trimmed) == nil {
		return trimmed, nil, false
	}
	// Raw escaped text from a log: {"a":1} with escaped quotes. Wrapping it in
	// a quoted JSON string lets the normal decoder handle every escape.
	wrapped := make([]byte, 0, len(trimmed)+2)
	wrapped = append(wrapped, '"')
	wrapped = append(wrapped, trimmed...)
	wrapped = append(wrapped, '"')
	if end, err := scanString(wrapped, 0); err == nil && skipSpace(wrapped, end) == len(wrapped) {
		decoded := decodeString(make([]byte, 0, len(wrapped)), wrapped)
		if validate(decoded) == nil {
			return decoded, trimmed, true
		}
	}
	// Shell and log quoting: '{\n  "a": 1}' — wrapped in single quotes (or
	// backticks, or unbalanced double quotes) with \n escapes but raw quotes.
	// The quotes alone may be the problem: '{"a":"x\ny"}' keeps its escapes.
	if inner, ok := stripQuotes(trimmed); ok && validate(inner) == nil {
		return inner, trimmed, true
	}
	if out, changed := unescapeLoose(trimmed); changed && validate(out) == nil {
		return out, trimmed, true
	}
	return trimmed, nil, false
}

// stripQuotes trims space and one pair of matching wrapping quotes.
func stripQuotes(src []byte) ([]byte, bool) {
	s := bytes.TrimSpace(src)
	if len(s) >= 2 {
		switch q := s[0]; q {
		case '\'', '"', '`':
			if s[len(s)-1] == q {
				return bytes.TrimSpace(s[1 : len(s)-1]), true
			}
		}
	}
	return s, false
}

// unescapeLoose strips one pair of wrapping quotes (' " or `) and decodes
// backslash escapes (\n \t \" \\ \uXXXX ...) without requiring the text to
// be a well-formed JSON string. Unknown escapes are kept as written. It
// reports whether anything changed; the result may still be invalid JSON.
func unescapeLoose(src []byte) ([]byte, bool) {
	s, changed := stripQuotes(src)
	if bytes.IndexByte(s, '\\') < 0 {
		return s, changed
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			out = append(out, c)
			continue
		}
		e := s[i+1]
		switch e {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case '"', '\\', '/', '\'', '`':
			out = append(out, e)
		case 'u':
			if i+6 <= len(s) {
				if v, err := strconv.ParseUint(string(s[i+2:i+6]), 16, 32); err == nil {
					r := rune(v)
					// Surrogate pair: \uD83D\uDE00.
					if utf16.IsSurrogate(r) && i+12 <= len(s) && s[i+6] == '\\' && s[i+7] == 'u' {
						if v2, err := strconv.ParseUint(string(s[i+8:i+12]), 16, 32); err == nil {
							if dec := utf16.DecodeRune(r, rune(v2)); dec != utf8.RuneError {
								out = utf8.AppendRune(out, dec)
								i += 11
								changed = true
								continue
							}
						}
					}
					out = utf8.AppendRune(out, r)
					i += 5
					changed = true
					continue
				}
			}
			out = append(out, c, e)
			i++
			continue
		default:
			out = append(out, c, e)
			i++
			continue
		}
		i++
		changed = true
	}
	return out, changed
}

func cacheDir() (string, error) {
	var dir string
	if d := os.Getenv("TOOLS_CONFIG_DIR"); d != "" {
		dir = filepath.Join(d, "paste")
	} else {
		base, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "tools", "paste")
	}
	return dir, os.MkdirAll(dir, 0o755)
}

func libraryDir() (string, error) {
	base, err := prefs.Dir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "library")
	return dir, os.MkdirAll(dir, 0o755)
}

func openPasted(id uint64, raw []byte) (*Document, error) {
	if len(raw) > pasteLimit {
		return nil, &parseError{msg: "clipboard is larger than 128MB"}
	}
	payload, escaped, wasEscaped := normalizePaste(raw)
	if len(payload) == 0 {
		return nil, &parseError{msg: "clipboard is empty"}
	}
	dir, err := cacheDir()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, "paste-*.json")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	if _, err := f.Write(payload); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return nil, err
	}
	d, err := openDocument(id, path)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	d.tempPath = path
	slog.Info("json: pasted", "bytes", len(payload), "unescaped", wasEscaped)
	if wasEscaped {
		// Keep the original for the escaped-source view; cap it so a pathological
		// clipboard cannot double memory.
		if len(escaped) <= 16<<20 {
			d.escapedSource = append([]byte(nil), escaped...)
		}
		d.label = "Pasted (unescaped)"
	} else {
		d.label = "Pasted"
	}
	return d, nil
}

// saveActive writes the current document into the app's own library with an
// atomic replace, so a crash never leaves a half-written file.
func (t *Tool) saveActive(group string) error { return t.saveActiveAs(group, "") }

// saveActiveAs saves into group under name (without .json). An empty name
// keeps the document's existing Library name or derives one from its label.
// The document is then re-mapped from its Library file so the temporary copy
// is released (Windows cannot delete a mapped file).
func (t *Tool) saveActiveAs(group, name string) error {
	d := t.Active()
	if d == nil {
		return &parseError{msg: "no document is open"}
	}
	if d.Size() > 64<<20 {
		return &parseError{msg: "documents over 64MB stay at their original path"}
	}
	dir, err := libraryDir()
	if err != nil {
		return err
	}
	// A folder that already exists is used as named (it may have been made
	// outside the app, with spaces); a new one gets a clean name.
	if !existingLibFolder(dir, group) {
		group = sanitizeFolder(group)
	}
	if group == "" || isDefaultGroup(group) {
		group = libDefault
	}
	groupDir := libFolderDir(dir, group)
	if err := os.MkdirAll(groupDir, 0o755); err != nil {
		return err
	}
	name = sanitizeName(strings.TrimSuffix(strings.TrimSpace(name), ".json"))
	if name == "" {
		if d.libraryPath != "" && d.libraryGroup == group {
			name = strings.TrimSuffix(filepath.Base(d.libraryPath), ".json")
		} else {
			name = suggestName(d)
		}
	}
	final := filepath.Join(groupDir, name+".json")
	tmp, err := os.CreateTemp(groupDir, ".save-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(d.Data()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, final); err != nil {
		return err
	}
	nd, err := openDocument(d.ID, final)
	if err != nil {
		return err
	}
	nd.Name = d.Name
	nd.escapedSource = d.escapedSource
	nd.history = d.history
	nd.escapedView, nd.escapeAt = d.escapedView, d.escapeAt
	nd.diskPath = ""
	nd.libraryPath = final
	nd.libraryGroup = group
	nd.label = name
	d.cacheMu.Lock()
	for k, on := range d.expanded {
		if on {
			nd.expanded[k] = true
		}
	}
	d.cacheMu.Unlock()
	t.mu.Lock()
	for i, x := range t.docs {
		if x == d {
			t.docs[i] = nd
		}
	}
	t.mu.Unlock()
	t.retire(d)
	t.dirty = true
	t.rebuild()
	if t.rawView {
		t.loadRawBuffer(nd)
	}
	if p, err := prefs.Load(); err == nil {
		p.LastSaveFolder = group
		if err := prefs.Save(p); err != nil {
			slog.Warn("settings: save folder", "err", err)
		}
	}
	slog.Info("json: saved", "path", final, "bytes", nd.Size())
	t.invalidate()
	return nil
}

// suggestName proposes a readable Library file name for a document.
func suggestName(d *Document) string {
	base := d.label
	if d.libraryPath != "" {
		base = strings.TrimSuffix(filepath.Base(d.libraryPath), ".json")
	} else if d.diskPath != "" {
		base = strings.TrimSuffix(filepath.Base(d.diskPath), filepath.Ext(d.diskPath))
	}
	switch base {
	case "", "Pasted", "Pasted (unescaped)", "Untitled", "Unescaped":
		base = "json-" + time.Now().Format("2006-01-02-1504")
	}
	return sanitizeName(base)
}

// existingLibFolder reports whether group names a folder that exists inside
// the library (never outside it).
func existingLibFolder(dir, group string) bool {
	if group == "" || isDefaultGroup(group) {
		return false
	}
	for _, seg := range strings.Split(group, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `\:`) {
			return false
		}
	}
	st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(group)))
	return err == nil && st.IsDir()
}

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func (t *Tool) openLibraryFile(path, group string, mod time.Time) error {
	t.mu.Lock()
	id := t.nextID
	t.nextID++
	t.mu.Unlock()
	d, err := openDocument(id, path)
	if err != nil {
		return err
	}
	d.libraryPath = path
	d.libraryGroup = group
	d.label = strings.TrimSuffix(filepath.Base(path), ".json")
	_ = mod
	t.addDocument(d)
	return nil
}

func parseOff(err error) (int, string) {
	if pe, ok := err.(*parseError); ok {
		return pe.off, pe.msg
	}
	return 0, err.Error()
}

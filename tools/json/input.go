package json

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	line = 1
	start = 0
	for i := 0; i < off; i++ {
		if data[i] == '\n' {
			line++
			start = i + 1
		}
	}
	col = off - start + 1
	end = start
	for end < len(data) && data[end] != '\n' {
		end++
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
	return trimmed, nil, false
}

func cacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "tools", "paste")
	return dir, os.MkdirAll(dir, 0o755)
}

func libraryDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "tools", "library")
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
func (t *Tool) saveActive(group string) error {
	d := t.Active()
	if d == nil {
		return &parseError{msg: "no document is open"}
	}
	if d.Size() > 64<<20 {
		return &parseError{msg: "documents over 64MB stay at their original path"}
	}
	group = sanitizeName(group)
	if group == "" {
		group = "Root"
	}
	dir, err := libraryDir()
	if err != nil {
		return err
	}
	groupDir := dir
	if group != "Root" {
		groupDir = filepath.Join(dir, group)
	}
	if err := os.MkdirAll(groupDir, 0o755); err != nil {
		return err
	}
	name := ""
	if d.libraryPath != "" && d.libraryGroup == group {
		name = filepath.Base(d.libraryPath)
	} else {
		base := strings.TrimSuffix(d.Name, filepath.Ext(d.Name))
		if base == "" || strings.HasPrefix(base, "paste-") || strings.HasPrefix(base, "json-") {
			base = "json"
		}
		name = fmt.Sprintf("%s-%s.json", sanitizeName(base), time.Now().Format("20060102-150405"))
	}
	final := filepath.Join(groupDir, name)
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
	d.libraryPath = final
	d.libraryGroup = group
	d.Path = final
	d.tempPath = ""
	d.label = group + " · " + time.Now().Format("15:04")
	if p, err := prefs.Load(); err == nil {
		p.LastSaveFolder = group
		if err := prefs.Save(p); err != nil {
			slog.Warn("settings: save folder", "err", err)
		}
	}
	slog.Info("json: saved", "path", final, "bytes", len(d.data))
	t.copyNote = "Saved to " + group
	t.copyAt = time.Now()
	t.invalidate()
	return nil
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
	d.label = group + " · " + mod.Format("Jan 2 15:04")
	t.addDocument(d)
	return nil
}

func parseOff(err error) (int, string) {
	if pe, ok := err.(*parseError); ok {
		return pe.off, pe.msg
	}
	return 0, err.Error()
}

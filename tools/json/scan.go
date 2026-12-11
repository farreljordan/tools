package json

import (
	"bytes"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind is the JSON value kind.
type Kind uint8

const (
	Null Kind = iota
	Bool
	Number
	String
	Object
	Array
)

func (k Kind) String() string {
	switch k {
	case Null:
		return "null"
	case Bool:
		return "boolean"
	case Number:
		return "number"
	case String:
		return "string"
	case Object:
		return "object"
	case Array:
		return "array"
	}
	return "unknown"
}

func (k Kind) container() bool { return k == Object || k == Array }

func (k Kind) closeByte() byte {
	if k == Object {
		return '}'
	}
	return ']'
}

// Node is a lazy reference into the mapped document. End is zero for a
// container whose closing bracket has not been located yet.
type Node struct {
	Start    int
	End      int
	KeyStart int
	KeyEnd   int
	Kind     Kind
	Depth    int
	Index    int
}

func (n Node) Size() int {
	if n.End > n.Start {
		return n.End - n.Start
	}
	return 0
}

type parseError struct {
	off int
	msg string
}

func (e *parseError) Error() string { return fmt.Sprintf("JSON error at byte %d: %s", e.off, e.msg) }

func errAt(off int, f string, args ...any) error {
	return &parseError{off: off, msg: fmt.Sprintf(f, args...)}
}

func skipSpace(b []byte, i int) int {
	for i < len(b) {
		switch b[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func isDelimiter(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', ',', ']', '}':
		return true
	}
	return false
}

// scanString returns the offset just past the closing quote.
func scanString(b []byte, i int) (int, error) {
	if i >= len(b) || b[i] != '"' {
		return i, errAt(i, "expected string")
	}
	i++
	for i < len(b) {
		c := b[i]
		switch {
		case c == '"':
			return i + 1, nil
		case c == '\\':
			i++
			if i >= len(b) {
				return i, errAt(i, "unterminated escape")
			}
			switch b[i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				i++
			case 'u':
				if i+4 >= len(b) {
					return i, errAt(i, "short unicode escape")
				}
				for j := 1; j <= 4; j++ {
					if !isHex(b[i+j]) {
						return i, errAt(i, "invalid unicode escape")
					}
				}
				i += 5
			default:
				return i, errAt(i, "invalid escape")
			}
		case c < 0x20:
			return i, errAt(i, "raw control character in string")
		default:
			i++
		}
	}
	return i, errAt(i, "unterminated string")
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexVal(c byte) rune {
	switch {
	case c >= '0' && c <= '9':
		return rune(c - '0')
	case c >= 'a' && c <= 'f':
		return rune(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return rune(c-'A') + 10
	}
	return 0
}

// valueHeader classifies a value without walking into a container. For
// scalars End is the end offset; for objects and arrays End is zero.
func valueHeader(b []byte, i int) (Kind, int, error) {
	if i >= len(b) {
		return Null, i, errAt(i, "unexpected end of file")
	}
	switch c := b[i]; {
	case c == '{':
		return Object, 0, nil
	case c == '[':
		return Array, 0, nil
	case c == '"':
		end, err := scanString(b, i)
		return String, end, err
	case c == 't':
		if i+4 <= len(b) && string(b[i:i+4]) == "true" {
			return Bool, i + 4, nil
		}
		return Null, i, errAt(i, "invalid literal")
	case c == 'f':
		if i+5 <= len(b) && string(b[i:i+5]) == "false" {
			return Bool, i + 5, nil
		}
		return Null, i, errAt(i, "invalid literal")
	case c == 'n':
		if i+4 <= len(b) && string(b[i:i+4]) == "null" {
			return Null, i + 4, nil
		}
		return Null, i, errAt(i, "invalid literal")
	case c == '-' || (c >= '0' && c <= '9'):
		end, err := scanNumber(b, i)
		return Number, end, err
	}
	return Null, i, errAt(i, "expected a JSON value, found %q", b[i])
}

func scanNumber(b []byte, i int) (int, error) {
	start := i
	if i < len(b) && b[i] == '-' {
		i++
	}
	if i >= len(b) {
		return i, errAt(start, "short number")
	}
	if b[i] == '0' {
		i++
	} else if b[i] >= '1' && b[i] <= '9' {
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	} else {
		return i, errAt(start, "invalid number")
	}
	if i < len(b) && b[i] == '.' {
		i++
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return i, errAt(start, "invalid fraction")
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			i++
		}
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return i, errAt(start, "invalid exponent")
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	if i < len(b) && !isDelimiter(b[i]) {
		return i, errAt(i, "invalid number")
	}
	return i, nil
}

// skipComposite walks an object or array to its matching close. It only
// understands strings and bracket depth, which is all lazy indexing needs.
func skipComposite(b []byte, i int) (int, error) {
	start := i
	if i >= len(b) || (b[i] != '{' && b[i] != '[') {
		return i, errAt(i, "expected object or array")
	}
	depth := 0
	for i < len(b) {
		switch b[i] {
		case '"':
			end, err := scanString(b, i)
			if err != nil {
				return i, err
			}
			i = end
			continue
		case '{', '[':
			depth++
			i++
		case '}', ']':
			depth--
			i++
			if depth == 0 {
				return i, nil
			}
			if depth < 0 {
				return i, errAt(i-1, "unbalanced bracket")
			}
		default:
			i++
		}
	}
	return i, errAt(start, "unterminated container")
}

// skipValue returns the end of any value.
func skipValue(b []byte, i int) (int, error) {
	k, end, err := valueHeader(b, i)
	if err != nil {
		return i, err
	}
	if k.container() {
		return skipComposite(b, i)
	}
	return end, nil
}

// decodeString appends the decoded content of a raw JSON string token to dst.
// raw must include the surrounding quotes.
func decodeString(dst []byte, raw []byte) []byte {
	if len(raw) < 2 {
		return dst
	}
	for i := 1; i < len(raw)-1; {
		c := raw[i]
		if c != '\\' {
			dst = append(dst, c)
			i++
			continue
		}
		i++
		if i >= len(raw)-1 {
			break
		}
		switch raw[i] {
		case '"':
			dst = append(dst, '"')
			i++
		case '\\':
			dst = append(dst, '\\')
			i++
		case '/':
			dst = append(dst, '/')
			i++
		case 'b':
			dst = append(dst, '\b')
			i++
		case 'f':
			dst = append(dst, '\f')
			i++
		case 'n':
			dst = append(dst, '\n')
			i++
		case 'r':
			dst = append(dst, '\r')
			i++
		case 't':
			dst = append(dst, '\t')
			i++
		case 'u':
			if i+4 >= len(raw) {
				i = len(raw)
				continue
			}
			r := hexVal(raw[i+1])<<12 | hexVal(raw[i+2])<<8 | hexVal(raw[i+3])<<4 | hexVal(raw[i+4])
			i += 5
			if utf16.IsSurrogate(r) {
				if i+5 < len(raw) && raw[i] == '\\' && raw[i+1] == 'u' {
					r2 := hexVal(raw[i+2])<<12 | hexVal(raw[i+3])<<8 | hexVal(raw[i+4])<<4 | hexVal(raw[i+5])
					if combined := utf16.DecodeRune(r, r2); combined != utf8.RuneError {
						dst = utf8.AppendRune(dst, combined)
						i += 6
						continue
					}
				}
				r = utf8.RuneError
			}
			dst = utf8.AppendRune(dst, r)
		default:
			dst = append(dst, raw[i])
			i++
		}
	}
	return dst
}

func decodeStringString(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	// Fast path: no escapes.
	content := raw[1 : len(raw)-1]
	escaped := false
	for _, c := range content {
		if c == '\\' {
			escaped = true
			break
		}
	}
	if !escaped {
		return string(content)
	}
	return string(decodeString(make([]byte, 0, len(content)), raw))
}

// skipStringFast finds the closing quote with bytes.IndexByte, which lets a
// full-file search skip string bodies at memory speed. It does not validate
// control characters; strict parsing still uses scanString.
func skipStringFast(b []byte, i int) (int, error) {
	if i >= len(b) || b[i] != '"' {
		return i, errAt(i, "expected string")
	}
	i++
	for i < len(b) {
		j := bytes.IndexByte(b[i:], '"')
		if j < 0 {
			return len(b), errAt(i, "unterminated string")
		}
		q := i + j
		backslashes := 0
		for k := q - 1; k >= i && b[k] == '\\'; k-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return q + 1, nil
		}
		i = q + 1
	}
	return i, errAt(i, "unterminated string")
}

func valueHeaderFast(b []byte, i int) (Kind, int, error) {
	if i < len(b) && b[i] == '"' {
		end, err := skipStringFast(b, i)
		return String, end, err
	}
	return valueHeader(b, i)
}

// compositeEndWithin locates a container close without walking past limit
// bytes. A false result means "unknown"; callers keep the node lazy.
func compositeEndWithin(b []byte, i, limit int) (int, bool) {
	if i >= len(b) {
		return 0, false
	}
	stop := i + limit
	if stop > len(b) {
		stop = len(b)
	}
	depth := 0
	for i < stop {
		switch b[i] {
		case '"':
			end, err := scanString(b, i)
			if err != nil {
				return 0, false
			}
			i = end
			continue
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
		i++
	}
	return 0, false
}

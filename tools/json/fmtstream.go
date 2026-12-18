package json

import (
	"bytes"
	"errors"
	"io"
)

// formatTo writes src, which must be valid JSON, pretty-printed with a
// two-space indent (like json.Indent) or minified (like json.Compact),
// streaming straight to w so the output never has to fit in memory.
// String contents are copied byte for byte.
func formatTo(w io.Writer, src []byte, pretty bool) error {
	const chunk = 64 << 10
	buf := make([]byte, 0, chunk)
	var werr error
	flush := func() {
		if werr == nil && len(buf) > 0 {
			_, werr = w.Write(buf)
		}
		buf = buf[:0]
	}
	put := func(b ...byte) {
		buf = append(buf, b...)
		if len(buf) >= chunk {
			flush()
		}
	}
	putSlice := func(b []byte) {
		if len(b) > chunk {
			flush()
			if werr == nil {
				_, werr = w.Write(b)
			}
			return
		}
		put(b...)
	}
	newline := func(depth int) {
		put('\n')
		for k := 0; k < depth; k++ {
			put(' ', ' ')
		}
	}

	i := 0
	if len(src) >= 3 && src[0] == 0xef && src[1] == 0xbb && src[2] == 0xbf {
		i = 3 // byte order mark
	}
	depth := 0
	for i < len(src) && werr == nil {
		switch c := src[i]; c {
		case ' ', '\t', '\n', '\r':
			i++
		case '"':
			end, err := skipStringFast(src, i)
			if err != nil {
				return err
			}
			putSlice(src[i:end])
			i = end
		case '{', '[':
			close := byte('}')
			if c == '[' {
				close = ']'
			}
			if j := skipSpace(src, i+1); j < len(src) && src[j] == close {
				put(c, close) // empty: {} or []
				i = j + 1
				continue
			}
			put(c)
			depth++
			if pretty {
				newline(depth)
			}
			i++
		case '}', ']':
			depth--
			if pretty {
				newline(depth)
			}
			put(c)
			i++
		case ',':
			put(',')
			if pretty {
				newline(depth)
			}
			i++
		case ':':
			put(':')
			if pretty {
				put(' ')
			}
			i++
		default: // number, true, false, null
			j := i
			for j < len(src) && !isJSONDelim(src[j]) {
				j++
			}
			putSlice(src[i:j])
			i = j
		}
	}
	flush()
	return werr
}

func isJSONDelim(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', ',', ':', '{', '}', '[', ']', '"':
		return true
	}
	return false
}

// errUnchanged is returned by a version writer whose output would equal the
// current bytes: nothing is replaced and no Undo step is recorded.
var errUnchanged = errors.New("unchanged")

// sameWriter passes writes on to w while checking whether the output is
// byte-for-byte equal to src.
type sameWriter struct {
	w    io.Writer
	src  []byte
	off  int
	same bool
}

func newSameWriter(w io.Writer, src []byte) *sameWriter {
	return &sameWriter{w: w, src: src, same: true}
}

func (s *sameWriter) Write(p []byte) (int, error) {
	if s.same {
		end := s.off + len(p)
		if end > len(s.src) || !bytes.Equal(s.src[s.off:end], p) {
			s.same = false
		}
	}
	s.off += len(p)
	return s.w.Write(p)
}

// equal reports whether everything written equals src.
func (s *sameWriter) equal() bool { return s.same && s.off == len(s.src) }

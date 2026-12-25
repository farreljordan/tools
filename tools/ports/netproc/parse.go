package netproc

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
)

// The readers for what macOS reports. They are plain text handling, kept out
// of the darwin file so their tests run everywhere.

// parseLsof reads `lsof -Fpcn`: one field per line, a p line starts a process
// and an n line is one of its sockets.
func parseLsof(b []byte) []Listener {
	var out []Listener
	var p Proc
	for _, line := range strings.Split(string(b), "\n") {
		if line == "" {
			continue
		}
		val := line[1:]
		switch line[0] {
		case 'p':
			p = Proc{}
			p.PID, _ = strconv.Atoi(val)
		case 'c':
			p.Exe = unescape(val)
		case 'n':
			i := strings.LastIndexByte(val, ':')
			if i < 0 || p.PID == 0 {
				continue
			}
			port, err := strconv.Atoi(val[i+1:])
			if err != nil {
				continue
			}
			out = append(out, Listener{Port: port, Local: isLocal(strings.Trim(val[:i], "[]")), Proc: p})
		}
	}
	return out
}

// unescape undoes lsof's \x20 for spaces and other bytes in names.
func unescape(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if n, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				out = append(out, byte(n))
				i += 3
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

// parseNetstat reads the listening rows of `netstat -an -p tcp`, where the
// port follows the last dot: *.8080, 127.0.0.1.8080, ::1.8080.
func parseNetstat(b []byte) []Listener {
	var out []Listener
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || !strings.HasPrefix(f[0], "tcp") || f[5] != "LISTEN" {
			continue
		}
		i := strings.LastIndexByte(f[3], '.')
		if i < 0 {
			continue
		}
		if port, err := strconv.Atoi(f[3][i+1:]); err == nil {
			out = append(out, Listener{Port: port, Local: isLocal(f[3][:i])})
		}
	}
	return out
}

// parseProcArgs reads the kern.procargs2 block: the argument count, the
// program's path, padding, then the arguments. The environment follows and is
// never read.
func parseProcArgs(b []byte) (exe string, args []string) {
	if len(b) < 4 {
		return "", nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	path, rest, ok := bytes.Cut(b[4:], []byte{0})
	if !ok {
		return "", nil
	}
	rest = bytes.TrimLeft(rest, "\x00")
	for ; n > 0; n-- {
		var a []byte
		if a, rest, ok = bytes.Cut(rest, []byte{0}); !ok {
			break
		}
		args = append(args, string(a))
	}
	return string(path), args
}

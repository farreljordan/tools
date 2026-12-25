package netproc

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Graceful reports whether stopping without force lets a process finish up.
const Graceful = true

const systemPID = 1

// Reserved reports whether the system keeps apps off a port nobody has.
func Reserved(int) bool { return false }

type socket struct {
	Listener
	uid string
}

func list() ([]Listener, error) {
	socks := map[string]socket{} // by inode
	for i, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(name)
		if err != nil {
			if i == 1 { // IPv6 may be switched off
				continue
			}
			return nil, err
		}
		err = readTable(f, socks)
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	var out []Listener
	seen := map[string]bool{}
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		var p Proc
		dir := "/proc/" + d.Name() + "/fd"
		f, err := os.Open(dir)
		if err != nil {
			continue // another user's process, or it just ended
		}
		fds, _ := f.Readdirnames(-1)
		f.Close()
		for _, fd := range fds {
			to, err := os.Readlink(dir + "/" + fd)
			if err != nil || !strings.HasPrefix(to, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(to[len("socket:["):], "]")
			s, ok := socks[inode]
			if !ok {
				continue
			}
			if p.PID == 0 {
				if p, ok = read(pid); !ok {
					break
				}
			}
			seen[inode] = true
			s.Proc = p
			out = append(out, s.Listener)
		}
	}
	names := map[string]string{}
	for inode, s := range socks {
		if seen[inode] {
			continue
		}
		if _, ok := names[s.uid]; !ok {
			names[s.uid] = "user " + s.uid
			if u, err := user.LookupId(s.uid); err == nil {
				names[s.uid] = u.Username
			}
		}
		s.User = names[s.uid]
		out = append(out, s.Listener)
	}
	return out, nil
}

// readTable adds the listening sockets of a /proc/net/tcp table.
func readTable(r io.Reader, into map[string]socket) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || f[3] != "0A" { // 0A is LISTEN
			continue
		}
		host, port, _ := strings.Cut(f[1], ":")
		n, err := strconv.ParseUint(port, 16, 16)
		raw, err2 := hex.DecodeString(host)
		if err != nil || err2 != nil || len(raw)%4 != 0 {
			continue
		}
		for i := 0; i < len(raw); i += 4 { // each word is in host order
			binary.NativeEndian.PutUint32(raw[i:], binary.BigEndian.Uint32(raw[i:]))
		}
		a, ok := netip.AddrFromSlice(raw)
		if !ok {
			continue
		}
		into[f[9]] = socket{Listener{Port: int(n), Local: isLocal(a.String())}, f[7]}
	}
	return sc.Err()
}

// read describes a running process. It is false once the process has ended.
func read(pid int) (Proc, bool) {
	dir := "/proc/" + strconv.Itoa(pid)
	b, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return Proc{}, false
	}
	// pid (name) state ppid …; the name may hold spaces and brackets.
	open, end := bytes.IndexByte(b, '('), bytes.LastIndexByte(b, ')')
	if open < 0 || end < open {
		return Proc{}, false
	}
	f := strings.Fields(string(b[end+1:]))
	if len(f) < 20 || f[0] == "Z" || f[0] == "X" {
		return Proc{}, false
	}
	p := Proc{PID: pid, Exe: string(b[open+1 : end])}
	p.PPID, _ = strconv.Atoi(f[1])
	p.Start, _ = strconv.ParseUint(f[19], 10, 64)
	if cmd, err := os.ReadFile(dir + "/cmdline"); err == nil && len(cmd) > 0 {
		p.Args = strings.Split(strings.TrimRight(string(cmd), "\x00"), "\x00")
	}
	// The kernel cuts names at 15 bytes, and threads can rename themselves.
	if exe, err := os.Readlink(dir + "/exe"); err == nil {
		p.Exe = strings.TrimSuffix(filepath.Base(exe), " (deleted)")
	}
	return p, true
}

func alive(p Proc) bool {
	q, ok := read(p.PID)
	return ok && q.Same(p)
}

func end(p Proc, force bool) error {
	sig := unix.SIGTERM
	if force {
		sig = unix.SIGKILL
	}
	// A pidfd keeps pointing at one process even if its id is reused, so
	// what is checked is what gets the signal.
	fd, err := unix.PidfdOpen(p.PID, 0)
	if err == nil {
		defer unix.Close(fd)
	}
	if !alive(p) {
		return ErrChanged
	}
	if err == nil {
		err = unix.PidfdSendSignal(fd, sig, nil, 0)
	}
	if errors.Is(err, unix.ENOSYS) { // before Linux 5.3
		err = unix.Kill(p.PID, sig)
	}
	switch {
	case errors.Is(err, unix.ESRCH):
		return nil // it ended by itself in between
	case errors.Is(err, unix.EPERM):
		return ErrDenied
	}
	return err
}

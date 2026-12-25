// Package netproc finds which process listens on each TCP port and stops one
// safely. Each platform has its own way to look; this file holds the rest.
package netproc

import (
	"cmp"
	"errors"
	"net/netip"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// Proc is one running process. PID and Start together identify it: a process
// id is reused after its process ends, a pair is not.
type Proc struct {
	PID   int
	Start uint64 // when it started, in the platform's own unit; 0 is unknown
	PPID  int
	Exe   string   // program name, e.g. java
	Args  []string // command line; may be empty
}

// Same reports whether two readings are of the same process.
func (p Proc) Same(q Proc) bool { return p.Start != 0 && p.PID == q.PID && p.Start == q.Start }

// Listener is one process accepting TCP connections on one port.
type Listener struct {
	Port  int
	Local bool // only this computer can connect
	Proc  Proc // PID is 0 when the system does not say who it is
	User  string
}

var (
	// ErrChanged means the process no longer is what the caller saw, so
	// nothing was stopped.
	ErrChanged = errors.New("the process has changed")
	// ErrDenied means this user may not stop the process.
	ErrDenied = errors.New("no permission to stop the process")
	// ErrRunning means the process was asked to close and has not yet.
	ErrRunning = errors.New("the process is still running")
)

// List returns every TCP listener, ordered by port.
func List() ([]Listener, error) {
	found, err := list()
	if err != nil {
		return nil, err
	}
	return tidy(found), nil
}

// tidy merges the sockets one process has on a port (IPv4 and IPv6), leaves
// out workers whose parent holds the same port, and sorts.
func tidy(in []Listener) []Listener {
	type id struct{ port, pid int }
	at := map[id]int{}
	var out []Listener
	for _, l := range in {
		k := id{l.Port, l.Proc.PID}
		if i, ok := at[k]; ok {
			out[i].Local = out[i].Local && l.Local
			continue
		}
		at[k] = len(out)
		out = append(out, l)
	}
	out = slices.DeleteFunc(out, func(l Listener) bool {
		_, parentToo := at[id{l.Port, l.Proc.PPID}]
		return parentToo && l.Proc.PID != 0 && l.Proc.PPID != 0 && l.Proc.PPID != l.Proc.PID
	})
	slices.SortFunc(out, func(a, b Listener) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Proc.PID, b.Proc.PID))
	})
	return out
}

// CanStop reports whether stopping l may be offered at all: it must be
// identified, and be neither this app nor the system itself.
func (l Listener) CanStop() bool {
	return l.Proc.Start != 0 && l.Proc.PID > systemPID && l.Proc.PID != os.Getpid()
}

// Stop ends the process l was read from and waits until it is gone. It looks
// again first: if that process has ended, its id now belongs to another, or
// it no longer has the port, nothing is stopped and Stop returns ErrChanged.
// Without force the process is asked to close (see Graceful); if it has not
// after wait, Stop returns ErrRunning.
func Stop(l Listener, force bool, wait time.Duration) error {
	if !l.CanStop() {
		return ErrDenied
	}
	now, err := List()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(now, func(n Listener) bool { return n.Port == l.Port && n.Proc.Same(l.Proc) }) {
		return ErrChanged
	}
	if err := end(l.Proc, force); err != nil {
		return err
	}
	for until := time.Now().Add(wait); alive(l.Proc); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(until) {
			return ErrRunning
		}
	}
	return nil
}

func isLocal(addr string) bool {
	addr, _, _ = strings.Cut(addr, "%")
	a, err := netip.ParseAddr(addr)
	return err == nil && a.Unmap().IsLoopback()
}

// valued are java options whose value is the next argument.
var valued = map[string]bool{
	"-cp": true, "-classpath": true, "--class-path": true, "-p": true, "--module-path": true,
	"--upgrade-module-path": true, "--add-modules": true, "--limit-modules": true, "--add-reads": true,
	"--add-exports": true, "--add-opens": true, "--patch-module": true, "--source": true,
}

// Title is the name to show: what a runtime runs (the jar, main class or
// script) rather than the runtime, since ten rows of "java" say nothing. via
// is the runtime then, and empty otherwise.
func (p Proc) Title() (name, via string) {
	exe := p.Exe
	if len(exe) > 4 && strings.EqualFold(exe[len(exe)-4:], ".exe") {
		exe = exe[:len(exe)-4]
	}
	var run string
	switch rt := strings.TrimRight(strings.ToLower(exe), "0123456789.w"); rt {
	case "java":
		run = javaMain(p.Args)
	case "node", "python", "ruby", "php", "bun", "deno":
		run = script(p.Args, rt == "python")
	}
	if run == "" {
		return exe, ""
	}
	return run, exe
}

func javaMain(args []string) string {
	for i := 1; i < len(args); i++ {
		a := args[i]
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case a == "-jar":
			return base(next)
		case a == "-m" || a == "--module":
			return lastPart(next)
		case valued[a]:
			i++
		case a == "" || a[0] == '-' || a[0] == '@':
		case strings.HasSuffix(a, ".java"):
			return base(a)
		default:
			return lastPart(a)
		}
	}
	return ""
}

func script(args []string, python bool) string {
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case python && a == "-m" && i+1 < len(args):
			return args[i+1]
		case a == "-c" || a == "-e" || a == "-p" || a == "--eval" || a == "--print":
			return "" // the next argument is code, not a name
		case a == "-r" || a == "--require" || a == "--import" || a == "-W" || a == "-X":
			i++
		case a == "" || a[0] == '-':
		default:
			return base(a)
		}
	}
	return ""
}

// base is the last element of a path written with either kind of slash.
func base(p string) string {
	if p == "" {
		return ""
	}
	return path.Base(strings.ReplaceAll(p, `\`, "/"))
}

// lastPart turns com.acme.orders.OrderApplication into OrderApplication.
func lastPart(class string) string {
	return class[strings.LastIndexAny(class, "./")+1:]
}

// Containers reports whether p publishes container ports, so ending it takes
// down more than the one app behind the port.
func (p Proc) Containers() bool {
	n := strings.ToLower(p.Exe)
	return strings.Contains(n, "docker") || strings.HasPrefix(n, "orbstack") ||
		strings.HasPrefix(n, "vpnkit") || strings.HasPrefix(n, "rancher") || strings.HasPrefix(n, "wslrelay")
}

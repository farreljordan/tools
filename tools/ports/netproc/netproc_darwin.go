package netproc

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// Graceful reports whether stopping without force lets a process finish up.
const Graceful = true

const systemPID = 1

// Reserved reports whether the system keeps apps off a port nobody has.
func Reserved(int) bool { return false }

func list() ([]Listener, error) {
	// netstat knows every port but not reliably whose it is; lsof knows whose,
	// but only for this user's processes. Both come with macOS.
	ports, err := run("/usr/sbin/netstat", "-an", "-p", "tcp")
	if err != nil {
		return nil, err
	}
	mine, err := run("/usr/sbin/lsof", "-nPw", "+c0", "-iTCP", "-sTCP:LISTEN", "-Fpcn")
	var status *exec.ExitError
	if err != nil && !errors.As(err, &status) { // it exits 1 when it finds nothing
		return nil, err
	}
	out := parseLsof(mine)
	seen := map[int]bool{}
	procs := map[int]Proc{}
	for i := range out {
		l := &out[i]
		seen[l.Port] = true
		p, ok := procs[l.Proc.PID]
		if !ok {
			p = l.Proc
			if q, ok := read(p.PID); ok {
				p.PPID, p.Start = q.PPID, q.Start
			}
			if b, err := unix.SysctlRaw("kern.procargs2", p.PID); err == nil {
				if exe, args := parseProcArgs(b); exe != "" {
					p.Exe, p.Args = base(exe), args
				}
			}
			procs[p.PID] = p
		}
		l.Proc = p
	}
	for _, l := range parseNetstat(ports) {
		if !seen[l.Port] {
			out = append(out, l)
		}
	}
	return out, nil
}

func run(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"LC_ALL=C"}
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s took too long", base(name))
	}
	return b, err
}

// read identifies a running process. It is false once the process has ended.
func read(pid int) (Proc, bool) {
	const zombie = 5 // SZOMB in sys/proc.h
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(k.Proc.P_pid) != pid || k.Proc.P_stat == zombie {
		return Proc{}, false
	}
	t := k.Proc.P_starttime
	return Proc{PID: pid, PPID: int(k.Eproc.Ppid), Start: uint64(t.Sec)*1e6 + uint64(t.Usec)}, true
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
	// macOS has no handle to a process, so check right before the signal.
	if !alive(p) {
		return ErrChanged
	}
	err := unix.Kill(p.PID, sig)
	switch {
	case errors.Is(err, unix.ESRCH):
		return nil // it ended by itself in between
	case errors.Is(err, unix.EPERM):
		return ErrDenied
	}
	return err
}

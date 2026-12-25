package netproc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Graceful reports whether stopping without force lets a process finish up.
// Windows has no such request for programs without a window, and most servers
// are, so every stop here is immediate.
const Graceful = false

// The first ids belong to Windows itself (0 is idle, 4 is System).
const systemPID = 4

var extendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// Reserved reports whether the system keeps apps off a port nobody has:
// Hyper-V, WSL and Docker set whole ranges aside, and an app that wants such
// a port fails to start although no process is using it.
func Reserved(port int) bool {
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		l.Close()
	}
	return errors.Is(err, windows.WSAEACCES)
}

func list() ([]Listener, error) {
	names, err := snapshot()
	if err != nil {
		return nil, err
	}
	var out []Listener
	procs := map[int]Proc{}
	for _, t := range []struct{ family, row, port, pid, addr int }{
		// MIB_TCPROW_OWNER_PID and MIB_TCP6ROW_OWNER_PID.
		{windows.AF_INET, 24, 8, 20, 4},
		{windows.AF_INET6, 56, 20, 52, 16},
	} {
		b, err := table(t.family)
		if err != nil {
			if t.family == windows.AF_INET6 {
				continue // IPv6 may be switched off
			}
			return nil, err
		}
		if len(b) < 4 {
			continue
		}
		n := int(binary.LittleEndian.Uint32(b))
		for b = b[4:]; n > 0 && len(b) >= t.row; n, b = n-1, b[t.row:] {
			at := 0
			if t.family == windows.AF_INET {
				at = 4
			}
			a, _ := netip.AddrFromSlice(b[at : at+t.addr])
			pid := int(binary.LittleEndian.Uint32(b[t.pid:]))
			p, ok := procs[pid]
			if !ok {
				p = describe(names[pid], pid)
				procs[pid] = p
			}
			out = append(out, Listener{Port: int(binary.BigEndian.Uint16(b[t.port:])), Local: isLocal(a.String()), Proc: p})
		}
	}
	return out, nil
}

// table returns the listening sockets of one address family with their owners.
func table(family int) ([]byte, error) {
	const ownerPIDListener = 3 // TCP_TABLE_OWNER_PID_LISTENER
	size := uint32(16 << 10)
	for range 8 { // it can grow between two calls
		b := make([]byte, size)
		r, _, _ := extendedTCPTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), ownerPIDListener, 0)
		switch windows.Errno(r) {
		case 0:
			return b, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4 << 10
		default:
			return nil, windows.Errno(r)
		}
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

// snapshot names every process, including those this user may not open.
func snapshot() (map[int]Proc, error) {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	out := map[int]Proc{}
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(h, &e); err == nil; err = windows.Process32Next(h, &e) {
		out[int(e.ProcessID)] = Proc{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Exe: windows.UTF16ToString(e.ExeFile[:])}
	}
	return out, nil
}

// describe adds the start time and command line, where they may be read.
func describe(p Proc, pid int) Proc {
	p.PID = pid
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return p
	}
	defer windows.CloseHandle(h)
	p.Start = started(h)
	b := make([]byte, 80<<10) // a command line is at most 32767 characters
	var n uint32
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&b[0]), uint32(len(b)), &n) == nil {
		line := (*windows.NTUnicodeString)(unsafe.Pointer(&b[0])).String()
		p.Args, _ = windows.DecomposeCommandLine(line)
	}
	return p
}

func started(h windows.Handle) uint64 {
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	return uint64(c.HighDateTime)<<32 | uint64(c.LowDateTime)
}

// ended reports whether the process behind h has exited; the handle itself
// stays valid after that.
func ended(h windows.Handle) bool {
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == windows.WAIT_OBJECT_0
}

func alive(p Proc) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(p.PID))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)
	return started(h) == p.Start && !ended(h)
}

func end(p Proc, _ bool) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(p.PID))
	switch {
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return ErrDenied
	case errors.Is(err, windows.ERROR_INVALID_PARAMETER):
		return ErrChanged // no such process
	case err != nil:
		return err
	}
	defer windows.CloseHandle(h)
	// The handle keeps pointing at one process even if its id is reused, so
	// what is checked is what gets ended.
	if started(h) != p.Start || ended(h) {
		return ErrChanged
	}
	if err := windows.TerminateProcess(h, 1); err != nil && !ended(h) {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return ErrDenied
		}
		return err
	}
	return nil
}

//go:build windows

package json

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procMapView     = kernel32.NewProc("MapViewOfFile")
	procUnmapView   = kernel32.NewProc("UnmapViewOfFile")
	procVirtualFree = kernel32.NewProc("VirtualUnlock")
)

type mapping struct {
	data []byte
}

func mapFile(f *os.File, size int) (*mapping, error) {
	if size == 0 {
		return &mapping{}, nil
	}
	h, err := syscall.CreateFileMapping(syscall.Handle(f.Fd()), nil, syscall.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	addr, _, err := procMapView.Call(uintptr(h), syscall.FILE_MAP_READ, 0, 0, uintptr(size))
	syscall.CloseHandle(h)
	if addr == 0 {
		return nil, err
	}
	return &mapping{data: unsafe.Slice((*byte)(unsafe.Pointer(addr)), size)}, nil
}

func (m *mapping) bytes() []byte { return m.data }

func (m *mapping) close() error {
	if len(m.data) == 0 {
		return nil
	}
	procUnmapView.Call(uintptr(unsafe.Pointer(&m.data[0])))
	m.data = nil
	return nil
}

// Windows has no madvise equivalent; the working set is trimmed by the OS.
// Unlock the pages so the memory manager may discard them sooner.
func (m *mapping) drop(from, to int) {
	if len(m.data) == 0 {
		return
	}
	if to > len(m.data) {
		to = len(m.data)
	}
	page := uintptr(4096)
	start := (uintptr(unsafe.Pointer(&m.data[0])) + uintptr(from)) &^ (page - 1)
	end := uintptr(unsafe.Pointer(&m.data[0])) + uintptr(to)
	if end > start {
		procVirtualFree.Call(start, end-start)
	}
}

//go:build linux || darwin

package json

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

type mapping struct {
	data []byte
}

func mapFile(f *os.File, size int) (*mapping, error) {
	if size == 0 {
		return &mapping{}, nil
	}
	b, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	// The viewer walks forward; tell the kernel so it can read ahead and
	// reclaim behind us.
	_ = unix.Madvise(b, unix.MADV_SEQUENTIAL)
	return &mapping{data: b}, nil
}

func (m *mapping) bytes() []byte { return m.data }

func (m *mapping) close() error {
	if len(m.data) == 0 {
		return nil
	}
	err := syscall.Munmap(m.data)
	m.data = nil
	return err
}

// drop discards resident pages in [from,to) while keeping the mapping. It is
// how a full-file search of a 2GB document keeps RSS bounded.
func (m *mapping) drop(from, to int) {
	if len(m.data) == 0 {
		return
	}
	page := unix.Getpagesize()
	from -= from % page
	if to > len(m.data) {
		to = len(m.data)
	}
	to -= to % page
	if from >= to {
		return
	}
	_ = unix.Madvise(m.data[from:to], unix.MADV_DONTNEED)
}

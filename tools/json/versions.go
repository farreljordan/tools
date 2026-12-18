package json

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Earlier versions of a document (for Undo/Redo and as the Diff base) live
// on disk, never as copies in memory, so documents of any size keep their
// whole Undo history. A version that is already one of the app's own temp
// files is adopted as is; only a file the user opened (or a Library file) is
// copied, by streaming its mapped bytes to disk.

// snapshot is one version file. It is shared (Undo history and Diff base can
// be the same file) and deleted when its last reference is released.
type snapshot struct {
	path string
	refs int // guarded by snapMu
}

var snapMu sync.Mutex

func (s *snapshot) retain() *snapshot {
	if s == nil {
		return nil
	}
	snapMu.Lock()
	s.refs++
	snapMu.Unlock()
	return s
}

func (s *snapshot) release() {
	if s == nil {
		return
	}
	snapMu.Lock()
	s.refs--
	last := s.refs == 0
	snapMu.Unlock()
	if last {
		_ = os.Remove(s.path)
	}
}

// retainAll returns a new slice holding a reference to each snapshot.
func retainAll(list []*snapshot) []*snapshot {
	if len(list) == 0 {
		return nil
	}
	out := make([]*snapshot, len(list))
	for i, s := range list {
		out[i] = s.retain()
	}
	return out
}

func releaseAll(list []*snapshot) {
	for _, s := range list {
		s.release()
	}
}

// versionsDir holds version files. Leftovers older than a day (a crash, or
// another copy of the app that has since quit) are removed the first time
// it is used.
var cleanVersions sync.Once

func versionsDir() (string, error) {
	base, err := cacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "versions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	cleanVersions.Do(func() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	})
	return dir, nil
}

// writeSnapshot streams data into a new version file.
func writeSnapshot(data []byte) (*snapshot, error) {
	dir, err := versionsDir()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, "v-*.json")
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	return &snapshot{path: f.Name(), refs: 1}, nil
}

// takeSnapshot turns d's current bytes into a version file, transferring
// ownership where it can instead of copying: a document mapped from a
// version file hands that file over, and one mapped from the app's own temp
// file hands that over (d then no longer deletes it when unmapped).
func takeSnapshot(d *Document) (*snapshot, error) {
	if d.snap != nil {
		return d.snap.retain(), nil
	}
	if d.tempPath != "" {
		s := &snapshot{path: d.tempPath, refs: 2} // one for the caller, one for d
		d.snap = s
		d.tempPath = ""
		return s, nil
	}
	return writeSnapshot(d.Data())
}

// lazyMap is a snapshot mapped into memory only when its bytes are read.
type lazyMap struct {
	mu   sync.Mutex
	snap *snapshot
	mm   *mapping
	err  error
}

func (l *lazyMap) bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.mm == nil && l.err == nil && l.snap != nil {
		f, err := os.Open(l.snap.path)
		if err != nil {
			l.err = err
			return nil
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			l.err = err
			return nil
		}
		l.mm, l.err = mapFile(f, int(st.Size()))
		f.Close()
	}
	if l.mm == nil {
		return nil
	}
	return l.mm.bytes()
}

// close unmaps and releases the snapshot.
func (l *lazyMap) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.mm != nil {
		_ = l.mm.close()
		l.mm = nil
	}
	l.snap.release()
	l.snap = nil
}

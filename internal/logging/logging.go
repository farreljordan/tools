// Package logging stores the app log where the user can find it.
package logging

import (
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"

	"github.com/farreljordan/tools/internal/prefs"
)

const maxBytes = 5 << 20

var (
	mu   sync.Mutex
	file *os.File
	path string
)

// Init opens <config>/logs/tools.log and points both log and slog at it.
// Initialization is idempotent so tests can call it too.
func Init() error {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		return nil
	}
	p, err := logPath()
	if err != nil {
		return err
	}
	if st, err := os.Stat(p); err == nil && st.Size() > maxBytes {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	file, path = f, p
	// Write the file first. A GUI-subsystem process may have no usable
	// stderr; io.MultiWriter stops at the first failing writer, which used to
	// leave the log empty even though the file had been opened successfully.
	w := io.MultiWriter(f, os.Stderr)
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	slog.SetDefault(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return nil
}

func logPath() (string, error) {
	dir, err := prefs.Dir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "tools.log"), nil
}

// Path returns the log file path even before Init has succeeded.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	if path != "" {
		return path
	}
	p, err := logPath()
	if err != nil {
		return ""
	}
	return p
}

// Close flushes and closes the log handle.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Sync()
		_ = file.Close()
		file = nil
	}
}

// Reveal opens the log folder in the platform file manager.
func Reveal() error {
	p := Path()
	if p == "" {
		return fmt.Errorf("log path is unavailable")
	}
	dir := filepath.Dir(p)
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", dir).Start()
	case "windows":
		return exec.Command("explorer", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

// Panic writes the recovered panic and stack to the log.
func Panic(v any) {
	slog.Error("panic", "value", fmt.Sprint(v), "stack", string(debug.Stack()))
}

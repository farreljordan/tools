package logging

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestLogFileIsDiscoverable(t *testing.T) {
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	defer Close()
	slog.Error("test error", "detail", "needle")
	p := Path()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "needle") {
		t.Fatalf("log does not contain the message:\n%s", b)
	}
}

// TestLogFileSurvivesBrokenStderr covers the GUI build: os.Stderr is not a
// usable handle there, and io.MultiWriter stops at its first failing writer.
// The file must still receive the line.
func TestLogFileSurvivesBrokenStderr(t *testing.T) {
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	old := os.Stderr
	dead, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	os.Stderr = dead
	defer func() { os.Stderr = old }()

	if err := Init(); err != nil {
		t.Fatal(err)
	}
	defer Close()
	slog.Error("broken stderr", "detail", "needle")
	b, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "needle") {
		t.Fatalf("log lost the line when stderr was unusable:\n%s", b)
	}
}

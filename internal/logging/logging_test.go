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

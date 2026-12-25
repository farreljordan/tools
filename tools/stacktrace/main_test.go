package stacktrace

import (
	"os"
	"testing"
)

// TestMain keeps every test away from the user's real settings, Library and
// paste cache (os.UserConfigDir ignores XDG_CONFIG_HOME on macOS/Windows).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tools-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("TOOLS_CONFIG_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

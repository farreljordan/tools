package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripAndCorruptFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := Save(Settings{Theme: "light", LastSaveFolder: "Inbox"}); err != nil {
		t.Fatal(err)
	}
	s, err := Load()
	if err != nil || s.Theme != "light" || s.LastSaveFolder != "Inbox" {
		t.Fatalf("load = %+v, %v", s, err)
	}
	// A corrupt file must be reported, not silently treated as defaults.
	p := filepath.Join(dir, "tools", "settings.json")
	if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected corruption error")
	}
}

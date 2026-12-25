package shell

import (
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/theme"
)

func TestTimestampFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 840, 560, theme.Dark, 1.25, t.TempDir(), "timestamp")
	d.click("Timestamp")
	if !d.hasLabel("Showing the current time") {
		t.Fatalf("empty tool does not show the current time: %s", d.labels())
	}
	copied := func(row, want string) {
		t.Helper()
		d.click("Copy " + row)
		if d.clip != want {
			t.Fatalf("Copy %s = %q, want %q", row, d.clip, want)
		}
	}
	d.typeText("1798099506123")
	copied("Jakarta", "Thu, 24 Dec 2026 15:05:06.123")
	copied("UTC", "Thu, 24 Dec 2026 08:05:06.123")
	copied("ISO UTC", "2026-12-24T08:05:06.123Z")
	d.key("3", key.ModShortcut)
	if d.clip != "1798099506" {
		t.Fatalf("shortcut 3 copied %q", d.clip)
	}
	// Paste replaces what was there, both ways.
	d.clip = "2026-12-24 15:05:06"
	d.click("Paste")
	copied("Milliseconds", "1798099506000")
	d.clip = "2026-12-25 15:05:06\n"
	d.key("V", key.ModShortcut|key.ModShift)
	copied("Seconds", "1798185906")
	// The zone switch re-reads the date and is remembered.
	d.click("UTC")
	copied("ISO Jakarta", "2026-12-25T22:05:06+07:00")
	if p, err := prefs.Load(); err != nil || !p.TimestampUTC {
		t.Fatalf("zone not saved: %+v %v", p, err)
	}
	// Nothing can be copied from text that is not a date.
	d.click("Clear")
	d.typeText("soon")
	d.key("1", key.ModShortcut)
	d.expectToast("Nothing to copy")
	if !strings.HasPrefix(d.clip, "2026-12-25T22") {
		t.Fatalf("copied %q from invalid text", d.clip)
	}
	// The palette runs its commands.
	d.click("Clear")
	d.typeText("0")
	d.key("K", key.ModShortcut)
	d.typeText("iso utc")
	d.key(key.NameReturn, 0)
	d.settle()
	if d.clip != "1970-01-01T00:00:00Z" {
		t.Fatalf("palette copied %q", d.clip)
	}
}

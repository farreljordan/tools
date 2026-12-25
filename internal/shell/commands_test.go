package shell

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/theme"
)

// The palette runs the open tool's commands, reaches other tools and
// Settings, and still opens search results listed under the commands.
func TestPaletteRunsCommands(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "commands")
	run := func(q string) {
		t.Helper()
		d.key("K", key.ModShortcut)
		if !d.a.search.open {
			t.Fatal("Ctrl+K did not open the palette")
		}
		d.typeText(q)
		d.key(key.NameReturn, 0)
		d.settle()
		if d.a.search.open {
			t.Fatalf("%q left the palette open", q)
		}
	}

	// Nothing open yet: document commands are not offered.
	d.key("K", key.ModShortcut)
	if d.hasLabel("Minify") || !d.hasLabel("Open Library") {
		t.Errorf("start page commands: %s", d.labels())
	}
	d.key(key.NameEscape, 0)

	d.clip = "{\n  \"a\": \"needle\",\n  \"b\": 2\n}"
	run("paste as")
	run("minify")
	run("copy doc")
	if d.clip != `{"a":"needle","b":2}` {
		t.Errorf("Minify then Copy document = %q", d.clip)
	}
	run("go to diff")
	if d.a.selID != "diff" {
		t.Errorf("Go to Diff selected %q", d.a.selID)
	}
	run("settings")
	if !d.a.settings.open {
		t.Error("Settings command did not open Settings")
	}
	run("go to json")
	if d.a.settings.open || d.a.selID != "json" {
		t.Errorf("Go to JSON from Settings: open=%v tool=%q", d.a.settings.open, d.a.selID)
	}

	// Results come after commands and are reached with the same arrow keys.
	d.key("K", key.ModShortcut)
	d.typeText("needle")
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && !d.hasLabel("1 result"); {
		time.Sleep(20 * time.Millisecond)
		d.settle()
	}
	if len(d.a.search.cmds) != 0 || !d.hasLabel("1 result") {
		t.Errorf("searching a word: %d commands, %s", len(d.a.search.cmds), d.labels())
	}
	d.key(key.NameReturn, 0)
	if d.a.search.open {
		t.Error("Enter did not open the result")
	}
}

// Settings works from the keyboard, and the Animations switch is remembered.
func TestSettingsKeyboardAndAnimations(t *testing.T) {
	runtime.LockOSThread()
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "settings-keys")
	d.key(",", key.ModShortcut)
	d.key(key.NameDownArrow, 0) // Theme
	d.key(key.NameRightArrow, 0)
	if d.a.mode != theme.Light {
		t.Error("→ on Theme did not switch to Light")
	}
	d.key(key.NameDownArrow, 0) // Animations; Text size has no arrow control
	d.key(key.NameSpace, 0)
	if !d.a.motionOff {
		t.Error("Space on Animations did not turn them off")
	}
	b, err := os.ReadFile(cfg + "/settings.json")
	if err != nil || !strings.Contains(string(b), "animations_off") {
		t.Errorf("animations not saved: %s %v", b, err)
	}
	// Off means no transition at all: a menu is fully drawn at once.
	if v := d.a.ui.Enter(layout.Context{Now: time.Now()}, "probe"); v != 1 {
		t.Errorf("Enter with animations off = %v, want 1", v)
	}
}

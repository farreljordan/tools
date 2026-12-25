package shell

import (
	"image"
	"os"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

func center(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

// The sidebar is edited in place: drag rows to reorder, eye to hide, Done.
func TestSidebarEditMode(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "railedit")
	d.frame()
	if d.hasLabel("Done") {
		t.Fatal("edit mode on at start")
	}
	d.click("Customize sidebar")
	for _, want := range []string{"Done", "Drag JSON", "Drag Base64", "Drag Diff", "Hide Base64"} {
		if !d.hasLabel(want) {
			t.Fatalf("edit mode lacks %q: %s", want, d.labels())
		}
	}
	d.shot("editing")

	// Drag Diff (last) onto JSON (first).
	from, ok1 := d.find("Drag Diff", 0)
	to, ok2 := d.find("Drag JSON", 0)
	if !ok1 || !ok2 {
		t.Fatalf("rows not found: %s", d.labels())
	}
	d.drag(center(from), center(to))
	if got := strings.Join(d.a.order, ","); got != "diff,json,base64,timestamp,qr,ports,stacktrace" {
		t.Fatalf("order after drag = %s, want diff,json,base64,timestamp,qr,ports,stacktrace", got)
	}

	// Hide Base64 with its eye, then finish.
	d.click("Hide Base64")
	if !d.a.hidden["base64"] || !d.hasLabel("Show Base64") {
		t.Fatalf("Base64 not hidden: %v %s", d.a.hidden, d.labels())
	}
	d.shot("hidden")
	d.click("Done")
	if d.a.customizeOpen || d.hasLabel("Drag JSON") {
		t.Fatal("Done did not leave edit mode")
	}
	b, err := os.ReadFile(os.Getenv("TOOLS_CONFIG_DIR") + "/settings.json")
	if err != nil || !strings.Contains(string(b), "base64") {
		t.Fatalf("sidebar changes not saved: %s %v", b, err)
	}
}

// Keyboard: Shift+↓ moves the selected tool, Space hides it, Esc finishes.
// Settings → Customize… opens the same edit mode.
func TestSidebarEditKeysAndSettings(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "railedit-keys")
	d.click("Settings")
	d.click("Customize…")
	if !d.a.customizeOpen || d.a.settings.open {
		t.Fatalf("Customize… did not switch to sidebar edit mode: %s", d.labels())
	}
	d.a.customizeSel = 0
	d.key(key.NameDownArrow, key.ModShift)
	if got := strings.Join(d.a.order, ","); got != "base64,json,diff,timestamp,qr,ports,stacktrace" {
		t.Fatalf("order after Shift+Down = %s", got)
	}
	d.key(key.NameSpace, 0)
	if !d.a.hidden["json"] {
		t.Fatalf("Space did not hide the selected tool: %v", d.a.hidden)
	}
	d.key(key.NameEscape, 0)
	if d.a.customizeOpen {
		t.Fatal("Esc did not leave edit mode")
	}
}

// A collapsed sidebar opens up for editing and collapses again on Done.
func TestSidebarEditFromCollapsed(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "railedit-collapsed")
	d.a.railCollapsed = true
	d.frame()
	d.click("Customize sidebar")
	if d.a.railCollapsed || !d.hasLabel("Done") {
		t.Fatalf("edit mode did not expand the sidebar: %s", d.labels())
	}
	d.click("Done")
	if !d.a.railCollapsed {
		t.Fatal("Done did not collapse the sidebar again")
	}
}

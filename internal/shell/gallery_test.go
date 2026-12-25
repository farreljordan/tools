package shell

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/farreljordan/tools/internal/theme"
)

// TestGallery renders every page once per theme at a 2x device scale:
//
//	TOOLS_GALLERY=<dir> go test ./internal/shell -run TestGallery
func TestGallery(t *testing.T) {
	dir := os.Getenv("TOOLS_GALLERY")
	if dir == "" {
		t.Skip("set TOOLS_GALLERY=<dir> to render every page")
	}
	runtime.LockOSThread()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []theme.Mode{theme.Dark, theme.Light} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 2560, 1640, mode, 1, dir, mode.String())
			d.pxPerDp = 2
			d.settle()
			gallery(d)
		})
	}
}

func gallery(d *driver) {
	d.page("01-json-start")
	d.clip = escapedSample
	d.click("Paste from clipboard")
	d.key("S", key.ModShortcut)
	d.selectAllAndType("booking")
	d.page("02-json-save-dialog")
	d.key(key.NameReturn, 0)
	for i := 0; i < 5; i++ {
		d.key(key.NameDownArrow, 0)
	}
	d.page("03-json-tree")
	d.click("Actions")
	d.page("04-json-actions")
	d.click("More actions")
	d.page("05-json-more-menu")
	d.key(key.NameEscape, 0)
	d.click("Replace")
	d.page("06-json-replace")
	d.click("File")
	d.page("07-json-file")
	d.click("Inspect")
	d.key("K", key.ModShortcut)
	d.page("08-search-commands")
	d.typeText("co")
	d.page("09-search-typed")
	d.key(key.NameEscape, 0)
	d.key("L", key.ModShortcut)
	d.page("10-json-library")
	d.key(key.NameEscape, 0)
	d.click("Raw")
	d.click("Edit")
	d.key(key.NameEnd, key.ModShortcut)
	d.page("11-json-raw-editing")
	d.typeText(",")
	d.page("12-json-raw-error")
	d.key(key.NameDeleteBackward, 0)
	d.click("Pretty")
	d.clickMin("Diff", d.size.X/5)
	d.page("13-json-diff")
	d.key("T", key.ModShortcut)
	d.page("14-json-new-tab")

	d.click("Base64")
	d.typeText("Hello, tools!")
	d.click("Encode")
	d.page("15-base64")
	d.click("Actions")
	d.page("16-base64-actions")
	d.click("Diff")
	d.page("17-diff-empty")
	d.typeText("name: tools\nversion: 1\ncolour: blue\nfast: yes")
	d.clickEditor(d.size.X / 2)
	d.typeText("name: tools\nversion: 2\ncolour: navy\nfast: yes\nicons: yes")
	d.page("18-diff")
	d.click("Timestamp")
	d.page("23-timestamp-now")
	d.typeText("1766563506123")
	d.page("24-timestamp")
	d.selectAllAndType("2026-12-20T15:05:06.123+07:00 ERROR 1 --- payment timed out")
	d.page("25-timestamp-log-line")
	d.selectAllAndType(`ObjectId("69437af26f1e4c0012ab34cd")`)
	d.page("26-timestamp-objectid")
	d.selectAllAndType("next friday")
	d.page("27-timestamp-error")
	d.click("QR code")
	d.page("28-qr-empty")
	d.typeText("https://www.example.com/orders/ORD-88412?ref=desktop")
	d.page("29-qr-link")
	d.selectAllAndType("http://localhost:8080/actuator/health")
	d.page("30-qr-localhost")
	d.selectAllAndType(strings.Repeat("2026-12-24T15:05:06 ERROR payment timed out for ORD-88412\n", 30))
	d.page("31-qr-long-text")
	d.selectAllAndType(strings.Repeat("2026-12-24T15:05:06 ERROR payment timed out for ORD-88412\n", 60))
	d.page("32-qr-too-long")
	d.click("Stack trace")
	d.page("33-stack-trace-empty")
	d.clip = traceLog
	d.click("Paste")
	d.page("34-stack-trace")
	d.clip = traceLog + traceLogMore
	d.click("Paste")
	d.click("NullPointerException SeatReleasedListener.java:41")
	d.page("35-stack-trace-whole-log")
	d.click("SocketTimeoutException RefundService.java:77")
	d.page("36-stack-trace-cut-off")
	d.click("Your packages")
	d.page("37-stack-trace-packages")
	d.key(key.NameEscape, 0)
	d.clip = "2026-12-24 15:05:01 INFO started\n2026-12-24 15:05:06 INFO booking 881 confirmed"
	d.click("Paste")
	d.page("38-stack-trace-none")

	d.click("Settings")
	d.page("19-settings")
	d.click("Go to Diagnostics")
	d.page("20-settings-diagnostics")
	d.key(key.NameEscape, 0)
	d.click("Customize sidebar")
	d.page("21-customize-sidebar")
	d.click("Done")
	d.click("Collapse sidebar")
	d.page("22-sidebar-collapsed")
}

// page captures the window with no toast and nothing hovered.
func (d *driver) page(name string) {
	d.t.Helper()
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(d.size.X-4), 4), Time: d.ptime})
	d.clearToasts()
	d.shot(name)
}

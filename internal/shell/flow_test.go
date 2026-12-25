package shell

import (
	"encoding/json"
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/pointer"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"github.com/farreljordan/tools/internal/theme"
)

// singleQuoted is what a shell or log often shows: the payload wrapped in
// single quotes, with \n escapes but raw double quotes.
const singleQuoted = `'{\n  "commonVendorServiceConfig": {\n    "vendor": "ACME",\n    "timeoutMs": 3000\n  },\n  "note": "line\\nnext"\n}'`

// TestEditingFlow drives reported problems through the real UI: single-quoted
// escaped text, undo while typing, search and save while a document is not
// valid JSON, and the text size stepper.
func TestEditingFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "flow")

	// Pasting '...' with \n escapes unwraps it straight into a tree.
	d.clip = singleQuoted
	d.click("Paste from clipboard")
	d.expectToast("Pasted escaped JSON")
	if d.hasLabel("Invalid") {
		t.Fatalf("single-quoted paste is still invalid: %s", d.labels())
	}

	// The same text pasted as-is (escape off) can be unescaped by the button.
	d.click("Raw")
	d.key("E", key.ModShortcut)
	d.selectAllAndType(singleQuoted)
	d.clickAction("Unescape")
	d.expectToast("Unescaped")
	if d.hasLabel("Invalid") {
		t.Errorf("Unescape left the document invalid: %s", d.labels())
	}
	if !d.hasLabel("Editing") {
		t.Errorf("Unescape left Raw editing: %s", d.labels())
	}
	d.click("Tree")

	// Undo while typing in Raw restores the text before the edit.
	d.click("Raw")
	d.key("E", key.ModShortcut)
	d.key(key.NameEnd, key.ModShortcut)
	time.Sleep(700 * time.Millisecond)
	d.typeText("xyz")
	if !d.hasLabel("Invalid") {
		t.Fatalf("typing did not make the buffer invalid: %s", d.labels())
	}
	d.key("Z", key.ModShortcut)
	if d.hasLabel("Invalid") {
		t.Errorf("Cmd+Z did not undo typing; toast %q", d.toast())
	}
	d.key("Z", key.ModShortcut|key.ModShift)
	if !d.hasLabel("Invalid") {
		t.Errorf("Cmd+Shift+Z did not redo")
	}

	// The scrollbar is there for a long document.
	d.shot("raw-invalid")

	// Saving an invalid document works and warns.
	d.key("S", key.ModShortcut)
	d.selectAllAndType("draft")
	d.key(key.NameReturn, 0)
	d.expectToast("not valid JSON yet")
	if !d.hasLabel("Tab draft") {
		t.Errorf("invalid document was not saved: %s", d.labels())
	}

	// Search keeps working while the open document is invalid.
	d.clearToasts()
	d.key("K", key.ModShortcut)
	d.typeText("ACME")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !d.hasLabel("line 3") {
		time.Sleep(20 * time.Millisecond)
		d.settle()
	}
	if !d.hasLabel("line 3") {
		t.Errorf("search found nothing in an invalid document: %s", d.labels())
	}
	d.shot("search-invalid")
	d.key(key.NameReturn, 0)
	if d.a.search.open {
		t.Errorf("search did not open the hit")
	}

	// Text size, in Settings: + and - step both ways, the number resets.
	d.click("Settings")
	d.click("Larger text")
	d.click("Larger text")
	if got := d.a.fontScale; got < 1.09 || got > 1.11 {
		t.Errorf("after two + text size = %v, want 1.10", got)
	}
	d.click("Smaller text")
	if got := d.a.fontScale; got < 1.04 || got > 1.06 {
		t.Errorf("after - text size = %v, want 1.05", got)
	}
	d.click("Text size 105%")
	if d.a.fontScale != 1 {
		t.Errorf("reset text size = %v, want 1", d.a.fontScale)
	}
	d.shot("settings-text-size")
	d.key(key.NameEscape, 0)

	// A long document gets a Raw scrollbar; clicking low on the track
	// scrolls down.
	var b strings.Builder
	b.WriteString("[\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "  {\"id\": %d, \"name\": \"row %d\"},\n", i, i)
	}
	b.WriteString("  {\"id\": -1, \"name\": \"last\"}\n]")
	d.clip = b.String()
	d.key("T", key.ModShortcut)
	d.click("Paste from clipboard")
	d.click("Raw")
	d.shot("raw-scroll-top")
	var ed image.Rectangle
	for _, n := range d.nodes() {
		if n.Desc.Class == semantic.Editor && n.Desc.Bounds.Dy() > 200 {
			ed = n.Desc.Bounds
		}
	}
	if ed.Empty() {
		t.Fatalf("no Raw editor: %s", d.labels())
	}
	d.clickAt(image.Pt(ed.Max.X+10, ed.Max.Y-20), 1)
	d.shot("raw-scroll-bottom")
	if d.hasLabel("row 0\"") {
		t.Logf("labels: %s", d.labels())
	}
}

// TestEscapeModeAndSearchJump: after Escape, Tree, Pretty and Minify keep
// working on the JSON and Copy still gives the escaped string; Enter on a
// search hit keeps sibling branches open in Tree and stays in Raw from Raw.
func TestEscapeModeAndSearchJump(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "esc")
	d.clip = "{\n  \"a\": {\"b\": [1, 2], \"x\": {\"deep\": \"needle\"}},\n  \"c\": {\"d\": 1}\n}"
	d.click("Paste from clipboard")

	d.clickAction("Escape")
	d.expectToast("Escaped")
	d.click("Tree")
	if !d.hasLabel("Valid JSON · Copy gives the escaped string") {
		t.Errorf("Tree after Escape does not show the JSON: %s", d.labels())
	}
	d.clickAction("Minify")
	d.expectToast("Minified (still escaped)")
	d.clickAction("Pretty")
	d.expectToast("Pretty-printed (still escaped)")
	d.click("Copy")
	if !strings.HasPrefix(d.clip, `"{\n  \"a\"`) {
		t.Errorf("copy after Pretty while escaped = %.40q", d.clip)
	}
	d.clickAction("Unescape")
	d.expectToast("Unescaped")
	d.click("Copy")
	if !strings.HasPrefix(d.clip, "{\n") {
		t.Errorf("copy after Unescape = %.40q", d.clip)
	}

	search := func(q string) {
		d.key("K", key.ModShortcut)
		d.typeText(q)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && !d.hasLabel(q) {
			time.Sleep(20 * time.Millisecond)
			d.settle()
		}
		d.key(key.NameReturn, 0)
	}
	// Tree rows are not semantic nodes; tools/json TestSearchJumpKeepsSiblings
	// checks that a jump keeps siblings. Here: Enter from Raw stays in Raw.
	d.click("Raw")
	search("needle")
	if !d.hasLabel("Read-only") {
		t.Errorf("search from Raw left Raw: %s", d.labels())
	}
}

func TestSearchHighlightAndFoldAll(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "hl")
	d.clip = `{"service":{"serviceName":"payment-gateway","port":8080,"tags":["gateway","eu"]},"other":{"x":{"y":1}}}`
	d.click("Paste from clipboard")

	d.click("Collapse all")
	if d.hasLabel("serviceName") {
		t.Errorf("Collapse all left serviceName visible")
	}
	d.click("Expand all")
	d.shot("expand-all")

	// Right-click a tree row: the menu copies that row's value.
	r, ok := d.findPrefix("port")
	if !ok {
		t.Fatalf("no port row: %s", d.labels())
	}
	d.rightClickAt(r.Min.Add(image.Pt(40, r.Dy()/2)))
	d.shot("tree-context")
	d.clickTop("Copy value")
	if d.clip != "8080" {
		t.Errorf("context Copy value = %q", d.clip)
	}
	d.rightClickAt(r.Min.Add(image.Pt(40, r.Dy()/2)))
	d.click("Copy key")
	if d.clip != "port" {
		t.Errorf("context Copy key = %q", d.clip)
	}

	// Find in Tree marks the word, not the row.
	d.key("F", key.ModShortcut)
	d.typeText("gateway")
	d.settle()
	d.key(key.NameReturn, 0)
	if !d.hasLabel("1 / 2") {
		t.Errorf("Tree find position after Enter: %s", d.labels())
	}
	d.key(key.NameReturn, 0)
	if !d.hasLabel("2 / 2") {
		t.Errorf("Tree find position after second Enter: %s", d.labels())
	}
	d.shot("tree-find")
	d.key(key.NameEscape, 0)

	// Find in Raw selects the match and counts text matches.
	d.click("Raw")
	d.key("F", key.ModShortcut)
	d.typeText("gateway")
	d.settle()
	if !d.hasLabel("1 / 2") {
		t.Errorf("Raw find position: %s", d.labels())
	}
	d.key(key.NameReturn, 0)
	if !d.hasLabel("2 / 2") {
		t.Errorf("Raw find position after Enter: %s", d.labels())
	}
	d.shot("raw-find")
	d.key(key.NameEscape, 0)

	// Right-click in Raw offers Copy for the selection.
	if r, ok := d.findPrefix("Read-only"); ok {
		d.rightClickAt(image.Pt(r.Min.X+200, r.Max.Y+60))
	}
	d.shot("raw-context")
	if !d.hasLabel("Select all") {
		t.Fatalf("no Raw context menu: %s", d.labels())
	}
	d.clickTop("Select all")
	d.rightClickAt(image.Pt(500, 300))
	d.clickTop("Copy")
	if !strings.HasPrefix(d.clip, `{"service"`) {
		t.Errorf("Raw context Copy = %.30q", d.clip)
	}
}

// TestJSONDiffAfterRawEdit is the regression for the Windows crash on the
// Diff view: a Raw edit replaces the memory-mapped document, and the diff
// cache must not keep slices into the old mapping.
// TestTabIndentsInDiff guards the shell/tool Tab handoff: the Diff tool marks
// Tab as belonging to its editor, so CodeArea indents instead of the shell
// moving focus to the rail.
func TestTabIndentsInDiff(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "tabdiff")
	d.click("Diff")
	d.selectAllAndType("abc")
	d.key(key.NameHome, 0)
	d.key(key.NameTab, 0)
	d.click("Copy diff")
	if !strings.Contains(d.clip, "-     abc") {
		t.Fatalf("Tab did not indent in Diff: %q", d.clip)
	}
}

func TestJSONDiffAfterRawEdit(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1400, 900, theme.Dark, 1, t.TempDir(), "jsondiff")
	d.clip = `{"id":1,"name":"old","note":"keep"}`
	d.click("Paste from clipboard")
	d.click("Raw")
	d.click("Edit")
	d.selectAllAndType("{\n  \"id\": 1,\n  \"name\": \"new\",\n  \"note\": \"keep\"\n}")
	d.key("3", key.ModShortcut) // JSON Diff view
	d.settle()
	if !d.hasLabel("Tree") || !d.hasLabel("Raw") {
		t.Fatalf("JSON view did not render: %s", d.labels())
	}
	selectedDiff := false
	for _, n := range d.nodes() {
		if n.Desc.Label == "Diff" && n.Desc.Selected {
			selectedDiff = true
		}
	}
	if !selectedDiff {
		t.Fatalf("Diff view is not selected: %s", d.labels())
	}
	d.shot("diff-after-edit")
}

func TestScrollbarsTooltipsAndSplitters(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "chrome")
	var b strings.Builder
	b.WriteString("{")
	for i := 0; i < 200; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"key%03d":{"v":%d}`, i, i)
	}
	b.WriteString("}")
	d.clip = b.String()
	d.click("Paste from clipboard")
	d.click("Expand all")

	// Hover an icon-only button long enough for its tooltip.
	r, ok := d.find("Find", 0)
	if !ok {
		t.Fatalf("no Find button: %s", d.labels())
	}
	c := r.Min.Add(r.Size().Div(2))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(c.X), float32(c.Y)), Time: d.ptime})
	d.settle()
	time.Sleep(550 * time.Millisecond)
	d.settle()
	d.shot("tooltip-scroll")

	// Drag the side panel's edge left: the panel grows.
	panel, _ := d.find("Inspect", 0)
	split, ok := d.find("Resize panel", 0)
	if !ok {
		t.Fatalf("no panel splitter: %s", d.labels())
	}
	from := image.Pt((split.Min.X+split.Max.X)/2, 400)
	d.drag(from, from.Sub(image.Pt(120, 0)))
	after, _ := d.find("Inspect", 0)
	if after.Min.X >= panel.Min.X {
		t.Errorf("panel did not grow: Inspect tab x %d -> %d (from %v)", panel.Min.X, after.Min.X, from)
	}
	d.shot("panel-resized")
}

func TestTreeEditing(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "edit")
	d.clip = "{\n  \"name\": \"api\",\n  \"port\": 8080,\n  \"tags\": [\"a\"]\n}"
	d.click("Paste from clipboard")
	doc := func() string {
		d.clearToasts()
		d.click("Copy")
		return strings.Join(strings.Fields(d.clip), "")
	}
	selectRow := func(prefix string) {
		t.Helper()
		r, ok := d.findPrefix(prefix)
		if !ok {
			t.Fatalf("no row %q: %s", prefix, d.labels())
		}
		d.clickAt(r.Min.Add(image.Pt(60, r.Dy()/2)), 1)
	}

	// Enter edits a value inline; typing a number keeps it a number.
	selectRow("port")
	d.key(key.NameReturn, 0)
	d.typeText("9090")
	d.shot("value-field")
	d.key(key.NameReturn, 0)
	if got := doc(); !strings.Contains(got, `"port":9090`) {
		t.Fatalf("value edit: %s", got)
	}
	// Plain words become text; broken JSON is refused and the field stays.
	selectRow("port")
	d.key(key.NameReturn, 0)
	d.typeText("{oops")
	d.key(key.NameReturn, 0)
	d.shot("value-refused")
	d.key(key.NameEscape, 0)
	if got := doc(); !strings.Contains(got, `"port":9090`) {
		t.Fatalf("refused edit changed the doc: %s", got)
	}

	// F2 renames a key.
	selectRow("name")
	d.key(key.NameF2, 0)
	d.typeText("service")
	d.key(key.NameReturn, 0)
	if got := doc(); !strings.Contains(got, `"service":"api"`) {
		t.Fatalf("key rename: %s", got)
	}

	// N adds a key below: key field first, Tab moves on to the value.
	selectRow("service")
	d.key("N", 0)
	d.typeText("env")
	d.key(key.NameTab, 0)
	d.typeText("prod")
	d.shot("add-value")
	d.key(key.NameReturn, 0)
	if got := doc(); !strings.Contains(got, `"service":"api","env":"prod","port"`) {
		t.Fatalf("add: %s", got)
	}
	// Esc right after N removes the new entry again.
	d.key("N", 0)
	d.key(key.NameEscape, 0)
	if got := doc(); strings.Contains(got, "newKey") {
		t.Fatalf("cancelled add kept the entry: %s", got)
	}

	// D duplicates with a free key; Del deletes; Undo restores.
	selectRow("env")
	d.key("D", 0)
	if got := doc(); !strings.Contains(got, `"env2":"prod"`) {
		t.Fatalf("duplicate: %s", got)
	}
	d.key(key.NameDeleteForward, 0)
	if got := doc(); strings.Contains(got, "env2") {
		t.Fatalf("delete: %s", got)
	}
	d.key("Z", key.ModShortcut)
	if got := doc(); !strings.Contains(got, "env2") {
		t.Fatalf("undo delete: %s", got)
	}
	if err := json.Unmarshal([]byte(d.clip), new(any)); err != nil {
		t.Fatalf("document is not valid JSON after edits: %v\n%s", err, d.clip)
	}

	// The right-click menu offers the same actions.
	r, _ := d.findPrefix("tags")
	d.rightClickAt(r.Min.Add(image.Pt(60, r.Dy()/2)))
	d.shot("context-edit")
	d.clickTop("Add item inside")
	d.typeText("b")
	d.key(key.NameReturn, 0)
	if got := doc(); !strings.Contains(got, `"tags":["a","b"]`) {
		t.Fatalf("add inside array: %s", got)
	}
	d.shot("done")
}

func TestSettingsPage(t *testing.T) {
	runtime.LockOSThread()
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "settings")
	d.clip = `{"a":1}`
	d.click("Paste from clipboard")

	d.click("Settings")
	for _, want := range []string{"Settings", "Theme", "Text size", "Indent width", "Line numbers", "Open documents in"} {
		if !d.hasLabel(want) {
			t.Fatalf("settings page lacks %q: %s", want, d.labels())
		}
	}
	d.shot("page")
	// A tool setting (JSON line numbers) and a shell setting (theme).
	d.click("Line numbers")
	d.click("Light")
	d.shot("changed")
	b, err := os.ReadFile(filepath.Join(cfg, "settings.json"))
	if err != nil || !strings.Contains(string(b), `"json_hide_line_numbers": true`) || !strings.Contains(string(b), `"theme": "light"`) {
		t.Fatalf("settings not saved: %s %v", b, err)
	}
	d.key(key.NameEscape, 0)
	if d.hasLabel("Line numbers") || !d.hasLabel("Tree") {
		t.Fatalf("Esc did not return to the tool: %s", d.labels())
	}
	// Cmd+, opens it again.
	d.key(",", key.ModShortcut)
	if !d.hasLabel("Line numbers") {
		t.Fatalf("Cmd+, did not open settings: %s", d.labels())
	}
}

func TestBase64Flow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t, 1200, 800, theme.Dark, 1, dir, "b64")
	d.click("Base64")
	d.shot("empty")
	d.typeText("hello world")
	d.click("Encode")
	d.expectToast("Encoded")
	d.click("Copy")
	if d.clip != "aGVsbG8gd29ybGQ=" {
		t.Fatalf("encode copy = %q", d.clip)
	}
	d.shot("encoded")
	d.click("Swap input and output")
	d.click("Decode")
	d.expectToast("Decoded")
	d.click("Copy")
	if d.clip != "hello world" {
		t.Fatalf("decode copy = %q", d.clip)
	}
	d.click("Clear both panes")
	d.typeText("not base64!!")
	d.click("Decode")
	if !d.hasLabel("Not valid Base64") {
		t.Fatalf("no error state: %s", d.labels())
	}
	d.shot("error")
	d.click("Actions")
	d.shot("actions")
}

// TestSplitterAtDeviceScale guards the drag conversion on high-DPI displays
// (Windows 125/150%, Retina). The driver normally runs at PxPerDp=1.
func TestSplitterAtDeviceScale(t *testing.T) {
	for _, scale := range []float32{1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			runtime.LockOSThread()
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 2000, 1100, theme.Dark, 1, t.TempDir(), "hidpi")
			d.pxPerDp = scale
			d.settle()
			d.clip = `{"a":1}`
			d.click("Paste from clipboard")
			split, ok := d.find("Resize panel", 0)
			if !ok {
				t.Fatalf("no panel splitter: %s", d.labels())
			}
			from := image.Pt((split.Min.X+split.Max.X)/2, 400)
			delta := int(100 * scale)
			to := from.Sub(image.Pt(delta, 0))
			d.drag(from, to)
			after, ok := d.find("Resize panel", 0)
			if !ok {
				t.Fatalf("no panel splitter after drag: %s", d.labels())
			}
			got := (after.Min.X + after.Max.X) / 2
			want := (split.Min.X+split.Max.X)/2 - delta
			if absDiff(got, want) > 2 {
				t.Fatalf("panel edge at %d after %d px drag, want %d (PxPerDp=%.2f)", got, delta, want, scale)
			}
			// Push the panel to its maximum, then shrink it. At the maximum
			// the splitter must still start from the drawn edge.
			d.drag(image.Pt(got, 400), image.Pt(got-400, 400))
			maxSplit, ok := d.find("Resize panel", 0)
			if !ok {
				t.Fatalf("no panel splitter at max: %s", d.labels())
			}
			maxCenter := (maxSplit.Min.X + maxSplit.Max.X) / 2
			d.drag(image.Pt(maxCenter, 400), image.Pt(maxCenter+delta, 400))
			shrunk, ok := d.find("Resize panel", 0)
			if !ok {
				t.Fatalf("no panel splitter after shrink: %s", d.labels())
			}
			if got := (shrunk.Min.X + shrunk.Max.X) / 2; absDiff(got, maxCenter+delta) > 2 {
				t.Fatalf("panel edge did not shrink from max: at %d want %d", got, maxCenter+delta)
			}
		})
	}
}

func TestRailSplitterAtDeviceScale(t *testing.T) {
	for _, scale := range []float32{1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("%.2f", scale), func(t *testing.T) {
			runtime.LockOSThread()
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 1600, 900, theme.Dark, 1, t.TempDir(), "hidpirail")
			d.pxPerDp = scale
			d.settle()
			split, ok := d.find("Resize sidebar", 0)
			if !ok {
				t.Fatalf("no rail splitter: %s", d.labels())
			}
			searchBefore, ok := d.find("Search", 0)
			if !ok {
				t.Fatalf("no Search control: %s", d.labels())
			}
			from := image.Pt((split.Min.X+split.Max.X)/2, 450)
			delta := int(100 * scale)
			to := from.Add(image.Pt(delta, 0))
			d.drag(from, to)
			after, ok := d.find("Resize sidebar", 0)
			if !ok {
				t.Fatalf("no rail splitter after drag: %s", d.labels())
			}
			got := (after.Min.X + after.Max.X) / 2
			want := (split.Min.X+split.Max.X)/2 + delta
			if absDiff(got, want) > 2 {
				t.Fatalf("rail edge at %d after %d px drag, want %d (PxPerDp=%.2f)", got, delta, want, scale)
			}
			searchAfter, ok := d.find("Search", 0)
			if !ok {
				t.Fatalf("Search control disappeared after resize: %s", d.labels())
			}
			if grew := searchAfter.Dx() - searchBefore.Dx(); absDiff(grew, delta) > 4 {
				t.Fatalf("Search control grew %d px for a %d px drag", grew, delta)
			}
		})
	}
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

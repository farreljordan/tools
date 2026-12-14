package shell

import (
	"encoding/json"
	"image"
	"os"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

// TestReplaceRedactFlow drives the Replace tab through the real UI: keys are
// picked from a dropdown of the document's keys, each type's redacted value
// comes from a dropdown, typing never triggers Tree shortcuts, Copy result
// leaves the document alone, and Apply changes it with Undo.
func TestReplaceRedactFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if s := os.Getenv("TOOLS_SHOTS"); s != "" {
		dir = s
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []struct {
		w, h  int
		mode  theme.Mode
		scale float64
		tag   string
	}{
		{1200, 800, theme.Dark, 1, "replace"},
		{840, 560, theme.Light, 1.25, "replace-small"},
	} {
		t.Run(v.tag, func(t *testing.T) {
			d := newDriver(t, v.w, v.h, v.mode, v.scale, dir, v.tag)
			panelX := d.size.X / 2
			d.clip = escapedSample
			d.click("Paste from clipboard")
			d.expectToast("Pasted escaped JSON")
			// Select a tree row so single-letter Tree shortcuts are live.
			d.key(key.NameDownArrow, 0)

			d.clickMin("Replace", panelX)
			d.click("Redact")
			d.click("By keys")
			// Pick keys from the document's key list.
			d.click("Choose keys from this document")
			d.shot("01-key-menu")
			d.clickTop("email")
			d.click("Add more keys")
			d.clickTop("price")
			if v.w >= 1000 {
				// And type one: "n", "d" and Delete are Tree shortcuts.
				// (At the small size this field is below the fold.)
				d.clickEditor(panelX)
				d.typeText("nightsx")
				d.key(key.NameDeleteBackward, 0)
				d.key(key.NameReturn, 0)
			} else {
				d.click("Add more keys")
				d.clickTop("nights")
			}
			if !d.hasLabel("Remove nights") || !d.hasLabel("Remove email") || !d.hasLabel("Remove price") {
				t.Fatalf("keys not added: %s", d.labels())
			}
			d.shot("02-redact-form")

			d.click("Copy result")
			d.expectToast("Redacted 4 values")
			var got map[string]any
			if err := json.Unmarshal([]byte(d.clip), &got); err != nil {
				t.Fatalf("copied result is not JSON: %v\n%s", err, d.clip)
			}
			if c := got["customer"].(map[string]any); c["email"] != "" || c["name"] != "Ayu Lestari" {
				t.Fatalf("copied customer = %v", c)
			}
			d.click("Apply")
			d.expectToast("Redacted 4 values")
			if v.w < 1000 {
				d.shot("03-redacted")
				// The rest of the form is below the fold at this size;
				// the pinned Apply/Copy buttons are what matter here.
				return
			}
			// The Diff view shows each redacted line with its number and
			// only the removed value highlighted.
			d.clickMin("Diff", 300)
			d.shot("03a-diff")
			d.clickMin("Tree", 200)
			d.key("Z", key.ModShortcut)

			// All values: text → "[REDACTED]", numbers kept.
			d.click("All values")
			d.click(`""  (empty text)`)
			d.clickTop(`"[REDACTED]"`)
			d.click("0")
			d.clickTop("Keep as is")
			d.shot("03-per-type")
			d.click("Apply")
			d.expectToast("Redacted")
			d.clip = ""
			d.key("C", key.ModShortcut|key.ModShift)
			for _, want := range []string{`"currency":"[REDACTED]"`, `"total":6100000`, `"paid":false`, `"coupon":null`} {
				if !strings.Contains(strings.ReplaceAll(d.clip, " ", ""), want) {
					t.Errorf("per-type redact: missing %s in %.300s", want, d.clip)
				}
			}
			d.key("Z", key.ModShortcut)

			// Value mode: the type comes from a dropdown, the key from
			// the "type a key" field.
			d.click("Value")
			d.clickLowest("Text", panelX)
			d.clickTop("Number")
			d.typeText("0") // the value field is focused after choosing
			d.clickEditor(panelX)
			d.typeText("total")
			d.key(key.NameReturn, 0)
			if !d.hasLabel("Writes 0") {
				t.Errorf("no preview: %s", d.labels())
			}
			d.click("Copy result")
			d.expectToast("Replaced 1 value")
			if !strings.Contains(d.clip, `"total":0`) && !strings.Contains(d.clip, `"total": 0`) {
				t.Errorf("value result: %.200s", d.clip)
			}
			d.shot("04-value")
		})
	}
}

// clickLowest clicks the lowest node with this label right of minX, e.g. a
// dropdown that shares its label with a segment above it.
func (d *driver) clickLowest(label string, minX int) {
	d.t.Helper()
	var r image.Rectangle
	for _, n := range d.nodes() {
		b := n.Desc.Bounds
		if n.Desc.Label == label && b.Min.X >= minX && !b.Empty() && b.Min.Y >= r.Min.Y {
			r = b
		}
	}
	if r.Empty() {
		d.t.Fatalf("[%s] no %q right of %d", d.tag, label, minX)
	}
	d.clickAt(r.Min.Add(r.Size().Div(2)), 1)
}

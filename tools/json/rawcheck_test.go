package json

import (
	"strings"
	"testing"
	"time"
)

// Raw text over the per-keystroke size is still checked, in the background
// once typing pauses, and the error shows.
func TestLargeRawTextIsChecked(t *testing.T) {
	src := "[" + strings.Repeat(`{"k": 1},`, 120_000) + "1]" // ~1MB
	tl, _ := pastedTool(t, src)
	tl.rawView, tl.editing = true, true
	tl.loadRawBuffer(tl.Active())
	broken := strings.Replace(src, "1]", "1,,]", 1)
	tl.rawArea.Editor.SetText(broken)
	tl.rawEdited()
	deadline := time.Now().Add(5 * time.Second)
	for tl.editErr == nil {
		if time.Now().After(deadline) {
			t.Fatal("large Raw text was never checked")
		}
		time.Sleep(10 * time.Millisecond)
		tl.applyRawCheck()
	}
	if off, _ := parseOff(tl.editErr); off != strings.Index(broken, ",,")+1 {
		t.Fatalf("error at %d, want the second comma", off)
	}
}

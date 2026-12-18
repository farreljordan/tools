package json

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/farreljordan/tools/internal/textdiff"
)

// Documents too big to diff on the spot are diffed in the background: the
// view shows a placeholder, then the real diff, with no size limit.
func TestLargeDiffInBackground(t *testing.T) {
	var b strings.Builder
	b.WriteString("[\n")
	for i := 0; i < 60_000; i++ {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, `  {"id": %d}`, i)
	}
	b.WriteString("\n]")
	src := b.String()
	if len(src) <= diffSyncBytes/2 {
		t.Fatalf("test document too small: %d", len(src))
	}
	tl, _ := pastedTool(t, src)
	d := tl.Active()
	tl.rawView, tl.editing, tl.rawDocID = true, true, d.ID
	tl.rawArea.Editor.SetText(strings.Replace(src, `{"id": 30000}`, `{"id": "changed"}`, 1))
	tl.editDirty = true
	if !tl.commitRaw() {
		t.Fatal("commitRaw failed")
	}
	tl.diffView = true

	first := tl.computeDiff()
	if len(first) != 1 || first[0].Text != "Computing diff…" {
		t.Fatalf("first call should show the placeholder, got %d lines", len(first))
	}
	deadline := time.Now().Add(20 * time.Second)
	var lines []textdiff.Line
	for {
		lines = tl.computeDiff()
		if !tl.diffCache.pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background diff did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	del, ins := 0, 0
	for _, l := range lines {
		switch l.Kind {
		case textdiff.Delete:
			del++
		case textdiff.Insert:
			ins++
		}
	}
	if del != 1 || ins != 1 {
		t.Fatalf("diff has %d deleted / %d inserted lines, want 1/1", del, ins)
	}
}

package json

import (
	"fmt"
	"strings"
	"testing"

	"github.com/farreljordan/tools/internal/tool"
)

// siblingKeys must see every key, not just the first lazily indexed chunk.
func TestSiblingKeysLargeObject(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "\"k%d\":{\"x\":[1,\"}\"]},", i)
	}
	b.WriteString("\"newKey\":null}")
	tl, _ := pastedTool(t, b.String())
	d := tl.Active()
	keys := tl.siblingKeys(d, d.Root(), -1)
	if len(keys) != 1001 || !keys["newKey"] || uniqueKey("newKey", keys) == "newKey" {
		t.Fatalf("saw %d keys, newKey=%v", len(keys), keys["newKey"])
	}
}

// A search hit made before an edit must not jump into the new bytes.
func TestStaleSearchHitIgnored(t *testing.T) {
	tl, h := pastedTool(t, `{"first":{"x":1},"target":{"needle":2}}`)
	d := tl.Active()
	var hit tool.Hit
	searchDocument(tl, t.Context(), d, "needle", new([]byte), new([]byte), func(x tool.Hit) bool {
		hit = x
		return false
	}, func(s int, p []PathSeg, title string) tool.Hit { return tl.hit(d, s, p, title) })
	if hit.Action == nil {
		t.Fatal("no hit")
	}
	tl.rebuild()
	tl.selRow = tl.rowIndex(childOf(t, d, d.Root(), 0).Start)
	tl.deleteSelectedEntry()
	tl.closeRetired()
	hit.Action(h)
	nd := tl.Active()
	if nd.Err() != nil {
		t.Fatalf("stale jump broke the document: %v", nd.Err())
	}
	if !strings.Contains(lastNote(h), "out of date") {
		t.Fatalf("note = %q", lastNote(h))
	}
}

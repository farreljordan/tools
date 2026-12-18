package json

import (
	"strings"
	"testing"
)

// bigSiblings is an object whose second entry is a nested array larger than
// the 4MB the indexer measures inline, followed by more siblings.
func bigSiblings() string {
	var b strings.Builder
	b.WriteString(`{"first":1,"big":[`)
	item := `{"name":"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},`
	for b.Len() < 5<<20 {
		b.WriteString(item)
	}
	b.WriteString(`0],"after1":2,"after2":"three"}`)
	return b.String()
}

func TestSiblingsAfterLargeChildAreReachable(t *testing.T) {
	tl, _ := pastedTool(t, bigSiblings())
	d := tl.Active()
	root := d.Root()

	kids, complete, err := d.EnsureChildren(root, indexChunk)
	if err != nil || complete || len(kids) != 2 || !d.Blocked(root) {
		t.Fatalf("setup: kids=%d complete=%v blocked=%v err=%v", len(kids), complete, d.Blocked(root), err)
	}

	// The tree must offer a way past the large child, not end silently.
	tl.dirty = true
	tl.rebuild()
	more := -1
	for i, r := range tl.rows {
		if r.Kind == rowMore && r.Node.Start == root.Start {
			more = i
		}
	}
	if more < 0 {
		t.Fatal("no load-more row after a large child: later siblings are unreachable")
	}

	tl.loadMore(root)
	kids, complete = d.Children(root)
	if !complete || len(kids) != 4 {
		t.Fatalf("after load more: kids=%d complete=%v, want 4 and complete", len(kids), complete)
	}
	if got := string(d.Data()[kids[3].KeyStart:kids[3].KeyEnd]); got != `"after2"` {
		t.Fatalf("last key = %s", got)
	}
	if kids[1].End == 0 || d.Data()[kids[1].End-1] != ']' {
		t.Fatalf("large child end not measured: %d", kids[1].End)
	}
}

func TestLoadAllPastLargeChildTerminates(t *testing.T) {
	d := openStr(t, bigSiblings())
	kids, err := d.LoadAll(d.Root())
	if err != nil || len(kids) != 4 {
		t.Fatalf("LoadAll: kids=%d err=%v", len(kids), err)
	}
}

func TestJumpPastLargeChild(t *testing.T) {
	src := bigSiblings()
	d := openStr(t, src)
	target := strings.LastIndex(src, `"three"`)
	if !loadUntil(d, d.Root(), target, 5000) {
		t.Fatal("loadUntil could not reach a sibling after the large child")
	}
}

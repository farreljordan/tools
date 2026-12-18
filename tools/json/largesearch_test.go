package json

import (
	"testing"

	"github.com/farreljordan/tools/internal/tool"
)

// Search must not stop at the first malformed byte of a file whose
// structure has not been checked yet: matches after it are still found.
func TestSearchContinuesPastBrokenJSON(t *testing.T) {
	path, bad := largeFile(t, true)
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	tl := New()
	tl.addDocument(d)
	if d.Err() != nil {
		t.Fatal("setup: the structure should not be known to be broken yet")
	}
	var hits []tool.Hit
	searchDocument(tl, t.Context(), d, "needle", new([]byte), new([]byte), func(h tool.Hit) bool {
		hits = append(hits, h)
		return true
	}, func(s int, p []PathSeg, title string) tool.Hit {
		if s < bad {
			t.Errorf("hit at %d is before the needle", s)
		}
		return tl.hit(d, s, p, title)
	})
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want the needle after the stray comma", len(hits))
	}
}

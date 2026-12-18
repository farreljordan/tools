package json

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
)

// Find counts every match and Next walks through all of them, past the
// first page of collected hits.
func TestFindReachesEveryMatch(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	const total = 1300
	for i := 0; i < total; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"needle":%d}`, i)
	}
	b.WriteString("]")
	tl, h := pastedTool(t, b.String())
	tl.findEditor.SetText("needle")
	tl.startFind(layout.Context{})
	deadline := time.Now().Add(10 * time.Second)
	for {
		tl.findMu.Lock()
		counted, n, paused := tl.findCounted, tl.findTotal, tl.findPaused
		tl.findMu.Unlock()
		if counted && paused {
			if n != total {
				t.Fatalf("counted %d matches, want %d", n, total)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("find did not count and pause: counted=%v total=%d paused=%v", counted, n, paused)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got := len(tl.findHits); got != findPage {
		t.Fatalf("first page holds %d hits, want %d", got, findPage)
	}
	for i := 1; i <= total; i++ {
		// At the end of a page one press may only fetch the next page; a
		// user presses again. Next must never repeat or skip a match.
		cur := 0
		for try := 0; try < 2000 && cur != i; try++ {
			tl.activateFind(h)
			tl.findMu.Lock()
			cur = tl.findCur
			tl.findMu.Unlock()
			if cur != i && cur != i-1 {
				t.Fatalf("Next #%d jumped to match %d", i, cur)
			}
			if cur != i {
				time.Sleep(time.Millisecond)
			}
		}
		if cur != i {
			t.Fatalf("Next #%d is stuck on match %d", i, cur)
		}
	}
	// Every match collected: the next press wraps to the first.
	tl.activateFind(h)
	if tl.findCur != 1 {
		t.Fatalf("after the last match Next went to %d, want 1", tl.findCur)
	}
}

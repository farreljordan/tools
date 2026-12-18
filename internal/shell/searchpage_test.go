package shell

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

// Search results come a page at a time: the palette stops at a page, says so,
// and fetches the next one when the selection reaches the end, until every
// match is listed.
func TestSearchPalettePages(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	d := newDriver(t, 1200, 800, theme.Dark, 1, t.TempDir(), "searchpage")
	var b strings.Builder
	b.WriteString("[")
	const total = 650
	for i := 0; i < total; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"needle":%d}`, i)
	}
	b.WriteString("]")
	d.clip = b.String()
	d.click("Paste from clipboard")
	d.key("K", key.ModShortcut)
	d.typeText("needle")

	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s: %s", what, d.labels())
			}
			d.frame()
			time.Sleep(5 * time.Millisecond)
		}
	}
	count := func() int {
		d.a.search.mu.Lock()
		defer d.a.search.mu.Unlock()
		return len(d.a.search.results)
	}
	waitFor("first page", func() bool { return d.hasLabel("200+ · scroll for more") })
	if n := count(); n != searchPage {
		t.Fatalf("first page has %d results, want %d", n, searchPage)
	}
	for i := 0; i < 10 && !d.hasLabel(fmt.Sprintf("%d results", total)); i++ {
		d.a.search.selectTo(1<<30, d.a)
		n := count()
		waitFor("next page", func() bool { return count() > n || d.hasLabel(fmt.Sprintf("%d results", total)) })
	}
	waitFor("all results", func() bool { return d.hasLabel(fmt.Sprintf("%d results", total)) })
}

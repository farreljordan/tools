package diffview

import (
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/ui"
)

// TestLongLineSplitsIntoVisualRows guards minified diffs: a single 40KB line
// must become many list rows so the list scrollbar can reach the whole diff.
func TestLongLineSplitsIntoVisualRows(t *testing.T) {
	th := theme.Get(theme.Dark)
	r := ui.New(th)
	var ops op.Ops
	gtx := layout.Context{
		Ops:    &ops,
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	charW := r.Measure(gtx, "0", th.Type.Code, true).X
	if charW <= 0 {
		t.Fatal("no character width")
	}
	v := &View{}
	v.build(gtx, th, []textdiff.Line{{Kind: textdiff.Context, Text: strings.Repeat("x", 5000)}}, 800, charW)
	if len(v.rows) < 10 {
		t.Fatalf("5000-char line produced %d visual rows, want many", len(v.rows))
	}
}

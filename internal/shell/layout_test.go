package shell

import (
	"image"
	"runtime"
	"testing"
	"time"

	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools"
)

func testApp(t *testing.T) *App {
	t.Helper()
	reg := tool.NewRegistry()
	for _, tl := range tools.All() {
		reg.Register(tl)
	}
	if reg.Len() != 5 {
		t.Fatalf("stage 1 wants 5 registered tools, got %d", reg.Len())
	}
	return newApp(reg)
}

func testContext(t *testing.T, ops *op.Ops) layout.Context {
	t.Helper()
	return layout.Context{
		Constraints: layout.Exact(image.Pt(1180, 760)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Ops:         ops,
	}
}

// TestShellRendersEveryRegisteredTool proves the rail/router/main area work
// without a GPU and without any tool-specific shell code.
func TestShellRendersEveryRegisteredTool(t *testing.T) {
	a := testApp(t)
	var ops op.Ops
	gtx := testContext(t, &ops)
	for i := range a.reg.Tools() {
		a.selected = i
		ops.Reset()
		a.layout(gtx)
	}
}

// TestInteractionBudget measures complete shell layout (rail, content, theme,
// tool view) over 200 frames. It is the CPU half of the 16ms interaction gate;
// GPU submission is measured in the running app.
func TestInteractionBudget(t *testing.T) {
	a := testApp(t)
	var ops op.Ops
	gtx := testContext(t, &ops)
	// Warm caches: fonts, glyphs, shadow state.
	for i := 0; i < 10; i++ {
		ops.Reset()
		a.layout(gtx)
	}
	const frames = 200
	var total time.Duration
	var worst time.Duration
	for i := 0; i < frames; i++ {
		a.selected = i % a.reg.Len()
		ops.Reset()
		start := time.Now()
		a.layout(gtx)
		d := time.Since(start)
		total += d
		if d > worst {
			worst = d
		}
	}
	avg := total / frames
	t.Logf("layout: avg=%s worst=%s over %d frames", avg, worst, frames)
	if avg > 16*time.Millisecond {
		t.Fatalf("layout budget exceeded: avg %s", avg)
	}

	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("app heap after layout: %.1fMB (sys %.1fMB)", float64(m.HeapAlloc)/(1<<20), float64(m.Sys)/(1<<20))
	if m.HeapAlloc > 60<<20 {
		t.Fatalf("idle heap over 60MB: %d", m.HeapAlloc)
	}
}

// TestSearchPaletteRenders checks the shell-owned search field and empty state.
func TestSearchPaletteRenders(t *testing.T) {
	a := testApp(t)
	a.openSearch(layout.Context{})
	a.search.editor.SetText("anything")
	a.search.start(a, "anything")
	var ops op.Ops
	gtx := testContext(t, &ops)
	a.layout(gtx)
	if !a.search.open {
		t.Fatal("search should be open")
	}
}

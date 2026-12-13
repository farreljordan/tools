package diff

import (
	"image"
	"runtime"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/textdiff"
	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type fakeHost struct{}

func (*fakeHost) Invalidate()             {}
func (*fakeHost) SelectTool(string)       {}
func (*fakeHost) CaptureKeyboard(bool)    {}
func (*fakeHost) CaptureTab(bool)         {}
func (*fakeHost) OpenSearch()             {}
func (*fakeHost) Notify(string, ui.Level) {}

// TestTabIndentsEditor drives Tab and Shift+Tab through the real CodeArea key
// handlers used by the Diff tool.
func TestTabIndentsEditor(t *testing.T) {
	ui.SetIndentWidth(4)
	defer ui.SetIndentWidth(4)
	runtime.LockOSThread()
	tl := New()
	tl.a.Editor.SetText("abc")
	tl.a.TextChanged()
	tl.b.Editor.SetText("xyz")
	tl.b.TextChanged()

	th := theme.Get(theme.Dark)
	r := ui.New(th)
	var router input.Router
	var ops op.Ops
	size := image.Pt(900, 700)
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Source:      router.Source(),
	}
	env := tool.Env{Theme: th, UI: r, Host: &fakeHost{}, Active: true, Bounds: image.Rectangle{Max: size}}
	frame := func() {
		ops.Reset()
		tl.layout(gtx, env)
		router.Frame(&ops)
	}
	frame()
	frame()
	// Put the caret at the start and press Tab.
	tl.a.Editor.SetCaret(0, 0)
	router.Queue(key.Event{Name: key.NameTab, State: key.Press})
	router.Queue(key.Event{Name: key.NameTab, State: key.Release})
	frame()
	frame()
	if got := tl.a.Editor.Text(); got != "    abc" {
		t.Fatalf("Tab = %q, want four spaces", got)
	}
	// Shift+Tab at the caret removes the indent.
	router.Queue(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press})
	router.Queue(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Release})
	frame()
	frame()
	if got := tl.a.Editor.Text(); got != "abc" {
		t.Fatalf("Shift+Tab = %q, want abc", got)
	}
}

// TestDiffUpdatesInSameFrame types into pane A and renders exactly one frame.
// The diff below must already show the new character; otherwise the tool has
// to wait for the next input event (or a caret blink), which readers see as
// highlight lag.
func TestDiffUpdatesInSameFrame(t *testing.T) {
	runtime.LockOSThread()
	tl := New()
	tl.a.Editor.SetText("a")
	tl.a.TextChanged()
	tl.b.Editor.SetText("b")
	tl.b.TextChanged()

	th := theme.Get(theme.Dark)
	r := ui.New(th)
	var router input.Router
	var ops op.Ops
	size := image.Pt(900, 700)
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Now:         time.Now(),
		Locale:      system.Locale{Language: "en", Direction: system.LTR},
		Source:      router.Source(),
	}
	env := tool.Env{Theme: th, UI: r, Host: &fakeHost{}, Active: true, Bounds: image.Rectangle{Max: size}}
	frame := func() {
		ops.Reset()
		tl.layout(gtx, env)
		router.Frame(&ops)
	}
	frame()
	frame()

	router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 1}, Text: "c"})
	router.Queue(key.SelectionEvent{Start: 1, End: 1})
	frame() // routes the edit to the focused editor
	frame() // this frame drains the edit and refreshes the diff below

	if got := tl.a.Editor.Text(); got != "c" {
		t.Fatalf("pane A = %q, want c", got)
	}
	var del, ins bool
	for _, l := range tl.lines {
		if l.Kind == textdiff.Delete && l.Text == "c" {
			del = true
		}
		if l.Kind == textdiff.Insert && l.Text == "b" {
			ins = true
		}
	}
	if !del || !ins {
		t.Fatalf("diff did not update in the same frame: %+v", tl.lines)
	}
}

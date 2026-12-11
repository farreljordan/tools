// Package tool defines the contract between the shell and its tools.
//
// A tool never imports the shell. It declares its name, icon, search provider
// and root view; the shell owns the rail, routing, global search field and
// keyboard focus. Adding a tool requires a folder under tools/ and one line in
// tools/registry.go.
package tool

import (
	"context"
	"image"

	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/ui"
)

// Icon is a tiny glyph rendered inside the rail tile. Keeping it textual means
// a new tool carries its own icon without the shell learning a new icon set.
type Icon struct {
	Glyph string
}

// Host is the small surface a tool may call back into. It deliberately does
// not expose shell state.
type Host interface {
	// Invalidate asks for a new frame. It is safe to call from any goroutine.
	Invalidate()
	// SelectTool routes the shell to a registered tool by ID.
	SelectTool(id string)
	// CaptureKeyboard tells the shell to yield Escape/Tab/arrow keys to the
	// active tool. Tools that open a text field use it so shell shortcuts do
	// not steal typing. Cmd/Ctrl+K remains global.
	CaptureKeyboard(on bool)
	// OpenSearch opens the shell-owned global search palette.
	OpenSearch()
}

// Env is passed to a tool's root view on every frame.
type Env struct {
	Theme *theme.Theme
	UI    *ui.Renderer
	Host  Host
	// Active is true when the tool owns the keyboard (content pane focused and
	// the global search palette is closed).
	Active bool
	// Bounds is the content rectangle available to the tool.
	Bounds image.Rectangle
}

// Hit is one search result produced by a tool.
type Hit struct {
	// Title is the primary line, e.g. the matched key, value or document name.
	Title string
	// Detail is the secondary line, e.g. "file.json · $.items[3].name".
	Detail string
	// Target is an optional tool-specific byte offset, used for local find.
	Target int
	// Action runs on the UI goroutine when the result is activated.
	Action func(Host)
}

// Yield receives a hit. It returns false when the shell no longer wants
// results (palette closed, query superseded or enough hits collected).
type Yield func(Hit) bool

// Searcher is a tool's only search hook. The shell runs it off the UI
// goroutine, owns the field and the results list, and cancels it when the
// query changes. A tool must not render or implement its own search UI.
type Searcher interface {
	Search(ctx context.Context, query string, yield Yield)
}

// Tool is the whole contract.
type Tool interface {
	// ID is stable, lowercase and used for routing.
	ID() string
	// Name is the human label in the rail and search.
	Name() string
	// Hint is a one-line description used on the tool's landing view.
	Hint() string
	// Icon is the rail glyph.
	Icon() Icon
	// View returns the tool's root widget. It is called once per frame.
	View(env Env) layout.Widget
	// Search returns nil when the tool has nothing to search.
	Search() Searcher
}

// Registry holds the registered tools in rail order.
type Registry struct {
	tools []Tool
	byID  map[string]Tool
}

func NewRegistry() *Registry {
	return &Registry{byID: map[string]Tool{}}
}

// Register adds a tool. Duplicate or empty IDs are programming errors.
func (r *Registry) Register(t Tool) *Registry {
	if t == nil {
		panic("tool: nil tool")
	}
	id := t.ID()
	if id == "" {
		panic("tool: empty ID")
	}
	if _, ok := r.byID[id]; ok {
		panic("tool: duplicate ID " + id)
	}
	r.tools = append(r.tools, t)
	r.byID[id] = t
	return r
}

func (r *Registry) Tools() []Tool { return r.tools }

func (r *Registry) Get(id string) (Tool, bool) {
	t, ok := r.byID[id]
	return t, ok
}

func (r *Registry) Len() int { return len(r.tools) }

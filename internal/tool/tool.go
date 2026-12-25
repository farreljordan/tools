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
	// CaptureKeyboard tells the shell to yield Escape/arrow keys to the
	// active tool. Tools that open a text field use it so shell shortcuts do
	// not steal typing. Cmd/Ctrl+K remains global.
	CaptureKeyboard(on bool)
	// CaptureTab tells the shell to yield Tab/Shift+Tab to the active tool so
	// a text editor can indent a selection. Escape still moves focus.
	CaptureTab(on bool)
	// OpenSearch opens the shell-owned global search palette.
	OpenSearch()
	// Notify shows a short toast in the bottom-right corner. It auto-dismisses,
	// never takes keyboard focus and is safe to call from any goroutine.
	Notify(msg string, level ui.Level)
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

// SettingKind is the control the shell draws for a Setting.
type SettingKind uint8

const (
	// SettingToggle is an on/off checkbox; Set receives 1 or 0.
	SettingToggle SettingKind = iota
	// SettingChoice is a segmented choice of Options; Set receives the index.
	SettingChoice
)

// Setting describes one preference. Tools only describe and apply settings;
// the shell owns the Settings page and draws every tool's section with the
// same controls, so settings look the same in every tool.
type Setting struct {
	Label string
	// Hint is one short line under the label. Leave it empty when the label
	// says it all.
	Hint string
	// Shortcut is the key that does the same without opening Settings.
	Shortcut string
	Kind     SettingKind
	// On is the current value of a toggle.
	On bool
	// Options and Choice describe a choice.
	Options []string
	Choice  int
	// Set applies (and persists) a new value.
	Set func(v int)
}

// Configurable is optional. A tool with preferences implements it; the
// shell lists them under the tool's name on the Settings page. Settings is
// called every frame the page is open, so it reports current values.
type Configurable interface {
	Settings() []Setting
}

// Command is one thing a tool can do right now.
type Command struct {
	Label    string
	Shortcut string
	Icon     ui.Icon
	Disabled bool
	// Run executes on the UI goroutine at the start of a frame, after the
	// palette has closed and given the keyboard back.
	Run func(gtx layout.Context)
}

// Commander is optional. The search palette lists the open tool's commands
// above the search results, so anything the tool can do is a few letters
// away. Commands is called on the UI goroutine while the palette is open.
type Commander interface {
	Commands() []Command
}

// Closer is optional. A tool that owns OS resources (memory-mapped files,
// temporary files) implements it so the shell can release them when the window
// closes. On Windows a mapped file cannot be removed until it is unmapped.
type Closer interface {
	Close()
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

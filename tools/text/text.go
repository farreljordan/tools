package text

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

// Tool is a registered stub. Its only job in Stage 1 is to prove the shell is
// genuinely modular: no shell file mentions it.
type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "text" }
func (Tool) Name() string { return "Text" }
func (Tool) Hint() string { return "Case, lines, trim and transform plain text" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "Aa"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "Aa", "Text utilities",
			"Registered through the Tool interface. The shell sees only its name, icon, search provider and root view.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

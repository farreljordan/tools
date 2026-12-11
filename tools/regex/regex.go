package regex

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "regex" }
func (Tool) Name() string { return "Regex" }
func (Tool) Hint() string { return "Test expressions against sample input" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: ".*"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, ".*", "Regex",
			"Stub number four. Tools supply searchable items to the shell; none of them draws a search field of its own.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

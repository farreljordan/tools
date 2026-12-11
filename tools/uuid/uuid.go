package uuid

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "uuid" }
func (Tool) Name() string { return "UUID" }
func (Tool) Hint() string { return "Generate and inspect identifiers" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "id"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "id", "UUID",
			"The fifth stub. Five tools, zero shell edits, one shared window and one shared search field.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

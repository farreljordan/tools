package diff

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "diff" }
func (Tool) Name() string { return "Diff" }
func (Tool) Hint() string { return "Compare two texts line by line" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "±"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "±", "Diff",
			"A stub tool. Deleting this folder and its one registration line leaves the shell building and running.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

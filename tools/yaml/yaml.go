package yaml

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "yaml" }
func (Tool) Name() string { return "YAML" }
func (Tool) Hint() string { return "Inspect YAML documents" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "Y"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "Y", "YAML",
			"Contract stub, compiled only with -tags stubtools.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

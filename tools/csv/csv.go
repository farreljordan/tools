package csv

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "csv" }
func (Tool) Name() string { return "CSV" }
func (Tool) Hint() string { return "Inspect tabular data" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "≡"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "≡", "CSV",
			"Contract stub, compiled only with -tags stubtools.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

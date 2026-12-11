package base64

import (
	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

type Tool struct{}

func New() tool.Tool { return Tool{} }

func (Tool) ID() string   { return "base64" }
func (Tool) Name() string { return "Base64" }
func (Tool) Hint() string { return "Encode and decode Base64 payloads" }
func (Tool) Icon() tool.Icon {
	return tool.Icon{Glyph: "64"}
}

func (Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return env.UI.EmptyState(gtx, "64", "Base64",
			"Another stub behind the same interface. Search, routing, focus and theme are shell concerns.")
	}
}

func (Tool) Search() tool.Searcher { return nil }

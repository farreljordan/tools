package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var (
	searchIcon = mustIcon(icons.ActionSearch)
	themeIcon  = mustIcon(icons.ActionSettingsBrightness)
)

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

func iconAt(gtx layout.Context, ic *widget.Icon, col color.NRGBA, size int) layout.Dimensions {
	defer clip.Rect(image.Rect(0, 0, size, size)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return ic.Layout(gtx, col)
}

// SearchIcon draws the shell's search affordance.
func (r *Renderer) SearchIcon(gtx layout.Context, col color.NRGBA, size unit.Dp) layout.Dimensions {
	return iconAt(gtx, searchIcon, col, gtx.Dp(size))
}

// ThemeIcon draws the light/dark toggle affordance.
func (r *Renderer) ThemeIcon(gtx layout.Context, col color.NRGBA, size unit.Dp) layout.Dimensions {
	return iconAt(gtx, themeIcon, col, gtx.Dp(size))
}

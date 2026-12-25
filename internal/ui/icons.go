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

// Icon draws a square glyph of size px in col at the origin.
type Icon func(gtx layout.Context, col color.NRGBA, size int)

var (
	searchIcon = mustIcon(icons.ActionSearch)
)

// The app's icon set: Material Design glyphs for the conventional actions,
// plus two drawn ones (sidebar and side panel) that Material lacks. The same
// action has the same icon in the toolbar, menus, side panel and palette.
var (
	IconSearch      = mdIcon(searchIcon)
	IconUndo        = mdIcon(mustIcon(icons.ContentUndo))
	IconRedo        = mdIcon(mustIcon(icons.ContentRedo))
	IconCopy        = mdIcon(mustIcon(icons.ContentContentCopy))
	IconSave        = mdIcon(mustIcon(icons.ContentSave))
	IconEdit        = mdIcon(mustIcon(icons.EditorModeEdit))
	IconLibrary     = mdIcon(mustIcon(icons.FileFolderOpen))
	IconExpandAll   = mdIcon(mustIcon(icons.NavigationUnfoldMore))
	IconCollapseAll = mdIcon(mustIcon(icons.NavigationUnfoldLess))
	IconClose       = mdIcon(mustIcon(icons.NavigationClose))
	IconUp          = mdIcon(mustIcon(icons.NavigationExpandLess))
	IconDown        = mdIcon(mustIcon(icons.NavigationExpandMore))
	IconAdd         = mdIcon(mustIcon(icons.ContentAdd))
	IconSettings    = mdIcon(mustIcon(icons.ActionSettings))
	IconSwap        = mdIcon(mustIcon(icons.ActionSwapHoriz))
	IconClear       = mdIcon(mustIcon(icons.ContentDeleteSweep))
	IconImage       = mdIcon(mustIcon(icons.ImageImage))
	IconVisible     = mdIcon(mustIcon(icons.ActionVisibility))
	IconHidden      = mdIcon(mustIcon(icons.ActionVisibilityOff))
	IconUpdate      = mdIcon(mustIcon(icons.ActionSystemUpdateAlt))
	IconCheck       = mdIcon(mustIcon(icons.NavigationCheck))
	IconPaste       = mdIcon(mustIcon(icons.ContentContentPaste))
	IconFile        = mdIcon(mustIcon(icons.ActionDescription))
	IconFolder      = mdIcon(mustIcon(icons.FileFolder))
	IconNewFolder   = mdIcon(mustIcon(icons.FileCreateNewFolder))
	IconOpenFile    = mdIcon(mustIcon(icons.EditorInsertDriveFile))
	IconNewFile     = mdIcon(mustIcon(icons.ActionNoteAdd))
	IconDelete      = mdIcon(mustIcon(icons.ActionDelete))
	IconCut         = mdIcon(mustIcon(icons.ContentContentCut))
	IconSelectAll   = mdIcon(mustIcon(icons.ContentSelectAll))
	IconDuplicate   = mdIcon(mustIcon(icons.ImageControlPointDuplicate))
	IconInside      = mdIcon(mustIcon(icons.NavigationSubdirectoryArrowRight))
	IconRename      = mdIcon(mustIcon(icons.EditorTitle))
	IconLink        = mdIcon(mustIcon(icons.ContentLink))
	IconPretty      = mdIcon(mustIcon(icons.EditorFormatIndentIncrease))
	IconMinify      = mdIcon(mustIcon(icons.EditorShortText))
	IconEscape      = mdIcon(mustIcon(icons.EditorFormatQuote))
	IconUnescape    = mdIcon(mustIcon(icons.EditorFormatClear))
	IconReplace     = mdIcon(mustIcon(icons.ActionFindReplace))
	IconValidate    = mdIcon(mustIcon(icons.ActionSpellcheck))
	IconNumbers     = mdIcon(mustIcon(icons.EditorFormatListNumbered))
	IconTree        = mdIcon(mustIcon(icons.ActionTOC))
	IconCode        = mdIcon(mustIcon(icons.ActionCode))
	IconCompare     = mdIcon(mustIcon(icons.ActionCompareArrows))
	IconSun         = mdIcon(mustIcon(icons.ImageWBSunny))
	IconMoon        = mdIcon(mustIcon(icons.ImageBrightness3))
	IconTextSize    = mdIcon(mustIcon(icons.EditorFormatSize))
	IconRefresh     = mdIcon(mustIcon(icons.NavigationRefresh))
	IconMinus       = mdIcon(mustIcon(icons.ContentRemove))
	IconReport      = mdIcon(mustIcon(icons.ActionBugReport))
	IconInfo        = mdIcon(mustIcon(icons.ActionInfoOutline))
	IconWarning     = mdIcon(mustIcon(icons.AlertWarning))
	IconError       = mdIcon(mustIcon(icons.AlertError))
	IconSuccess     = mdIcon(mustIcon(icons.ActionCheckCircle))
	// IconPanelRight / IconPanelLeft: a window with a side pane, filled when
	// the pane is shown (the convention in VS Code and macOS apps).
	IconPanelRight   = panelIcon(true, false)
	IconPanelLeft    = panelIcon(false, false)
	IconPanelRightOn = panelIcon(true, true)
	IconPanelLeftOn  = panelIcon(false, true)
)

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

func mdIcon(ic *widget.Icon) Icon {
	return func(gtx layout.Context, col color.NRGBA, size int) {
		iconAt(gtx, ic, col, size)
	}
}

func panelIcon(right, filled bool) Icon {
	return func(gtx layout.Context, col color.NRGBA, size int) {
		// Material glyphs sit in a 24-unit box with 2-3 units of padding;
		// match that so drawn and font icons look the same size.
		u := float32(size) / 24
		px := func(v float32) int { return int(v*u + 0.5) }
		outer := image.Rect(px(3), px(4.5), px(21), px(19.5))
		stroke := max(1, px(1.6))
		Border(gtx, col, outer, px(2.5), stroke)
		paneW := px(6)
		var pane image.Rectangle
		if right {
			x := outer.Max.X - paneW
			Fill(gtx, col, image.Rect(x, outer.Min.Y, x+stroke, outer.Max.Y))
			pane = image.Rect(x+stroke, outer.Min.Y+stroke, outer.Max.X-stroke, outer.Max.Y-stroke)
		} else {
			x := outer.Min.X + paneW
			Fill(gtx, col, image.Rect(x-stroke, outer.Min.Y, x, outer.Max.Y))
			pane = image.Rect(outer.Min.X+stroke, outer.Min.Y+stroke, x-stroke, outer.Max.Y-stroke)
		}
		if filled {
			c := col
			c.A = c.A / 2
			Fill(gtx, c, pane)
		}
	}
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

// IconBox lays an icon out as a size×size widget, for use inside a Flex.
func IconBox(gtx layout.Context, ic Icon, col color.NRGBA, size unit.Dp) layout.Dimensions {
	sz := gtx.Dp(size)
	ic(gtx, col, sz)
	return layout.Dimensions{Size: image.Pt(sz, sz)}
}

// Package theme is the single source of truth for colours, spacing and type.
// Shell and tools both read from it; neither owns it.
package theme

import (
	"image/color"

	"gioui.org/unit"
)

// Mode selects a palette.
type Mode int

const (
	Dark Mode = iota
	Light
)

func (m Mode) String() string {
	if m == Light {
		return "light"
	}
	return "dark"
}

// Palette is duplicated nowhere else. Every colour in the app comes from here.
type Palette struct {
	Bg          color.NRGBA
	Rail        color.NRGBA
	Panel       color.NRGBA
	PanelRaised color.NRGBA
	Border      color.NRGBA
	BorderSoft  color.NRGBA
	Fg          color.NRGBA
	Muted       color.NRGBA
	Faint       color.NRGBA
	Accent      color.NRGBA
	AccentSoft  color.NRGBA
	AccentFg    color.NRGBA
	// AccentText is the accent for text and icons on Bg, Panel or AccentSoft.
	AccentText  color.NRGBA
	Focus       color.NRGBA
	Selection   color.NRGBA
	Success     color.NRGBA
	Warning     color.NRGBA
	Error       color.NRGBA
	SuccessSoft color.NRGBA
	WarningSoft color.NRGBA
	ErrorSoft   color.NRGBA
	Shadow      color.NRGBA
	Scrim       color.NRGBA
	// Syntax colours.
	Key     color.NRGBA
	String  color.NRGBA
	Number  color.NRGBA
	Bool    color.NRGBA
	Null    color.NRGBA
	Punct   color.NRGBA
	MatchBg color.NRGBA
}

var dark = Palette{
	Bg:          color.NRGBA{R: 0x12, G: 0x14, B: 0x19, A: 0xff},
	Rail:        color.NRGBA{R: 0x0d, G: 0x0f, B: 0x13, A: 0xff},
	Panel:       color.NRGBA{R: 0x17, G: 0x1a, B: 0x21, A: 0xff},
	PanelRaised: color.NRGBA{R: 0x23, G: 0x29, B: 0x36, A: 0xff},
	Border:      color.NRGBA{R: 0x2e, G: 0x34, B: 0x40, A: 0xff},
	BorderSoft:  color.NRGBA{R: 0x22, G: 0x27, B: 0x30, A: 0xff},
	Fg:          color.NRGBA{R: 0xec, G: 0xef, B: 0xf4, A: 0xff},
	Muted:       color.NRGBA{R: 0xa3, G: 0xab, B: 0xb8, A: 0xff},
	Faint:       color.NRGBA{R: 0x80, G: 0x8a, B: 0x9a, A: 0xff},
	Accent:      color.NRGBA{R: 0x5b, G: 0x8d, B: 0xff, A: 0xff},
	AccentSoft:  color.NRGBA{R: 0x1d, G: 0x2a, B: 0x47, A: 0xff},
	AccentFg:    color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	AccentText:  color.NRGBA{R: 0x7a, G: 0xa5, B: 0xff, A: 0xff},
	Focus:       color.NRGBA{R: 0x8a, G: 0xb4, B: 0xff, A: 0xff},
	Selection:   color.NRGBA{R: 0x1f, G: 0x2d, B: 0x4a, A: 0xff},
	Success:     color.NRGBA{R: 0x6f, G: 0xcf, B: 0x8a, A: 0xff},
	Warning:     color.NRGBA{R: 0xf0, G: 0xb4, B: 0x5e, A: 0xff},
	Error:       color.NRGBA{R: 0xf2, G: 0x7c, B: 0x7c, A: 0xff},
	SuccessSoft: color.NRGBA{R: 0x17, G: 0x2e, B: 0x22, A: 0xff},
	WarningSoft: color.NRGBA{R: 0x33, G: 0x29, B: 0x15, A: 0xff},
	ErrorSoft:   color.NRGBA{R: 0x3a, G: 0x1d, B: 0x20, A: 0xff},
	Shadow:      color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x50},
	Scrim:       color.NRGBA{R: 0x05, G: 0x07, B: 0x0a, A: 0xa0},
	Key:         color.NRGBA{R: 0x8e, G: 0xc4, B: 0xff, A: 0xff},
	String:      color.NRGBA{R: 0xa8, G: 0xdb, B: 0x9e, A: 0xff},
	Number:      color.NRGBA{R: 0xf0, G: 0xb8, B: 0x7c, A: 0xff},
	Bool:        color.NRGBA{R: 0xd4, G: 0xa5, B: 0xf5, A: 0xff},
	Null:        color.NRGBA{R: 0x99, G: 0xa3, B: 0xb2, A: 0xff},
	Punct:       color.NRGBA{R: 0x8b, G: 0x95, B: 0xa3, A: 0xff},
	MatchBg:     color.NRGBA{R: 0x4d, G: 0x3c, B: 0x12, A: 0xff},
}

var light = Palette{
	Bg:          color.NRGBA{R: 0xfa, G: 0xfb, B: 0xfc, A: 0xff},
	Rail:        color.NRGBA{R: 0xf0, G: 0xf2, B: 0xf5, A: 0xff},
	Panel:       color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	PanelRaised: color.NRGBA{R: 0xe9, G: 0xee, B: 0xf6, A: 0xff},
	Border:      color.NRGBA{R: 0xd5, G: 0xdb, B: 0xe3, A: 0xff},
	BorderSoft:  color.NRGBA{R: 0xe6, G: 0xe9, B: 0xee, A: 0xff},
	Fg:          color.NRGBA{R: 0x17, G: 0x1a, B: 0x20, A: 0xff},
	Muted:       color.NRGBA{R: 0x4f, G: 0x58, B: 0x66, A: 0xff},
	Faint:       color.NRGBA{R: 0x66, G: 0x70, B: 0x80, A: 0xff},
	Accent:      color.NRGBA{R: 0x2b, G: 0x66, B: 0xe8, A: 0xff},
	AccentSoft:  color.NRGBA{R: 0xe6, G: 0xee, B: 0xfd, A: 0xff},
	AccentFg:    color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	AccentText:  color.NRGBA{R: 0x24, G: 0x59, B: 0xd0, A: 0xff},
	Focus:       color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0xff},
	Selection:   color.NRGBA{R: 0xe3, G: 0xec, B: 0xfd, A: 0xff},
	Success:     color.NRGBA{R: 0x1a, G: 0x7f, B: 0x37, A: 0xff},
	Warning:     color.NRGBA{R: 0x9a, G: 0x62, B: 0x00, A: 0xff},
	Error:       color.NRGBA{R: 0xc0, G: 0x26, B: 0x26, A: 0xff},
	SuccessSoft: color.NRGBA{R: 0xe5, G: 0xf5, B: 0xea, A: 0xff},
	WarningSoft: color.NRGBA{R: 0xfd, G: 0xf3, B: 0xdc, A: 0xff},
	ErrorSoft:   color.NRGBA{R: 0xfd, G: 0xe8, B: 0xe8, A: 0xff},
	Shadow:      color.NRGBA{R: 0x10, G: 0x18, B: 0x28, A: 0x22},
	Scrim:       color.NRGBA{R: 0x20, G: 0x28, B: 0x33, A: 0x55},
	Key:         color.NRGBA{R: 0x0b, G: 0x50, B: 0xa8, A: 0xff},
	String:      color.NRGBA{R: 0x0f, G: 0x6b, B: 0x3a, A: 0xff},
	Number:      color.NRGBA{R: 0x9a, G: 0x4d, B: 0x00, A: 0xff},
	Bool:        color.NRGBA{R: 0x6a, G: 0x23, B: 0x9a, A: 0xff},
	Null:        color.NRGBA{R: 0x6b, G: 0x72, B: 0x80, A: 0xff},
	Punct:       color.NRGBA{R: 0x5d, G: 0x66, B: 0x74, A: 0xff},
	MatchBg:     color.NRGBA{R: 0xff, G: 0xe9, B: 0xa8, A: 0xff},
}

// Spacing is the only set of paddings and gaps used by the shell and tools.
type Spacing struct {
	XXS unit.Dp
	XS  unit.Dp
	S   unit.Dp
	M   unit.Dp
	L   unit.Dp
	XL  unit.Dp
	XXL unit.Dp
}

var spacing = Spacing{
	XXS: 2,
	XS:  4,
	S:   8,
	M:   12,
	L:   16,
	XL:  24,
	XXL: 32,
}

// Type is the type scale. Sizes are in sp.
type Type struct {
	Micro  unit.Sp
	Small  unit.Sp
	Code   unit.Sp
	Body   unit.Sp
	Medium unit.Sp
	Large  unit.Sp
	Title  unit.Sp
	Hero   unit.Sp
}

var typeScale = Type{
	Micro:  11,
	Small:  12,
	Code:   13,
	Body:   13.5,
	Medium: 15,
	Large:  17,
	Title:  20,
	Hero:   28,
}

// Theme is a value snapshot; switching modes never mutates a theme in use.
type Theme struct {
	Mode    Mode
	Palette Palette
	Space   Spacing
	Type    Type

	RailWidth    unit.Dp
	RowHeight    unit.Dp
	ControlSize  unit.Dp
	Radius       unit.Dp
	RadiusSmall  unit.Dp
	SearchWidth  unit.Dp
	SearchHeight unit.Dp
}

func newTheme(m Mode) *Theme {
	p := dark
	if m == Light {
		p = light
	}
	return &Theme{
		Mode:         m,
		Palette:      p,
		Space:        spacing,
		Type:         typeScale,
		RailWidth:    200,
		RowHeight:    28,
		ControlSize:  28,
		Radius:       8,
		RadiusSmall:  5,
		SearchWidth:  680,
		SearchHeight: 460,
	}
}

var (
	darkTheme  = newTheme(Dark)
	lightTheme = newTheme(Light)
)

// Get returns the shared immutable theme for a mode.
func Get(m Mode) *Theme {
	if m == Light {
		return lightTheme
	}
	return darkTheme
}

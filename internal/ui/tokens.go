// Package ui defines the Clipory panel's design tokens.
package ui

import (
	native "github.com/egoist/mygo/ui"
	"time"
)

const (
	PanelHeight     = 328
	ListPanelWidth  = 820
	ListPanelHeight = 520
	ListColumnWidth = 356
	ListRowHeight   = 40
	ListRowGap      = 2
	ListGroupHeight = 26
	ListIconSize    = 20
	ListIconPixels  = BitmapOversample * ListIconSize
	SurfaceOpacity  = .92
	BlurRadius      = 28
	Saturation      = 1.4
	CardWidth       = 280
	CardHeight      = 220
	CardGap         = 12
	FontCaption     = 11
	FontSmall       = 12
	FontBody        = 13
	FontSubtitle    = 15
	FontTitle       = 18
	FontDisplay     = 24
	SpaceXS         = 4
	SpaceS          = 8
	SpaceM          = 12
	SpaceL          = 16
	SpaceXL         = 20
	SpaceXXL        = 24
	RadiusS         = 6
	RadiusM         = 10
	RadiusL         = 14
	RadiusPill      = 999
	MotionFast      = 120 * time.Millisecond
	MotionNormal    = 180 * time.Millisecond
	MacShortcut     = "Alt+Space"
	WindowsShortcut = "Ctrl+Alt+V"
	DefaultTheme    = "dark"
)

var MotionCurve = native.CubicBezier(.2, .7, .3, 1)

type Palette struct {
	AccentSoftOpacity                                             float32
	Background, Surface, Surface2, Surface3, Border, BorderStrong string
	Text, Text2, Text3, Accent, AccentText, Favorite, Danger, OK  string
}

var Dark = Palette{
	Background: "#0E1014", Surface: "#161A21", Surface2: "#1D222B", Surface3: "#252B36",
	Border: "#2A313D", BorderStrong: "#3A4351", Text: "#E8EBF0", Text2: "#9AA4B2", Text3: "#6B7480",
	Accent: "#5B8CFF", AccentSoftOpacity: .16, AccentText: "#A9C2FF", Favorite: "#F5B544", Danger: "#FF6B6B", OK: "#4ADE80",
}
var Light = Palette{
	Background: "#F4F6FA", Surface: "#FFFFFF", Surface2: "#F2F4F8", Surface3: "#E8ECF3",
	Border: "#E1E5EC", BorderStrong: "#CBD2DC", Text: "#141821", Text2: "#5A6472", Text3: "#8A93A0",
	Accent: "#2F6BFF", AccentSoftOpacity: .10, AccentText: "#1E4FD6", Favorite: "#C98A12", Danger: "#D93A3A", OK: "#12A150",
}

const (
	SearchMaxWidth      = 420
	SearchWidthFraction = .46
	BitmapOversample    = 4
	SourceIconSize      = 32
	SourceIconPixels    = BitmapOversample * SourceIconSize
	SidebarIconSize     = 17
	ToolbarIconSize     = 18
	CardActionIconSize  = 16
	WordmarkWidth       = 108
	FocusHalo           = 3
	SelectionBorder     = 2
	PreviewWidth        = 680
	PreviewBodyHeight   = 340
	CardLines           = 7
	AccentBorderOpacity = .4
)

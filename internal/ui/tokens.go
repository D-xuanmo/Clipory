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
	SurfaceOpacity  = .82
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
	DefaultTheme    = "auto"
)

var MotionCurve = native.CubicBezier(.2, .7, .3, 1)

// Palette roles: Panel is the floating panel's backdrop, Card the raised
// record tiles on it. Hairline and CardShadow are translucent (#RRGGBBAA) so
// they read on both the opaque and the vibrancy backdrop.
type Palette struct {
	AccentSoftOpacity                                             float32
	Background, Surface, Surface2, Surface3, Border, BorderStrong string
	Panel, Card, Hairline, CardShadow                             string
	Text, Text2, Text3, Accent, AccentText, Favorite, Danger, OK  string
}

var Dark = Palette{
	Background: "#0E1014", Surface: "#171A20", Surface2: "#20242C", Surface3: "#2A2F38",
	Border: "#2A2F38", BorderStrong: "#3A404B", Text: "#ECEEF2", Text2: "#A0A7B3", Text3: "#6E7581",
	Panel: "#15181D", Card: "#1F232A", Hairline: "#FFFFFF14", CardShadow: "#00000059",
	Accent: "#6B97FF", AccentSoftOpacity: .18, AccentText: "#B3C8FF", Favorite: "#F5B544", Danger: "#FF6B6B", OK: "#4ADE80",
}
var Light = Palette{
	Background: "#F4F6FA", Surface: "#FFFFFF", Surface2: "#F1F2F5", Surface3: "#E6E8ED",
	Border: "#E3E5EA", BorderStrong: "#CDD1D8", Text: "#16181D", Text2: "#5B616C", Text3: "#8E949E",
	Panel: "#F2F3F6", Card: "#FFFFFF", Hairline: "#1018280F", CardShadow: "#10182814",
	Accent: "#2F6BFF", AccentSoftOpacity: .10, AccentText: "#1E4FD6", Favorite: "#D99A16", Danger: "#D93A3A", OK: "#12A150",
}

const (
	SearchMaxWidth      = 420
	SearchWidthFraction = .46
	BitmapOversample    = 4
	SourceIconSize      = 20
	// SourceIconPixels names cached icon files; it stays at its original
	// resolution so existing caches remain valid and icons stay crisp.
	SourceIconPixels    = 128
	SidebarIconSize     = 17
	ToolbarIconSize     = 18
	CardActionIconSize  = 15
	CardActionSize      = 22
	KindIconSize        = 14
	ToolbarButtonSize   = 30
	CardRadius          = 12
	WordmarkWidth       = 108
	FocusHalo           = 3
	SelectionBorder     = 2
	PreviewWidth        = 680
	PreviewBodyHeight   = 340
	CardLines           = 7
	AccentBorderOpacity = .4
)

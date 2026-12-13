package preferences

import (
	"github.com/egoist/mygo/ui"
)

const footerHeight = 52

// prefsPalette holds the Tarsier-inspired light/dark surface and semantic
// tokens for the preferences window.
type prefsPalette struct {
	dark           bool
	canvas         ui.Color
	sidebar        ui.Color
	card           ui.Color
	subtle         ui.Color
	control        ui.Color
	hover          ui.Color
	hairline       ui.Color
	cardShadow     ui.Color
	selectedFill   ui.Color
	selectedBorder ui.Color
	selectedShadow ui.Color
	segActiveFill  ui.Color
	segHoverFill   ui.Color
	text           ui.Color
	text2          ui.Color
	text3          ui.Color
	accent         ui.Color
	accentSolid    ui.Color
	accentPillFill ui.Color
	accentPillLine ui.Color
	danger         ui.Color
	dangerFill     ui.Color
	dangerHover    ui.Color
	dangerBorder   ui.Color
	success        ui.Color
	successFill    ui.Color
	update         ui.Color
	updateText     ui.Color
	updateFill     ui.Color
	updateBorder   ui.Color
	blue           ui.Color
	purple         ui.Color
	amber          ui.Color
	cyan           ui.Color
	green          ui.Color
}

var lightPrefs = prefsPalette{
	dark:           false,
	canvas:         ui.Hex("#F8F9FB"),
	sidebar:        ui.Hex("#F2F4F8"),
	card:           ui.Hex("#FFFFFF"),
	subtle:         ui.Hex("#F1F3F7"),
	control:        ui.Hex("#EEF1F6"),
	hover:          ui.Hex("#E9EDF4"),
	hairline:       ui.RGBA(15, 23, 41, 0.075),
	cardShadow:     ui.RGBA(15, 31, 61, 0.045),
	selectedFill:   ui.Hex("#FFFFFF"),
	selectedBorder: ui.RGBA(15, 23, 41, 0.07),
	selectedShadow: ui.RGBA(0, 0, 0, 0.05),
	segActiveFill:  ui.Hex("#FFFFFF"),
	segHoverFill:   ui.RGBA(0, 0, 0, 0.035),
	text:           ui.Hex("#16181D"),
	text2:          ui.Hex("#5F6672"),
	text3:          ui.Hex("#8E95A2"),
	accent:         ui.Hex("#1470F0"),
	accentSolid:    ui.Hex("#2B75ED"),
	accentPillFill: ui.RGBA(20, 112, 240, 0.11),
	accentPillLine: ui.RGBA(20, 112, 240, 0.22),
	danger:         ui.Hex("#D42B2B"),
	dangerFill:     ui.RGBA(212, 43, 43, 0.095),
	dangerHover:    ui.RGBA(212, 43, 43, 0.15),
	dangerBorder:   ui.RGBA(212, 43, 43, 0.22),
	success:        ui.Hex("#149957"),
	successFill:    ui.RGBA(20, 153, 87, 0.12),
	update:         ui.Hex("#EBAD0D"),
	updateText:     ui.Hex("#AD7500"),
	updateFill:     ui.RGBA(235, 173, 13, 0.16),
	updateBorder:   ui.RGBA(235, 173, 13, 0.34),
	blue:           ui.Hex("#2970EB"),
	purple:         ui.Hex("#7A4CE0"),
	amber:          ui.Hex("#D96E14"),
	cyan:           ui.Hex("#0A8FA8"),
	green:          ui.Hex("#149957"),
}

var darkPrefs = prefsPalette{
	dark:           true,
	canvas:         ui.Hex("#15171C"),
	sidebar:        ui.Hex("#191B21"),
	card:           ui.Hex("#1F2229"),
	subtle:         ui.RGBA(255, 255, 255, 0.05),
	control:        ui.RGBA(255, 255, 255, 0.068),
	hover:          ui.RGBA(255, 255, 255, 0.075),
	hairline:       ui.RGBA(255, 255, 255, 0.085),
	cardShadow:     ui.RGBA(0, 0, 0, 0.26),
	selectedFill:   ui.RGBA(255, 255, 255, 0.11),
	selectedBorder: ui.RGBA(255, 255, 255, 0.12),
	selectedShadow: ui.RGBA(0, 0, 0, 0.22),
	segActiveFill:  ui.RGBA(255, 255, 255, 0.14),
	segHoverFill:   ui.RGBA(255, 255, 255, 0.055),
	text:           ui.Hex("#ECEEF2"),
	text2:          ui.Hex("#9CA3B0"),
	text3:          ui.Hex("#6D7482"),
	accent:         ui.Hex("#75BFFF"),
	accentSolid:    ui.Hex("#337AEB"),
	accentPillFill: ui.RGBA(61, 138, 250, 0.22),
	accentPillLine: ui.RGBA(117, 191, 255, 0.34),
	danger:         ui.Hex("#FF8A85"),
	dangerFill:     ui.RGBA(235, 66, 66, 0.22),
	dangerHover:    ui.RGBA(235, 66, 66, 0.32),
	dangerBorder:   ui.RGBA(255, 133, 128, 0.36),
	success:        ui.Hex("#57E68F"),
	successFill:    ui.RGBA(87, 230, 143, 0.16),
	update:         ui.Hex("#FAC733"),
	updateText:     ui.Hex("#FAD14D"),
	updateFill:     ui.RGBA(250, 199, 51, 0.18),
	updateBorder:   ui.RGBA(250, 199, 51, 0.34),
	blue:           ui.Hex("#73BDFF"),
	purple:         ui.Hex("#C29CFF"),
	amber:          ui.Hex("#FFAB47"),
	cyan:           ui.Hex("#47D6EB"),
	green:          ui.Hex("#57E68F"),
}

func applyTheme(c *ui.Context) prefsPalette {
	dark := c.Theme().Dark
	pal := lightPrefs
	th := ui.LightTheme()
	if dark {
		pal = darkPrefs
		th = ui.DarkTheme()
	}
	th.Background = pal.canvas
	th.Surface = pal.control
	th.SurfaceHover = pal.hover
	th.SurfacePressed = pal.subtle
	th.Border = pal.hairline
	th.Text = pal.text
	th.TextMuted = pal.text2
	th.Accent = pal.accentSolid
	th.AccentHover = pal.accentSolid.Alpha(0.88)
	th.AccentText = ui.RGB(255, 255, 255)
	th.Danger = pal.danger
	th.Success = pal.success
	th.Radius = 7
	c.SetTheme(th)
	return pal
}

type buttonVariant int

const (
	btnSecondary buttonVariant = iota
	btnPrimary
	btnDestructive
)

func actionButton(c *ui.Context, pal prefsPalette, key, label string, variant buttonVariant) ui.Element {
	return actionButtonWithIcon(c, pal, key, label, nil, variant)
}

func actionButtonWithIcon(c *ui.Context, pal prefsPalette, key, label string, icon *ui.SVG, variant buttonVariant) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(28).Padding(0, 11).Radius(7).Gap(5).Center()
	hovered := b.Hovered() || b.FocusVisible()
	var bg, border, fg ui.Color
	switch variant {
	case btnPrimary:
		bg = pal.accentSolid
		if hovered {
			bg = pal.accentSolid.Alpha(0.88)
		}
		border = pal.accentSolid.Alpha(0.25)
		fg = ui.RGB(255, 255, 255)
	case btnDestructive:
		bg = pal.dangerFill
		if hovered {
			bg = pal.dangerHover
		}
		border = pal.dangerBorder
		fg = pal.danger
	default:
		bg = pal.subtle
		if hovered {
			bg = pal.hover
		}
		border = pal.hairline
		fg = pal.text
	}
	b.Background(bg).Border(1, border).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(fg).Shrink(0).AccessHidden(true)
		}
		ui.Text(c, label).SingleLine().FontSize(12).FontWeight(500).TextColor(fg)
	})
	return b
}

func pillBadge(c *ui.Context, text string, bg, fg ui.Color) ui.Element {
	return ui.Box(c).Padding(2, 8).Radius(999).Background(bg).Center().Shrink(0).Children(func() {
		ui.Text(c, text).SingleLine().FontSize(11).FontWeight(600).TextColor(fg)
	})
}

func sectionCard(c *ui.Context, pal prefsPalette, key, title, subtitle string, icon *ui.SVG, accent ui.Color, content func()) ui.Element {
	card := ui.Column(c.Key(key)).FillWidth().Padding(14, 16).Gap(10).Radius(12).
		Background(pal.card).Border(1, pal.hairline).Shadow(0, 1.5, 4, 0, pal.cardShadow)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(26, 26).Shrink(0).Radius(7).Center().Background(accent.Alpha(0.14)).AccessHidden(true).Children(func() {
				ui.Icon(c, icon).Size(14, 14).TextColor(accent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1.5).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(pal.text)
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(11.5).TextColor(pal.text2)
				}
			})
		})
		ui.Column(c).FillWidth().Gap(0).Children(content)
	})
	return card
}

func rowDivider(c *ui.Context, pal prefsPalette) {
	ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
}

func settingRow(c *ui.Context, pal prefsPalette, title, subtitle string, control func()) {
	minH, padV := float32(38), float32(6)
	if subtitle != "" {
		minH, padV = 42, 7
	}
	ui.Row(c.Key(title)).FillWidth().MinHeight(minH).Padding(padV, 0).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(pal.text)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11.5).TextColor(pal.text2)
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(control)
	})
}

func formatVersion(ver string) string {
	if ver == "" {
		return "dev"
	}
	if ver[0] >= '0' && ver[0] <= '9' {
		return "v" + ver
	}
	return ver
}

func segmentedControl(c *ui.Context, pal prefsPalette, key, current string, options []option, onSelect func(string)) {
	ui.Row(c.Key("seg-" + key)).Padding(3).Gap(2).Radius(8).Background(pal.control).Shrink(0).Children(func() {
		for _, opt := range options {
			selected := opt.value == current
			btn := ui.ButtonBase(c.Key(opt.value)).Label(opt.label).Height(24).Padding(0, 10).Radius(6).Center()
			weight := 500
			fg := pal.text2
			switch {
			case selected:
				btn.Background(pal.segActiveFill).Shadow(0, 1, 2, 0, pal.selectedShadow)
				weight = 600
				fg = pal.text
			case btn.Hovered():
				btn.Background(pal.segHoverFill)
				fg = pal.text
			}
			btn.Children(func() {
				ui.Text(c, opt.label).SingleLine().FontSize(11.5).FontWeight(weight).TextColor(fg)
			})
			if btn.Clicked() && !selected {
				onSelect(opt.value)
			}
		}
	})
}

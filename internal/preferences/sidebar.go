package preferences

import (
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func sidebarIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

type settingsPage int

const (
	generalPage settingsPage = iota
	tabsPage
	historyPage
	privacyPage
	aboutPage
)

var (
	appearanceSectionIcon = sidebarIcon("M12 3a9 9 0 1 0 0 18h1a2 2 0 0 0 2-2v-1a2 2 0 0 1 2-2h1a3 3 0 0 0 3-3 9 9 0 0 0-9-10z M7.5 10.5h.01 M11.5 7.5h.01 M16 10h.01")
	storageSectionIcon    = sidebarIcon("M4 7c0 1.7 3.6 3 8 3s8-1.3 8-3-3.6-3-8-3-8 1.3-8 3z M4 7v10c0 1.7 3.6 3 8 3s8-1.3 8-3V7 M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3")
	filterSectionIcon     = sidebarIcon("M3 5h18l-7 8v5l-4 2v-7L3 5z")
	addTabSectionIcon     = sidebarIcon("M12 5v14 M5 12h14")
	refreshUpdateIcon     = sidebarIcon("M21 12a9 9 0 1 1-2.64-6.36L21 8 M21 3v5h-5")
	downloadUpdateIcon    = sidebarIcon("M12 3v12 M7 10l5 5 5-5 M5 20h14")
)

var pages = [...]struct {
	key    string
	zh, en string
	accent func(prefsPalette) ui.Color
	icon   *ui.SVG
}{
	generalPage: {"general", "通用", "General", func(p prefsPalette) ui.Color { return p.blue }, sidebarIcon("M3 7h8m6 0h4M3 17h3m6 0h9 M17 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0 M12 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0")},
	tabsPage:    {"tabs", "Tab 管理", "Tabs", func(p prefsPalette) ui.Color { return p.amber }, sidebarIcon("M3 7a2 2 0 0 1 2-2h5l2.3 2.5H19a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z")},
	historyPage: {"history", "历史", "History", func(p prefsPalette) ui.Color { return p.cyan }, sidebarIcon("M3 5v5h5 M3.3 10a9 9 0 1 1 1.4 7.2 M12 7v5l3.5 2")},
	privacyPage: {"privacy", "隐私", "Privacy", func(p prefsPalette) ui.Color { return p.green }, sidebarIcon("M12 3l8 3v6c0 4.6-4.2 7.7-8 9.4C8.2 19.7 4 16.6 4 12V6z M8.5 12l2.4 2.5 4.8-5")},
	aboutPage:   {"about", "关于", "About", func(p prefsPalette) ui.Color { return p.purple }, sidebarIcon("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 11v6 M12 7v.5")},
}

func pageTitle(p settingsPage) string {
	item := pages[p]
	return i18n.T(item.zh, item.en)
}

func (w *Window) sidebar(c *ui.Context, pal prefsPalette) {
	ui.Column(c).Width(196).Shrink(0).FillHeight().Background(pal.sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(pal.hairline).Children(func() {
		// Brand header.
		ui.Row(c).FillWidth().Padding(18, 14, 14, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			if icon, err := aboutIcon(); err == nil {
				ui.Image(c, icon).Size(30, 30).Radius(7).Clip().Shrink(0).AccessHidden(true)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, "Clipory").SingleLine().FontSize(14).FontWeight(700).TextColor(pal.text)
				ui.Text(c, i18n.T("本地剪贴板管理", "Local Clipboard")).SingleLine().FontSize(10.5).TextColor(pal.text2)
			})
		})

		// Navigation section.
		ui.Column(c).FillWidth().Grow(1).Padding(4, 10, 12, 10).Gap(3).Children(func() {
			ui.Text(c, i18n.T("偏好设置", "PREFERENCES")).FontSize(10.5).FontWeight(600).TextColor(pal.text3).Padding(0, 6, 4, 6)
			for i, page := range pages {
				selected := w.page == settingsPage(i)
				accent := page.accent(pal)
				name := i18n.T(page.zh, page.en)
				b := ui.ButtonBase(c.Key(page.key)).Label(name).Row().FillWidth().Height(34).Radius(8).
					Padding(0, 9).Gap(9).AlignItems(ui.Center).Justify(ui.Start).Disabled(w.busy != "")
				weight := 500
				ink := pal.text2
				switch {
				case selected:
					b.Current(ui.CurrentPage).Background(pal.selectedFill).Border(1, pal.selectedBorder).Shadow(0, 1, 3, 0, pal.selectedShadow)
					weight = 600
					ink = pal.text
				case b.Hovered():
					b.Background(pal.hover).Border(1, ui.Transparent)
					ink = pal.text
				default:
					b.Border(1, ui.Transparent)
				}
				b.Children(func() {
					chipBg := accent.Alpha(0.14)
					iconColor := accent
					if selected {
						chipBg = accent
						iconColor = ui.RGB(255, 255, 255)
						if pal.dark {
							iconColor = ui.Hex("#14171F")
						}
					}
					ui.Box(c).Size(22, 22).Shrink(0).Radius(6).Center().Background(chipBg).AccessHidden(true).Children(func() {
						ui.Icon(c, page.icon).Size(13, 13).TextColor(iconColor)
					})
					ui.Text(c, name).SingleLine().FontSize(13).FontWeight(weight).TextColor(ink).Grow(1).MinWidth(0)
					if settingsPage(i) == aboutPage {
						if avail := w.availableUpdate(); avail != "" {
							ui.Row(c).Padding(1.5, 6).Radius(999).Gap(4).AlignItems(ui.Center).Background(pal.updateFill).Shrink(0).Children(func() {
								ui.Box(c).Size(5.5, 5.5).Radius(999).Background(pal.update).Shrink(0)
								ui.Text(c, formatVersion(avail)).SingleLine().FontSize(10).FontWeight(600).TextColor(pal.updateText)
							})
						}
					}
				})
				if b.Clicked() && !selected {
					w.page, w.recording, w.editingTab, w.tabName, w.message = settingsPage(i), false, 0, "", ""
					w.loadPage()
				}
			}
		})

		// Compact footer matching Tarsier's metadata rail; fixed height keeps
		// its top hairline flush with the right workspace footer bar.
		ui.Column(c).FillWidth().Height(footerHeight).Shrink(0).Justify(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(pal.hairline).Padding(0, 14).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T("本地加密", "Encryption")).FontSize(10.5).FontWeight(500).TextColor(pal.text2).Grow(1)
				status, color := i18n.T("未开启", "Off"), pal.text3
				if w.encrypted {
					status, color = i18n.T("已开启", "On"), pal.success
				}
				ui.Text(c, status).SingleLine().FontSize(10.5).FontWeight(600).TextColor(color)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Text(c, i18n.T("版本", "Version")).FontSize(10.5).FontWeight(500).TextColor(pal.text2).Grow(1)
				if w.availableUpdate() != "" {
					ui.Box(c).Size(5.5, 5.5).Radius(999).Background(pal.update).Shrink(0)
				}
				ui.Text(c, formatVersion(mygo.App.Version())).SingleLine().FontSize(10.5).FontWeight(500).TextColor(pal.text2)
			})
		})
	})
}

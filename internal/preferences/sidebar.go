package preferences

import (
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo/ui"
)

func sidebarIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

type settingsPage int

const (
	generalPage settingsPage = iota
	historyPage
	privacyPage
	appearancePage
	aboutPage
	tabsPage
)

var pages = [...]struct {
	name, tile string
	icon       *ui.SVG
}{
	generalPage:    {"通用", "#0B84FF", sidebarIcon("M3 7h8m6 0h4M3 17h3m6 0h9 M17 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0 M12 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0")},
	historyPage:    {"历史与存储", "#40C8E0", sidebarIcon("M3 5v5h5 M3.3 10a9 9 0 1 1 1.4 7.2 M12 7v5l3.5 2")},
	privacyPage:    {"隐私", "#31D158", sidebarIcon("M12 3l8 3v6c0 4.6-4.2 7.7-8 9.4C8.2 19.7 4 16.6 4 12V6z M8.5 12l2.4 2.5 4.8-5")},
	appearancePage: {"外观", "#BF5AF2", sidebarIcon("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 3v18 M15 5v14 M18 7v10")},
	aboutPage:      {"关于", "#5E5CE6", sidebarIcon("M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0 M12 11v6 M12 7v.5")},
	tabsPage:       {"Tab 管理", "#FF9F0B", sidebarIcon("M3 7a2 2 0 0 1 2-2h5l2.3 2.5H19a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z")},
}

func (w *Window) sidebar(c *ui.Context, pal design.Palette) {
	ui.Column(c).Width(152).Shrink(0).FillHeight().Padding(16, 8).Gap(3).
		Background(ui.Hex(pal.Surface2)).BorderWidth(0, 1, 0, 0).BorderColor(ui.Hex(pal.Border)).Children(func() {
		for i, page := range pages {
			b := ui.ButtonBase(c.Key(page.name)).Label(page.name).Row().FillWidth().Height(38).Radius(8).
				Padding(0, 9).Gap(9).AlignItems(ui.Center).Justify(ui.Start).Disabled(w.busy != "")
			ink, weight := pal.Text, 500
			if w.page == settingsPage(i) {
				b.Current(ui.CurrentPage).Background(ui.Hex(pal.Accent).Alpha(pal.AccentSoftOpacity))
				ink, weight = pal.AccentText, 650
			} else if b.Hovered() {
				b.Background(ui.Hex(pal.Surface3))
			}
			b.Children(func() {
				ui.Box(c).Size(24, 24).Shrink(0).Radius(6).Center().Background(ui.Hex(page.tile)).AccessHidden(true).Children(func() {
					ui.Icon(c, page.icon).Size(17, 17).TextColor(ui.Hex("#FFFFFF"))
				})
				ui.Text(c, page.name).FontSize(14).FontWeight(weight).TextColor(ui.Hex(ink))
			})
			if b.Clicked() && w.page != settingsPage(i) {
				w.page, w.recording, w.editingApps, w.editingTab, w.tabName, w.message = settingsPage(i), false, false, 0, "", ""
				w.loadPage()
			}
		}
	})
}

package panel

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo/ui"
)

var kinds = map[string]string{"text": "文本", "code": "代码", "files": "文件", "image": "图片", "color": "颜色", "link": "链接"}
var brands = map[string]string{"飞书": "#3370FF", "Figma": "#A259FF", "Chrome": "#EA4335", "VS Code": "#007ACC", "Cursor": "#41464E", "Notion": "#353535", "Arc": "#7259D8", "Finder": "#409BF5", "TablePlus": "#B78635", "iTerm2": "#30743B", "Orcha": "#5B8CFF", "截图": "#6866AF", "邮件": "#268AEF"}
var aliases = map[string]string{"Google Chrome": "Chrome", "Visual Studio Code": "VS Code", "Code": "VS Code", "Lark": "飞书", "Mail": "邮件", "Screenshot": "截图", "iTerm": "iTerm2", "chrome": "Chrome"}

func appName(name string) string {
	if name == "" {
		return "未知应用"
	}
	return name
}
func (p *Panel) bitmap(path string, scale int) *ui.Bitmap {
	if path == "" || !filepath.IsLocal(path) {
		return nil
	}
	if img, ok := p.images[path]; ok {
		return img
	}
	raw, err := os.ReadFile(filepath.Join(p.dir, path))
	var img *ui.Bitmap
	if err == nil {
		img, err = ui.DecodeBitmapScaled(raw, scale)
	}
	if err != nil {
		log.Printf("display asset %s: %v", filepath.Base(path), err)
	}
	// Bound decoded textures as the user browses a long history.
	if len(p.images) >= 256 {
		clear(p.images)
	}
	p.images[path] = img
	return img
}
func (p *Panel) appIcon(c *ui.Context, card *store.Card) {
	name := appName(card.App)
	if key := card.IconKey; key != "" && filepath.Base(key) == key {
		if img := p.bitmap(filepath.Join("icons", key), 2*d.SourceIconSize); img != nil {
			ui.Image(c, img).Label(name+"图标").Size(d.SourceIconSize, d.SourceIconSize).Radius(d.SpaceXS).Clip()
			return
		}
	}
	initial, _ := utf8.DecodeRuneInString(name)
	alias := name
	if brand, ok := aliases[name]; ok {
		alias = brand
	}
	bg := brands[alias]
	if bg == "" {
		bg = p.colors.BorderStrong
	}
	ui.Box(c).Label(name+"首字符图标").Size(d.SourceIconSize, d.SourceIconSize).Radius(d.SpaceXS).Center().Background(ui.Hex(bg)).Children(func() { ui.Text(c, string(initial)).FontSize(d.FontCaption).TextColor(ui.RGB(255, 255, 255)) })
}
func relative(at int64, now time.Time) string {
	t := time.UnixMilli(at).In(now.Location())
	ago := now.Sub(t)
	if ago < time.Minute {
		return "刚刚"
	}
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		if ago < time.Hour {
			return fmt.Sprintf("%d 分钟前", int(ago.Minutes()))
		}
		return fmt.Sprintf("%d 小时前", int(ago.Hours()))
	}
	yesterday := now.AddDate(0, 0, -1)
	if t.Year() == yesterday.Year() && t.YearDay() == yesterday.YearDay() {
		return "昨天"
	}
	return fmt.Sprintf("%d-%d", t.Month(), t.Day())
}
func (p *Panel) card(c *ui.Context, card *store.Card) {
	tile := ui.Column(c.Key(card.ID)).Label(appName(card.App)+" · "+kinds[card.Kind]).Size(d.CardWidth, d.CardHeight).Shrink(0).Radius(d.RadiusL).Padding(d.SpaceM).Gap(d.SpaceS).Background(ui.Hex(p.colors.Surface2)).Border(1, ui.Hex(p.colors.Border))
	hover := tile.Hovered()
	selected := card.ID == p.selected
	if hover {
		tile.Translate(0, -d.HoverLift).BorderColor(ui.Hex(p.colors.BorderStrong))
	}
	if selected {
		tile.Border(d.SelectionBorder, ui.Hex(p.colors.Accent)).Shadow(0, 0, 0, d.FocusHalo, p.soft())
	}
	tile.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			p.appIcon(c, card)
			app := ui.Text(c, appName(card.App)).SingleLine().Grow(1).FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text2))
			if hover || selected {
				app.Margin(0, 3*d.SpaceXXL, 0, 0)
			}
		})
		p.body(c, card, card.Excerpt, false)
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceXS).Children(func() {
			ui.Text(c, kinds[card.Kind]+" · "+relative(card.LastUsed, c.Now())).FontSize(d.FontCaption).Grow(1).TextColor(ui.Hex(p.colors.Text3))
			if card.Tabs[store.FavoriteTab] {
				ui.Text(c, "已收藏").FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Pin))
			}
		})
		if hover || selected {
			ui.Row(c).Absolute().Top(d.SpaceXS).Right(d.SpaceXS).Gap(d.SpaceXS).Children(func() {
				if p.action(c, "仅复制", copyIcon, false) {
					p.write(card.ID, false)
				}
				if p.action(c, pinLabel(card), pinIcon, card.Tabs[store.FavoriteTab]) {
					p.membership(card, store.FavoriteTab)
				}
				if p.action(c, "删除", deleteIcon, false) {
					p.askDelete(card.ID)
				}
			})
		}
	})
	if tile.DoubleClicked() {
		p.selected = card.ID
		p.write(card.ID, true)
	} else if tile.Clicked() {
		p.selected = card.ID
	}
	tile.ContextMenu(func(m *ui.Menu) { p.cardMenu(m, card) })
}

func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var copyIcon = glyph("M8 8h12v13H8z M16 5V3H3v13h2")
var pinIcon = glyph("M8 3h8l-1 7 4 5H5l4-5z M12 15v7")
var deleteIcon = glyph("M3 6h18 M9 6V3h6v3 M6 6l1 15h10l1-15 M10 10v7 M14 10v7")

func (p *Panel) action(c *ui.Context, name string, icon *ui.SVG, pinned bool) bool {
	b := ui.ButtonBase(c.Key(name)).Label(name).Tooltip(name).Size(d.SpaceXXL, d.SpaceXXL).Radius(d.RadiusS).Center().Background(ui.Hex(p.colors.Surface3))
	col := p.colors.Text2
	if pinned {
		col = p.colors.Pin
	}
	if name == "删除" && b.Hovered() {
		col = p.colors.Danger
	}
	b.Children(func() { ui.Icon(c, icon).Size(d.SourceIconSize, d.SourceIconSize).TextColor(ui.Hex(col)) })
	return b.Clicked()
}
func pinLabel(c *store.Card) string {
	if c.Tabs[store.FavoriteTab] {
		return "取消收藏"
	}
	return "收藏"
}
func (p *Panel) askDelete(id int64) { p.deleteClip = id; p.deleteTab = 0; p.confirmOpen = true }
func (p *Panel) cardMenu(m *ui.Menu, c *store.Card) {
	if m.Item("粘贴").Chosen() {
		p.write(c.ID, true)
	}
	if m.Item("仅复制").Chosen() {
		p.write(c.ID, false)
	}
	if m.Item(pinLabel(c)).Chosen() {
		p.membership(c, store.FavoriteTab)
	}
	m.Submenu("添加到 Tab…", func(sub *ui.Menu) {
		for _, t := range p.history.Tabs {
			if t.ID > store.FavoriteTab && sub.Item(t.Name).Checked(c.Tabs[t.ID]).Chosen() {
				p.membership(c, t.ID)
			}
		}
	}).Disabled(len(p.history.Tabs) <= 2)
	if m.Item("预览").Chosen() {
		record, err := p.db.Clip(ctx, c.ID)
		if err != nil {
			p.report(err)
		} else {
			p.preview = *c
			p.previewText = record.Content
			p.previewOpen = true
		}
	}
	m.Separator()
	if m.Item("删除").Danger().Chosen() {
		p.askDelete(c.ID)
	}
}
func (p *Panel) body(c *ui.Context, card *store.Card, content string, preview bool) {
	area := ui.Box(c).FillWidth().Grow(1).Clip()
	area.Children(func() {
		switch card.Kind {
		case "image":
			var meta struct {
				Thumbnail     string
				Width, Height int
			}
			_ = json.Unmarshal([]byte(card.Meta), &meta)
			path, side := meta.Thumbnail, d.CardWidth
			if preview && int64(meta.Width)*int64(meta.Height) <= 16_000_000 {
				path, side = card.Excerpt, d.PreviewWidth*2
			}
			if img := p.bitmap(path, side); img != nil {
				fit := ui.Cover
				if preview {
					fit = ui.Contain
				}
				ui.Image(c, img).Fill().Radius(d.RadiusM).Clip().Fit(fit)
				return
			}
			ui.Text(c, "图片无法读取").TextColor(ui.Hex(p.colors.Text2))
		case "color":
			if core.IsColor(content) {
				// The capture classifier admits only numeric CSS color literals.
				swatch, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1" fill="` + strings.TrimSpace(content) + `"/></svg>`))
				if err == nil {
					ui.Image(c, swatch).Fill().Fit(ui.FillBox).Radius(d.RadiusM).Clip()
					return
				}
			}
			ui.Text(c, content)
		default:
			if card.Kind == "files" {
				var files []string
				if json.Unmarshal([]byte(content), &files) == nil {
					content = strings.Join(files, "\n")
				}
			}
			draw := func() {
				label := ui.Text(c, content).TextColor(ui.Hex(p.colors.Text)).FillWidth()
				if preview || card.Kind == "code" {
					label.Font("monospace").PreserveSpaces()
				}
				if !preview {
					label.MaxLines(d.CardLines)
					if card.Kind == "code" {
						label.FontSize(d.FontCaption)
					}
				} else {
					label.Selectable()
				}
			}
			if preview {
				ui.Scroll(c).Fill().Children(draw)
			} else {
				draw()
			}
		}
	})
}
func (p *Panel) dialogs(c *ui.Context, w, h float32) {
	if p.previewOpen {
		ui.DialogBase(c, &p.previewOpen, func(back, pane ui.Element) {
			back.Background(ui.Hex(p.colors.Background).Alpha(.65))
			pane.Width(min(w-2*d.SpaceL, d.PreviewWidth)).Height(min(h-2*d.SpaceS, d.PreviewBodyHeight+5*d.SpaceL)).Radius(d.RadiusL).Background(ui.Hex(p.colors.Surface)).Padding(d.SpaceL).Gap(d.SpaceM)
			ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
				ui.Text(c, kinds[p.preview.Kind]+"预览").FontSize(d.FontTitle).TextColor(ui.Hex(p.colors.Text))
				p.appIcon(c, &p.preview)
				ui.Text(c, appName(p.preview.App)).Grow(1).SingleLine().TextColor(ui.Hex(p.colors.Text2))
				if ui.Button(c, "×").Label("关闭预览").Clicked() {
					p.previewOpen = false
				}
			})
			p.body(c, &p.preview, p.previewText, true)
			ui.Row(c).Gap(d.SpaceS).Children(func() {
				if ui.Button(c, "粘贴").Clicked() {
					p.write(p.preview.ID, true)
				}
				if ui.Button(c, "仅复制").Clicked() {
					p.write(p.preview.ID, false)
				}
				if ui.Button(c, "关闭").Clicked() {
					p.previewOpen = false
				}
			})
		})
	}
	if p.confirmOpen {
		title, message := "删除这条记录？", "记录会从剪切板、收藏和所有分区中移除。"
		if p.deleteTab != 0 {
			title, message = "删除这个分区？", "只删这个分区，记录仍在剪切板。"
		}
		if ui.AlertDialogWith(c, &p.confirmOpen, title, message, ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "删除", Destructive: true}) == 1 {
			if p.deleteTab != 0 {
				p.changed(p.db.DeleteTab(ctx, p.deleteTab))
				delete(p.scroll, p.deleteTab)
			} else {
				p.changed(p.db.DeleteClip(ctx, p.deleteClip))
			}
		}
	}
}

package panel

import (
	"cmp"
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
	"github.com/egoist/mygo"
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
		if img := p.bitmap(filepath.Join("icons", key), d.SourceIconPixels); img != nil {
			ui.Image(c, img).Label(name+"图标").Size(d.SourceIconSize, d.SourceIconSize).Radius(d.RadiusS).Clip()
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
	ui.Box(c).Label(name+"首字符图标").Size(d.SourceIconSize, d.SourceIconSize).Radius(d.RadiusS).Center().Background(ui.Hex(bg)).Children(func() {
		ui.Text(c, string(initial)).FontSize(d.FontTitle).TextColor(ui.RGB(255, 255, 255))
	})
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
func groupName(card *store.Card, now time.Time) string {
	stamp := time.UnixMilli(card.LastUsed).In(now.Location())
	if now.Sub(stamp) < time.Hour {
		return "最近一小时"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !stamp.Before(today) {
		return "今天"
	}
	if !stamp.Before(today.AddDate(0, 0, -1)) {
		return "昨天"
	}
	return "更早"
}
func (p *Panel) card(c *ui.Context, card *store.Card) {
	kind := kinds[card.Kind]
	tile := ui.Column(c.Key(card.ID)).Label(kind+"卡片").Size(d.CardWidth, d.CardHeight).Shrink(0).Radius(d.RadiusL).Padding(d.SpaceM).Gap(d.SpaceS).Background(ui.Hex(p.colors.Surface2)).Border(1, ui.Hex(p.colors.Border))
	hover := tile.Hovered()
	selected := card.ID == p.selected
	if hover {
		tile.BorderColor(ui.Hex(p.colors.BorderStrong))
	}
	if selected {
		tile.Border(d.SelectionBorder, ui.Hex(p.colors.Accent)).Shadow(0, 0, 0, d.FocusHalo, p.soft())
	}
	tile.Children(func() {
		ui.Row(c).FillWidth().Height(d.SourceIconSize).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			title := cmp.Or(card.CustomTitle, kind)
			ui.Text(c, title).SingleLine().Width(0).Grow(1).FontSize(d.FontSubtitle).TextColor(ui.Hex(p.colors.Text)).Tooltip(title)
			if hover || selected {
				p.cardActions(c, card)
			}
			if p.showSource {
				p.appIcon(c, card)
			}
		})
		p.body(c, card, card.Excerpt, false)
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceXS).Children(func() {
			ui.Text(c, relative(card.LastUsed, c.Now())).FontSize(d.FontCaption).Grow(1).TextColor(ui.Hex(p.colors.Text3))
			if card.Tabs[store.FavoriteTab] {
				ui.Text(c, "已收藏").FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Favorite))
			}
		})
	})
	if tile.DoubleClicked() {
		p.selected = card.ID
		p.write(card.ID, false)
	} else if tile.Clicked() {
		p.selected = card.ID
	}
	tile.ContextMenu(func(m *ui.Menu) { p.cardMenu(m, card) })
}

func glyph(fill, path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="` + fill + `" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

const starPath = "M12 2.5 L15 8.5 21.5 9.5 16.8 14.1 17.9 20.6 12 17.5 6.1 20.6 7.2 14.1 2.5 9.5 9 8.5 Z"

var previewIcon = glyph("none", "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z")
var starIcon = glyph("none", starPath)
var filledStarIcon = glyph("currentColor", starPath)
var deleteIcon = glyph("none", "M3 6h18 M9 6V3h6v3 M6 6l1 15h10l1-15 M10 10v7 M14 10v7")

func (p *Panel) cardActions(c *ui.Context, card *store.Card) {
	ui.Row(c).Gap(d.SpaceXS).Children(func() {
		if p.action(c, "预览", previewIcon, p.colors.Text2) {
			p.openPreview(card)
		}
		icon, color := starIcon, p.colors.Text2
		if card.Tabs[store.FavoriteTab] {
			icon, color = filledStarIcon, p.colors.Favorite
		}
		if p.action(c, favoriteLabel(card), icon, color) {
			p.membership(card, store.FavoriteTab)
		}
		if p.action(c, "删除", deleteIcon, p.colors.Text2) {
			p.askDelete(card.ID)
		}
	})
}

func (p *Panel) action(c *ui.Context, name string, icon *ui.SVG, color string) bool {
	b := ui.ButtonBase(c.Key(name)).KeepFocus().Label(name).Tooltip(name).Size(d.SpaceXXL, d.SpaceXXL).Radius(d.RadiusS).Center().Background(ui.Hex(p.colors.Surface3))
	if name == "删除" && b.Hovered() {
		color = p.colors.Danger
	}
	b.Children(func() { ui.Icon(c, icon).Size(d.CardActionIconSize, d.CardActionIconSize).TextColor(ui.Hex(color)) })
	return b.Clicked()
}
func favoriteLabel(c *store.Card) string {
	if c.Tabs[store.FavoriteTab] {
		return "取消收藏"
	}
	return "收藏"
}
func (p *Panel) askDelete(id int64) {
	p.deleteClip = id
	p.deleteTab = 0
	p.confirmOpen = true
}
func (p *Panel) openPreview(card *store.Card) {
	record, err := p.db.Clip(ctx, card.ID)
	if err != nil {
		p.report(err)
		return
	}
	p.preview = *card
	p.preview.Meta = record.Meta
	p.previewText = record.Content
	p.previewCreated = time.UnixMilli(record.CreatedAt).Local()
	p.previewBytes = record.Bytes
	p.previewOpen = true
	if p.Window == nil {
		return
	}
	if p.previewWindow == nil {
		p.previewWindow = mygo.NewWindow(mygo.WindowOptions{
			Title: "Clipory 预览", Parent: p.Window, Panel: true, Hidden: true,
			Frameless: true, DisableResize: true, Width: d.PreviewWidth,
			Height: d.PreviewBodyHeight + 6*d.SpaceL, Content: ui.View(p.previewView),
		})
		p.previewWindow.OnClose(func(e *mygo.CloseEvent) {
			if !p.quitting {
				e.PreventDefault()
				p.closePreview()
			}
		})
		p.previewWindow.OnBlur(func() {
			if p.previewOpen {
				p.checkWindowFocus()
			}
		})
	}
	if err := p.quickLook.show(p, record); err != nil {
		p.report(fmt.Errorf("无法快速查看图片：%w", err))
	}
	work := mygo.Screen.DisplayMatching(p.bounds()).WorkArea
	width := min(d.PreviewWidth, max(1, work.Width-2*d.SpaceM))
	height := min(d.PreviewBodyHeight+6*d.SpaceL, max(1, work.Height-2*d.SpaceM))
	p.previewWindow.SetBounds(mygo.Rectangle{X: work.X + (work.Width-width)/2, Y: work.Y + (work.Height-height)/2, Width: width, Height: height})
	shape(p.previewWindow)
	p.previewWindow.Show()
	p.previewWindow.Invalidate()
}

func (p *Panel) closePreview() {
	if !p.previewOpen {
		return
	}
	p.previewOpen = false
	p.confirmOpen = false
	p.quickLook.clear()
	if p.previewWindow != nil {
		p.previewWindow.Hide()
		if p.visible && !p.quitting {
			p.Window.Focus()
			p.Window.Invalidate()
		}
	}
}

func (p *Panel) cardMenu(m *ui.Menu, c *store.Card) {
	if m.Item("粘贴").Chosen() {
		p.write(c.ID, true)
	}
	if m.Item("仅复制").Chosen() {
		p.write(c.ID, false)
	}
	if m.Item(favoriteLabel(c)).Chosen() {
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
		p.openPreview(c)
	}
	if m.Item("修改标题").Chosen() {
		p.titleEdit = &cardTitleEdit{id: c.ID, draft: c.CustomTitle, defaultTitle: kinds[c.Kind]}
	}
	m.Separator()
	if m.Item("删除").Danger().Chosen() {
		p.askDelete(c.ID)
	}
}

type cardTitleEdit struct {
	id                  int64
	draft, defaultTitle string
	err                 error
}

func (p *Panel) editCardTitle(c *ui.Context) {
	edit := p.titleEdit
	if edit == nil {
		return
	}
	open := true
	ui.Modal(c.Key("card-title"), &open, func() {
		ui.Text(c, "修改标题").FontSize(d.FontSubtitle)
		field := ui.TextInput(c, &edit.draft).Label("卡片标题").Placeholder("留空使用「" + edit.defaultTitle + "」").Width(d.CardWidth).AutoFocus()
		if edit.err != nil {
			ui.Text(c, "保存失败："+edit.err.Error()).TextColor(ui.Hex(p.colors.Danger))
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(d.SpaceS).Children(func() {
			if ui.Button(c, "取消").Clicked() {
				open = false
			}
			if ui.PrimaryButton(c, "保存").Clicked() || field.Submitted() {
				edit.err = p.db.SetCardTitle(ctx, edit.id, edit.draft)
				if edit.err == nil {
					open = false
					p.refresh()
				}
			}
		})
	})
	if !open {
		p.titleEdit = nil
	}
}

func (p *Panel) body(c *ui.Context, card *store.Card, content string, preview bool) {
	area := ui.Box(c.Key(p.generation)).FillWidth().Grow(1).Clip()
	area.Children(func() {
		if result := p.fileImage(c, area, card, content, preview); result != nil {
			if result.image != nil {
				ui.Image(c, result.image).Label("图片文件缩略图").Fill().Radius(d.RadiusM).Clip().Fit(ui.Contain)
			} else {
				ui.Box(c).Fill().Center().Children(func() {
					ui.Text(c, result.message).FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text2))
				})
			}
			return
		}
		switch card.Kind {
		case "image":
			// The visible card loads its original asynchronously.
			return
		case "color":
			if core.IsColor(content) {
				// The capture classifier admits only numeric CSS color literals.
				swatch, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1" fill="` + strings.TrimSpace(content) + `"/></svg>`))
				if err == nil {
					ui.Image(c, swatch).Fill().Fit(ui.FillBox).Radius(d.RadiusM).Clip()
					ui.Text(c, content).Absolute().Left(d.SpaceS).Bottom(d.SpaceS).Padding(d.SpaceXS, d.SpaceS).Radius(d.RadiusS).Background(ui.Hex(p.colors.Surface)).TextColor(ui.Hex(p.colors.Text))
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
func (p *Panel) previewView(c *ui.Context) {
	if !p.previewOpen {
		return
	}
	if !p.confirmOpen {
		if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
			p.closePreview()
			return
		}
		if c.Shortcut(0, ui.KeyEnter) {
			p.write(p.preview.ID, true)
			return
		}
	}
	ui.Column(c).Fill().Background(ui.Hex(p.colors.Surface)).TextColor(ui.Hex(p.colors.Text)).Padding(d.SpaceL).Gap(d.SpaceM).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			ui.Text(c, kinds[p.preview.Kind]+"预览").FontSize(d.FontTitle).TextColor(ui.Hex(p.colors.Text))
			if p.showSource {
				p.appIcon(c, &p.preview)
				ui.Text(c, appName(p.preview.App)).Grow(1).SingleLine().TextColor(ui.Hex(p.colors.Text2))
			}
			if ui.Button(c, "×").Label("关闭预览").Clicked() {
				p.closePreview()
			}
		})
		if p.quickLook.NativeView() != 0 {
			ui.NativeView(c, &p.quickLook).Label("图片快速查看").FillWidth().Grow(1).Radius(d.RadiusM).Clip()
		} else {
			p.body(c, &p.preview, p.previewText, true)
		}
		size := fmt.Sprintf("%d 字符", utf8.RuneCountInString(p.previewText))
		if p.preview.Kind == "image" || p.preview.Kind == "files" {
			size = fmt.Sprintf("%d 字节", p.previewBytes)
		}
		status := "普通记录"
		if p.preview.Tabs[store.FavoriteTab] {
			status = "已收藏"
		}
		ui.Text(c, fmt.Sprintf("复制时间 %s · %s · %s", p.previewCreated.Format("2006-01-02 15:04"), size, status)).FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Text2))
		ui.Row(c).Gap(d.SpaceS).Children(func() {
			if ui.Button(c, favoriteLabel(&p.preview)).Clicked() {
				p.membership(&p.preview, store.FavoriteTab)
				for _, card := range p.history.Cards[store.HistoryTab] {
					if card.ID == p.preview.ID {
						p.preview = *card
						break
					}
				}
			}
			if ui.Button(c, "删除").Clicked() {
				p.askDelete(p.preview.ID)
			}
			if ui.Button(c, "粘贴").Clicked() {
				p.write(p.preview.ID, true)
			}
			if ui.Button(c, "仅复制").Clicked() {
				p.write(p.preview.ID, false)
			}
			if ui.Button(c, "关闭").Clicked() {
				p.closePreview()
			}
		})
	})
	p.confirmDeletion(c)
	p.showNotice(c)
}

func (p *Panel) confirmDeletion(c *ui.Context) {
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
				err := p.db.DeleteClip(ctx, p.deleteClip)
				if err == nil && p.previewOpen && p.preview.ID == p.deleteClip {
					p.closePreview()
				}
				p.changed(err)
			}
		}
	}
}

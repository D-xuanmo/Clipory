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
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func kindLabel(kind string) string {
	switch kind {
	case "text":
		return i18n.T("文本", "Text")
	case "code":
		return i18n.T("代码", "Code")
	case "files":
		return i18n.T("文件", "Files")
	case "image":
		return i18n.T("图片", "Image")
	case "color":
		return i18n.T("颜色", "Color")
	case "link":
		return i18n.T("链接", "Link")
	default:
		return i18n.T("文本", "Text")
	}
}

var brands = map[string]string{"飞书": "#3370FF", "Figma": "#A259FF", "Chrome": "#EA4335", "VS Code": "#007ACC", "Cursor": "#41464E", "Notion": "#353535", "Arc": "#7259D8", "Finder": "#409BF5", "TablePlus": "#B78635", "iTerm2": "#30743B", "Orcha": "#5B8CFF", "截图": "#6866AF", "邮件": "#268AEF"}
var aliases = map[string]string{"Google Chrome": "Chrome", "Visual Studio Code": "VS Code", "Code": "VS Code", "Lark": "飞书", "Mail": "邮件", "Screenshot": "截图", "iTerm": "iTerm2", "chrome": "Chrome"}

func appName(name string) string {
	if name == "" {
		return i18n.T("未知应用", "Unknown App")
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
	p.appIconSized(c, card, d.SourceIconSize, d.FontSmall)
}
func (p *Panel) appIconSized(c *ui.Context, card *store.Card, size, fontSize float32) {
	name := appName(card.App)
	if key := card.IconKey; key != "" && filepath.Base(key) == key {
		if img := p.bitmap(filepath.Join("icons", key), d.SourceIconPixels); img != nil {
			ui.Image(c, img).Label(i18n.Tf("%s图标", "%s icon", name)).Size(size, size).Shrink(0).Radius(d.RadiusS).Clip()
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
	ui.Box(c).Label(i18n.Tf("%s首字符图标", "%s initial icon", name)).Size(size, size).Shrink(0).Radius(d.RadiusS).Center().Background(ui.Hex(bg)).Children(func() {
		ui.Text(c, string(initial)).FontSize(fontSize).TextColor(ui.RGB(255, 255, 255))
	})
}
func relative(at int64, now time.Time) string {
	t := time.UnixMilli(at).In(now.Location())
	ago := now.Sub(t)
	if ago < time.Minute {
		return i18n.T("刚刚", "Just now")
	}
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		if ago < time.Hour {
			return i18n.Tf("%d 分钟前", "%dm ago", int(ago.Minutes()))
		}
		return i18n.Tf("%d 小时前", "%dh ago", int(ago.Hours()))
	}
	yesterday := now.AddDate(0, 0, -1)
	if t.Year() == yesterday.Year() && t.YearDay() == yesterday.YearDay() {
		return i18n.T("昨天", "Yesterday")
	}
	return fmt.Sprintf("%d-%d", t.Month(), t.Day())
}
func groupName(card *store.Card, now time.Time) string {
	stamp := time.UnixMilli(card.LastUsed).In(now.Location())
	if now.Sub(stamp) < time.Hour {
		return i18n.T("最近一小时", "Last Hour")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !stamp.Before(today) {
		return i18n.T("今天", "Today")
	}
	if !stamp.Before(today.AddDate(0, 0, -1)) {
		return i18n.T("昨天", "Yesterday")
	}
	return i18n.T("更早", "Earlier")
}
func (p *Panel) card(c *ui.Context, card *store.Card) {
	kind := kindLabel(card.Kind)
	// The border stays 1 DIP in every state so content never shifts; state
	// is carried by its color and the shadow.
	tile := ui.Column(c.Key(card.ID)).Label(i18n.Tf("%s卡片", "%s card", kind)).Size(d.CardWidth, d.CardHeight).Shrink(0).Radius(d.CardRadius).Padding(d.SpaceM).Gap(d.SpaceS).Background(ui.Hex(p.colors.Card)).Border(1, ui.Hex(p.colors.Hairline))
	hover := tile.Hovered()
	selected := card.ID == p.selected
	switch {
	case selected:
		tile.BorderColor(ui.Hex(p.colors.Accent)).Shadow(0, 0, 0, d.FocusHalo, p.soft()).Shadow(0, 4, 14, 0, ui.Hex(p.colors.CardShadow))
	case hover:
		tile.BorderColor(ui.Hex(p.colors.BorderStrong)).Shadow(0, 4, 14, 0, ui.Hex(p.colors.CardShadow))
	default:
		tile.Shadow(0, 1, 3, 0, ui.Hex(p.colors.CardShadow))
	}
	tile.Children(func() {
		ui.Row(c).FillWidth().Height(d.SourceIconSize).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			ui.Icon(c, kindIcon(card.Kind)).Size(d.KindIconSize, d.KindIconSize).Shrink(0).TextColor(ui.Hex(p.colors.Text3))
			// The content is the headline; the default kind title is a quiet
			// caption, while a user-chosen title keeps full emphasis.
			title := ui.Text(c, cmp.Or(card.CustomTitle, kind)).SingleLine().Width(0).Grow(1).Tooltip(cmp.Or(card.CustomTitle, kind))
			if card.CustomTitle != "" {
				title.FontSize(d.FontBody).FontWeight(600).TextColor(ui.Hex(p.colors.Text))
			} else {
				title.FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text2))
			}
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
				ui.Icon(c, filledStarIcon).Label(i18n.T("已收藏", "Favorited")).Size(12, 12).Shrink(0).TextColor(ui.Hex(p.colors.Favorite))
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
		if p.action(c, "preview", i18n.T("预览", "Preview"), previewIcon, p.colors.Text2, false) {
			p.openPreview(card)
		}
		icon, color := starIcon, p.colors.Text2
		if card.Tabs[store.FavoriteTab] {
			icon, color = filledStarIcon, p.colors.Favorite
		}
		if p.action(c, "favorite", favoriteLabel(card), icon, color, false) {
			p.membership(card, store.FavoriteTab)
		}
		if p.action(c, "delete", i18n.T("删除", "Delete"), deleteIcon, p.colors.Text2, true) {
			p.askDelete(card.ID)
		}
	})
}

func (p *Panel) action(c *ui.Context, key, name string, icon *ui.SVG, color string, danger bool) bool {
	b := ui.ButtonBase(c.Key(key)).KeepFocus().Label(name).Tooltip(name).Size(d.CardActionSize, d.CardActionSize).Radius(d.RadiusS).Center()
	if b.Hovered() || b.FocusVisible() {
		b.Background(ui.Hex(p.colors.Surface3))
		if danger {
			color = p.colors.Danger
		} else if color == p.colors.Text2 {
			color = p.colors.Text
		}
	}
	b.Children(func() { ui.Icon(c, icon).Size(d.CardActionIconSize, d.CardActionIconSize).TextColor(ui.Hex(color)) })
	return b.Clicked()
}
func favoriteLabel(c *store.Card) string {
	if c.Tabs[store.FavoriteTab] {
		return i18n.T("取消收藏", "Unfavorite")
	}
	return i18n.T("收藏", "Favorite")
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
	p.previewOpen = true
	if p.Window == nil {
		return
	}
	previewHeight := d.PreviewBodyHeight + 2*d.SpaceL
	if p.previewWindow == nil {
		p.previewWindow = mygo.NewWindow(mygo.WindowOptions{
			Title: i18n.T("Clipory 预览", "Clipory Preview"), Parent: p.Window, Panel: true, Hidden: true,
			Frameless: true, DisableResize: true, Width: d.PreviewWidth,
			Height: previewHeight, Content: ui.View(p.previewView),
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
		p.report(fmt.Errorf(i18n.T("无法快速查看图片：%w", "Unable to quick-look image: %w"), err))
	}
	work := mygo.Screen.DisplayMatching(p.bounds()).WorkArea
	width := min(d.PreviewWidth, max(1, work.Width-2*d.SpaceM))
	height := min(previewHeight, max(1, work.Height-2*d.SpaceM))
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
	if m.Item(i18n.T("粘贴", "Paste")).Chosen() {
		p.write(c.ID, true)
	}
	if m.Item(i18n.T("仅复制", "Copy Only")).Chosen() {
		p.write(c.ID, false)
	}
	if m.Item(favoriteLabel(c)).Chosen() {
		p.membership(c, store.FavoriteTab)
	}
	m.Submenu(i18n.T("添加到 Tab…", "Add to Tab…"), func(sub *ui.Menu) {
		for _, t := range p.history.Tabs {
			if t.ID > store.FavoriteTab && sub.Item(t.Name).Checked(c.Tabs[t.ID]).Chosen() {
				p.membership(c, t.ID)
			}
		}
	}).Disabled(len(p.history.Tabs) <= 2)
	if m.Item(i18n.T("预览", "Preview")).Chosen() {
		p.openPreview(c)
	}
	if m.Item(i18n.T("修改标题", "Edit Title")).Chosen() {
		p.titleEdit = &cardTitleEdit{id: c.ID, draft: c.CustomTitle, defaultTitle: kindLabel(c.Kind)}
	}
	m.Separator()
	if m.Item(i18n.T("删除", "Delete")).Danger().Chosen() {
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
		ui.Text(c, i18n.T("修改标题", "Edit Title")).FontSize(d.FontSubtitle)
		field := ui.TextInput(c, &edit.draft).Label(i18n.T("卡片标题", "Card Title")).Placeholder(i18n.Tf("留空使用「%s」", "Leave blank for \"%s\"", edit.defaultTitle)).Width(d.CardWidth).AutoFocus()
		if edit.err != nil {
			ui.Text(c, i18n.T("保存失败：", "Save failed: ")+edit.err.Error()).TextColor(ui.Hex(p.colors.Danger))
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(d.SpaceS).Children(func() {
			if ui.Button(c, i18n.T("取消", "Cancel")).Clicked() {
				open = false
			}
			if ui.PrimaryButton(c, i18n.T("保存", "Save")).Clicked() || field.Submitted() {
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
				ui.Image(c, result.image).Label(i18n.T("图片文件缩略图", "Image file thumbnail")).Fill().Radius(d.RadiusM).Clip().Fit(ui.Contain)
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
					ui.Image(c, swatch).Fill().Fit(ui.FillBox).Radius(d.RadiusM).Clip().Border(1, ui.Hex(p.colors.Hairline))
					ui.Text(c, content).Absolute().Left(d.SpaceS).Bottom(d.SpaceS).Padding(d.SpaceXS, d.SpaceS).Radius(d.RadiusS).Background(ui.Hex(p.colors.Card)).Shadow(0, 1, 3, 0, ui.Hex(p.colors.CardShadow)).FontSize(d.FontSmall).Font("monospace").TextColor(ui.Hex(p.colors.Text))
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
				if card.Kind == "link" {
					label.TextColor(ui.Hex(p.colors.AccentText))
				}
				if !preview {
					label.MaxLines(d.CardLines).LineHeight(1.4)
					if card.Kind == "code" {
						label.FontSize(d.FontSmall)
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
	if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		p.closePreview()
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyEnter) && !c.ShortcutRepeated() {
		p.write(p.preview.ID, false)
		return
	}
	if c.Shortcut(0, ui.KeyEnter) {
		p.write(p.preview.ID, true)
		return
	}
	pad := float32(d.SpaceL)
	if p.quickLook.NativeView() != 0 {
		pad = d.SpaceM
	}
	ui.Column(c).Fill().Radius(d.RadiusL).Clip().Background(ui.Hex(p.colors.Surface)).Border(1, ui.Hex(p.colors.Border)).TextColor(ui.Hex(p.colors.Text)).Padding(pad).Children(func() {
		if p.quickLook.NativeView() != 0 {
			ui.NativeView(c, &p.quickLook).Label(i18n.T("图片快速查看", "Image Quick Look")).FillWidth().Grow(1).Radius(d.RadiusM).Clip()
		} else {
			p.body(c, &p.preview, p.previewText, true)
		}
	})
	p.showNotice(c)
}

func (p *Panel) confirmDeletion(c *ui.Context) {
	if p.confirmOpen {
		title, message := i18n.T("删除这条记录？", "Delete this record?"), i18n.T("记录会从剪切板、收藏和所有分区中移除。", "This item will be removed from Clipboard, Favorites, and all tabs.")
		if p.deleteTab != 0 {
			title, message = i18n.T("删除这个分区？", "Delete this tab?"), i18n.T("只删这个分区，记录仍在剪切板。", "Only the tab will be removed. Your records remain in Clipboard.")
		}
		if ui.AlertDialogWith(c, &p.confirmOpen, title, message, ui.AlertButton{Label: i18n.T("取消", "Cancel")}, ui.AlertButton{Label: i18n.T("删除", "Delete"), Destructive: true}) == 1 {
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

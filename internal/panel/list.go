package panel

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo/ui"
)

var (
	textKindIcon  = glyph("none", "M4 6h16 M4 12h16 M4 18h10")
	codeKindIcon  = glyph("none", "M8 7l-5 5 5 5 M16 7l5 5-5 5 M13 5l-2 14")
	linkKindIcon  = glyph("none", "M10 13a5 5 0 0 0 7.5 0l2-2a5 5 0 0 0-7-7l-1.2 1.2 M14 11a5 5 0 0 0-7.5 0l-2 2a5 5 0 0 0 7 7l1.2-1.2")
	fileKindIcon  = glyph("none", "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z M14 3v5h5")
	imageKindIcon = glyph("none", "M4 5h16a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z M8.5 10a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3z M21 15l-5-5L6 19")
)

type listSlot struct {
	group        string
	firstInGroup bool
	groupTop     float32
	rowTop       float32
	bottom       float32
}

func computeListLayout(cards []*store.Card, now time.Time) ([]listSlot, float32) {
	slots := make([]listSlot, len(cards))
	var y float32
	var prevGroup string
	for i, card := range cards {
		group := groupName(card, now)
		first := i == 0 || group != prevGroup
		prevGroup = group
		if first {
			if i > 0 {
				y += d.SpaceXS
			}
			slots[i].groupTop = y
			y += d.ListGroupHeight
		} else {
			if i > 0 {
				y += d.ListRowGap
			}
			slots[i].groupTop = y
		}
		slots[i].group = group
		slots[i].firstInGroup = first
		slots[i].rowTop = y
		y += d.ListRowHeight
		slots[i].bottom = y
	}
	return slots, y
}

func (p *Panel) listViewportHeight() float32 {
	const chrome = d.SpaceM + 2*d.SpaceXL + 1 + 2*d.SpaceS
	return max(d.ListRowHeight, float32(p.bounds().Height)-chrome)
}

func (p *Panel) scrollListTo(i int, pos *ui.ScrollState) {
	cards := p.cards()
	if i < 0 || i >= len(cards) {
		return
	}
	slots, _ := computeListLayout(cards, time.Now())
	slot := slots[i]
	viewport := p.listViewportHeight()
	top := slot.rowTop
	if i == 0 {
		top = 0
	}
	pos.Y = min(pos.Y, top)
	pos.Y = max(pos.Y, slot.bottom-viewport)
	if pos.Y < 0 {
		pos.Y = 0
	}
}

func (p *Panel) ensureDetail(card *store.Card) {
	if card == nil {
		p.detailID = 0
		return
	}
	if p.detailID == card.ID {
		return
	}
	p.detailID = card.ID
	p.detailText = card.Excerpt
	p.detailMeta = card.Meta
	p.detailCreated = time.UnixMilli(card.LastUsed).Local()
	p.detailBytes = card.Bytes
	if p.db == nil {
		return
	}
	record, err := p.db.Clip(ctx, card.ID)
	if err != nil {
		return
	}
	p.detailText = record.Content
	p.detailMeta = record.Meta
	p.detailCreated = time.UnixMilli(record.CreatedAt).Local()
	p.detailBytes = record.Bytes
}

func (p *Panel) emptyState(c *ui.Context) {
	ui.Column(c).Grow(1).Center().Gap(d.SpaceXS).Children(func() {
		title, detail := i18n.T("这个分区还没东西", "This tab is empty"), i18n.T("右键任意记录 → 添加到 Tab…", "Right-click any record → Add to Tab…")
		if p.query != "" {
			title, detail = i18n.T("没有匹配的记录", "No matching records"), ""
		} else if p.tab == store.HistoryTab {
			title, detail = i18n.T("剪切板还没东西", "Clipboard history is empty"), i18n.T("复制一段内容后会显示在这里", "Items you copy will appear here")
		}
		ui.Text(c, title).TextColor(ui.Hex(p.colors.Text))
		if detail != "" {
			ui.Text(c, detail).FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text2))
		}
	})
}

func (p *Panel) listView(c *ui.Context, w, h float32) {
	cards := p.cards()
	if len(cards) == 0 {
		p.emptyState(c)
		return
	}
	idx := p.index()
	if idx < 0 {
		idx = 0
		p.selected = cards[0].ID
	}
	selected := cards[idx]
	p.ensureDetail(selected)

	now := c.Now()
	slots, totalHeight := computeListLayout(cards, now)
	listWidth := min(float32(d.ListColumnWidth), w*0.45)
	viewportH := max(float32(d.ListRowHeight), h-float32(d.SpaceM+2*d.SpaceXL+1+2*d.SpaceS))

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex(p.colors.Border)).Children(func() {
		// Left pane: virtualized compact vertical list.
		ui.Box(c).Width(listWidth).Shrink(0).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(ui.Hex(p.colors.Border)).Children(func() {
			pos := p.position()
			const overscan = float32(3 * d.ListRowHeight)
			minY := pos.Y - overscan
			maxY := pos.Y + viewportH + overscan
			first := len(cards)
			end := 0
			for i, slot := range slots {
				if slot.bottom >= minY && i < first {
					first = i
				}
				if slot.groupTop <= maxY {
					end = i + 1
				}
			}
			if first >= len(cards) {
				first = max(0, len(cards)-1)
				end = len(cards)
			}
			if end < first {
				end = first
			}
			list := ui.Scroll(c.Key(fmt.Sprintf("list-%d", p.tab))).Label(i18n.T("记录列表", "Records")).Fill().TrackScroll(pos)
			list.Children(func() {
				ui.Column(c).FillWidth().Padding(d.SpaceS, d.SpaceS).Children(func() {
					if first > 0 {
						ui.Box(c).Height(slots[first].groupTop).Shrink(0)
					}
					for i := first; i < end; i++ {
						slot := slots[i]
						if slot.firstInGroup {
							if i > 0 && i > first {
								ui.Box(c).Height(d.SpaceXS).Shrink(0)
							}
							ui.Row(c.Key(fmt.Sprintf("grp-%d", i))).FillWidth().Height(d.ListGroupHeight).Padding(d.SpaceXS, d.SpaceS, 0, d.SpaceS).AlignItems(ui.Center).Children(func() {
								ui.Text(c, slot.group).SingleLine().FontSize(d.FontCaption).FontWeight(600).TextColor(ui.Hex(p.colors.Text3))
							})
						}
						p.listRow(c, cards[i], now)
						if i != len(cards)-1 && i+1 < end {
							if !slots[i+1].firstInGroup {
								ui.Box(c).Height(d.ListRowGap).Shrink(0)
							}
						}
					}
					if end < len(cards) {
						rem := totalHeight - slots[end-1].bottom
						if rem > 0 {
							ui.Box(c).Height(rem).Shrink(0)
						}
					}
				})
			})
		})

		// Right pane: live preview of the selected record.
		p.listDetail(c, selected)
	})
}

func (p *Panel) listRow(c *ui.Context, card *store.Card, now time.Time) {
	kind := kindLabel(card.Kind)
	selected := card.ID == p.selected
	row := ui.Row(c.Key(card.ID)).Label(i18n.Tf("%s列表项", "%s row", kind)).FillWidth().Height(d.ListRowHeight).Shrink(0).Radius(d.RadiusM).Padding(0, d.SpaceS).AlignItems(ui.Center).Gap(d.SpaceS)
	hover := row.Hovered()
	switch {
	case selected:
		row.Background(p.soft()).Border(1, ui.Hex(p.colors.Accent).Alpha(d.AccentBorderOpacity))
	case hover:
		row.Background(ui.Hex(p.colors.Card)).Border(1, ui.Hex(p.colors.Hairline))
	default:
		row.Border(1, ui.Transparent)
	}
	row.Children(func() {
		p.listRowIcon(c, card)
		summary := listSummary(card)
		ui.Text(c, summary).SingleLine().Width(0).Grow(1).FontSize(d.FontBody).TextColor(ui.Hex(p.colors.Text))
		if card.Tabs[store.FavoriteTab] {
			ui.Icon(c, filledStarIcon).Size(13, 13).Shrink(0).TextColor(ui.Hex(p.colors.Favorite))
		}
		ui.Text(c, relative(card.LastUsed, now)).SingleLine().Shrink(0).FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Text3))
	})
	if row.DoubleClicked() {
		p.selected = card.ID
		p.write(card.ID, false)
	} else if row.Clicked() {
		p.selected = card.ID
	}
	row.ContextMenu(func(m *ui.Menu) { p.cardMenu(m, card) })
}

func (p *Panel) listRowIcon(c *ui.Context, card *store.Card) {
	if card.Kind == "color" && core.IsColor(card.Excerpt) {
		swatch, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1" fill="` + strings.TrimSpace(card.Excerpt) + `"/></svg>`))
		if err == nil {
			ui.Box(c).Size(d.ListIconSize, d.ListIconSize).Shrink(0).Radius(d.RadiusS).Border(1, ui.Hex(p.colors.BorderStrong)).Clip().Children(func() {
				ui.Image(c, swatch).Fill().Fit(ui.FillBox)
			})
			return
		}
	}
	if card.Kind == "image" || localImagePath(card.Kind, card.Excerpt) != "" || store.FilePreview(card.Meta) != "" {
		box := ui.Box(c.Key(fmt.Sprintf("thumb-%d", card.ID))).Size(d.ListIconSize, d.ListIconSize).Shrink(0).Radius(d.RadiusS).Clip().Center().Background(ui.Hex(p.colors.Surface3))
		box.Children(func() {
			if res := p.fileImageSized(c, box, card, card.Excerpt, false, d.ListIconPixels); res != nil && res.image != nil {
				ui.Image(c, res.image).Label(i18n.T("列表缩略图", "List thumbnail")).Fill().Fit(ui.Contain)
			} else {
				ui.Icon(c, imageKindIcon).Size(14, 14).TextColor(ui.Hex(p.colors.Text2))
			}
		})
		return
	}
	if p.showSource {
		p.appIconSized(c, card, d.ListIconSize, d.FontCaption)
		return
	}
	ui.Box(c).Size(d.ListIconSize, d.ListIconSize).Shrink(0).Radius(d.RadiusS).Center().Background(ui.Hex(p.colors.Surface3)).Children(func() {
		ui.Icon(c, kindIcon(card.Kind)).Size(14, 14).TextColor(ui.Hex(p.colors.Text2))
	})
}

func kindIcon(kind string) *ui.SVG {
	switch kind {
	case "code":
		return codeKindIcon
	case "link":
		return linkKindIcon
	case "files":
		return fileKindIcon
	case "image":
		return imageKindIcon
	default:
		return textKindIcon
	}
}

func listSummary(card *store.Card) string {
	if title := strings.TrimSpace(card.CustomTitle); title != "" {
		return title
	}
	switch card.Kind {
	case "image":
		return i18n.T("图片", "Image")
	case "files":
		var files []string
		if json.Unmarshal([]byte(card.Excerpt), &files) == nil && len(files) > 0 {
			first := filepath.Base(files[0])
			if first == "" || first == "." || first == "/" {
				first = files[0]
			}
			if len(files) > 1 {
				return i18n.Tf("%s 等 %d 个文件", "%s and %d files", first, len(files))
			}
			return first
		}
	}
	collapsed := strings.Join(strings.Fields(card.Excerpt), " ")
	if collapsed != "" {
		return collapsed
	}
	return kindLabel(card.Kind)
}

func (p *Panel) listDetail(c *ui.Context, card *store.Card) {
	detailCard := *card
	detailCard.Meta = p.detailMeta

	ui.Column(c.Key("list-detail")).Label(i18n.T("内容预览", "Content Preview")).Grow(1).MinWidth(0).FillHeight().Padding(d.SpaceM, d.SpaceL).Gap(d.SpaceS).Children(func() {
		// Header: title + source app.
		ui.Row(c).FillWidth().Height(d.SpaceXXL).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			title := cmp.Or(card.CustomTitle, kindLabel(card.Kind))
			ui.Text(c, title).SingleLine().Width(0).Grow(1).FontSize(d.FontSubtitle).FontWeight(600).TextColor(ui.Hex(p.colors.Text)).Tooltip(title)
			if p.showSource {
				p.appIconSized(c, card, d.ListIconSize, d.FontCaption)
				ui.Text(c, appName(card.App)).SingleLine().FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text2))
			}
		})

		// Body: full scrollable preview reusing card/preview body renderer.
		ui.Column(c.Key(fmt.Sprintf("detail-body-%d", card.ID))).FillWidth().Grow(1).MinHeight(0).Padding(d.SpaceM).Radius(d.RadiusM).Background(ui.Hex(p.colors.Card)).Border(1, ui.Hex(p.colors.Hairline)).Shadow(0, 1, 3, 0, ui.Hex(p.colors.CardShadow)).Children(func() {
			p.body(c, &detailCard, p.detailText, true)
		})

		// Metadata line.
		size := i18n.Tf("%d 字符", "%d chars", utf8.RuneCountInString(p.detailText))
		if card.Kind == "image" || card.Kind == "files" {
			size = i18n.Tf("%d 字节", "%d bytes", p.detailBytes)
		}
		status := i18n.T("普通记录", "Normal")
		if card.Tabs[store.FavoriteTab] {
			status = i18n.T("已收藏", "Favorited")
		}
		ui.Text(c, i18n.Tf("复制时间 %s · %s · %s", "Copied %s · %s · %s", p.detailCreated.Format("2006-01-02 15:04"), size, status)).SingleLine().FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Text3))

		// Action bar.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			p.cardActions(c, card)
			ui.Box(c).Grow(1)
			if p.detailButton(c, "copy", i18n.T("仅复制", "Copy Only"), false) {
				p.write(card.ID, false)
			}
			if p.detailButton(c, "paste", i18n.T("粘贴", "Paste"), true) {
				p.write(card.ID, true)
			}
		})
	})
}

func (p *Panel) detailButton(c *ui.Context, key, label string, primary bool) bool {
	btn := ui.ButtonBase(c.Key("detail-"+key)).KeepFocus().Label(label).Height(d.SpaceXXL+d.SpaceXS).Padding(0, d.SpaceM).Radius(d.RadiusS).Center()
	if primary {
		btn.Background(ui.Hex(p.colors.Accent))
		btn.Children(func() {
			ui.Text(c, label).SingleLine().FontSize(d.FontSmall).TextColor(ui.RGB(255, 255, 255))
		})
	} else {
		bg := p.colors.Card
		if btn.Hovered() {
			bg = p.colors.Surface3
		}
		btn.Background(ui.Hex(bg)).Border(1, ui.Hex(p.colors.Hairline))
		btn.Children(func() {
			ui.Text(c, label).SingleLine().FontSize(d.FontSmall).TextColor(ui.Hex(p.colors.Text))
		})
	}
	return btn.Clicked()
}

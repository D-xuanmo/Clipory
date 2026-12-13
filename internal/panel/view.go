package panel

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (p *Panel) soft() ui.Color {
	return ui.Hex(p.colors.Accent).Alpha(p.colors.AccentSoftOpacity)
}
func (p *Panel) view(c *ui.Context) {
	w, h := c.Size()
	c.Root().Background(ui.Transparent)
	if p.Window != nil {
		p.colors = d.Light
		if mygo.Theme.IsDark() {
			p.colors = d.Dark
		}
	}
	surface := ui.Hex(p.colors.Panel)
	if p.glass {
		surface = surface.Alpha(d.SurfaceOpacity)
	}
	root := ui.Column(c).Fill().Radius(d.RadiusL).Clip().PaddingTop(d.SpaceM).Background(surface).TextColor(ui.Hex(p.colors.Text)).FontSize(d.FontBody)
	root.Children(func() {
		if p.isList() {
			ui.Column(c).Grow(1).MinHeight(0).Children(func() {
				p.toolbar(c, w)
				p.listView(c, w, h)
			})
			return
		}
		content := func() {
			p.toolbar(c, w)
			p.strip(c, w)
		}
		const minContent = 2*d.SpaceXL + d.SpaceS + d.SpaceL + d.SpaceXS + d.CardHeight + d.SpaceXS
		if h < d.SpaceM+minContent {
			ui.Scroll(c.Key("compact")).Grow(1).Children(func() { ui.Column(c).FillWidth().MinHeight(minContent).Children(content) })
		} else {
			ui.Column(c).Grow(1).Children(content)
		}
	})
	if !p.previewOpen {
		p.confirmDeletion(c)
		p.editCardTitle(c)
	}
	p.showNotice(c)
	if p.visible {
		now := c.Now()
		c.After(time.Minute - now.Sub(now.Truncate(time.Minute)))
	}
}

func (p *Panel) showNotice(c *ui.Context) {
	now := c.Now()
	if p.notice != "" && p.noticeUntil.After(now) {
		ui.Text(c, p.notice).Absolute().Right(d.SpaceL).Bottom(d.SpaceXXL).Padding(d.SpaceS, d.SpaceM).Radius(d.RadiusM).Background(ui.Hex(p.colors.Card)).Border(1, ui.Hex(p.colors.Hairline)).Shadow(0, 6, 18, 0, ui.Hex(p.colors.CardShadow)).TextColor(ui.Hex(p.colors.Text))
		c.After(p.noticeUntil.Sub(now))
	}
}

func (p *Panel) keys(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) {
		p.hide(nil)
		return
	}
	if (!p.search.Focused(c) && c.Shortcut(0, ui.KeySlash)) || c.Shortcut(ui.Cmd, ui.KeyF) {
		p.search.Focus(c)
	}
	for n := range 9 {
		if c.Shortcut(ui.Cmd, ui.Key1+ui.Key(n)) && n < len(p.cards()) {
			p.choose(n)
			p.write(p.selected, true)
			return
		}
	}
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeyP} {
		if c.Shortcut(ui.Cmd, k) && !c.ShortcutRepeated() {
			p.cardCommand(k)
			return
		}
	}
	if !p.search.Focused(c) {
		if p.selected != 0 && (c.Shortcut(ui.Cmd, ui.KeyBackspace) || c.Shortcut(ui.Cmd, ui.KeyDelete)) && !c.ShortcutRepeated() {
			p.askDelete(p.selected)
			return
		}
		if c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
			if i := p.index(); i >= 0 {
				p.openPreview(p.cards()[i])
			}
			return
		}
	}
	for _, k := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyEnter} {
		if p.isList() && p.search.Focused(c) && (k == ui.KeyLeft || k == ui.KeyRight) {
			continue
		}
		if c.Shortcut(0, k) {
			p.navigate(k)
		}
	}
}
func (p *Panel) cardCommand(k ui.Key) bool {
	i := p.index()
	if i < 0 {
		return false
	}
	card := p.cards()[i]
	switch k {
	case ui.KeyEnter:
		p.write(card.ID, false)
	case ui.KeyP:
		p.membership(card, store.FavoriteTab)
	default:
		return false
	}
	return true
}
func (p *Panel) navigate(k ui.Key) bool {
	switch k {
	case ui.KeyLeft, ui.KeyUp:
		p.choose(p.index() - 1)
	case ui.KeyRight, ui.KeyDown:
		p.choose(p.index() + 1)
	case ui.KeyEnter:
		p.write(p.selected, !p.copyOnEnter)
	default:
		return false
	}
	return true
}

var settingsIcon = glyph("none", "M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z M19.4 15a1.6 1.6 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.6 1.6 0 0 0-2.7 1.1V21a2 2 0 1 1-4 0v-.1A1.6 1.6 0 0 0 7.5 19.4l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.6 1.6 0 0 0 3 15H3a2 2 0 1 1 0-4h.1A1.6 1.6 0 0 0 4.6 8.5l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1A1.6 1.6 0 0 0 10 4.6V4a2 2 0 1 1 4 0v.1a1.6 1.6 0 0 0 2.5 1.4l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.6 1.6 0 0 0 1.1 2.7H21a2 2 0 1 1 0 4h-.1a1.6 1.6 0 0 0-1.5 1Z")
var listModeIcon = glyph("none", "M4 6h16 M4 12h16 M4 18h16")
var cardModeIcon = glyph("none", "M3 5h5v14H3z M10 5h5v14h-5z M17 5h4v14h-4z")
var plusIcon = glyph("none", "M12 5v14 M5 12h14")
var searchIcon = glyph("none", "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14z M20 20l-3.5-3.5")
var updateAvailableIcon = glyph("none", "M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18z M12 8v7 M8.8 12.2L12 15.4l3.2-3.2")

// toolbarButton keeps the 40 DIP hit target while painting a compact hover
// chip, so the toolbar reads lighter than its click areas.
func (p *Panel) toolbarButton(c *ui.Context, key, label string, icon *ui.SVG) bool {
	button := ui.ButtonBase(c.Key(key)).KeepFocus().Label(label).Tooltip(label).Size(40, 40).Shrink(0).Center()
	active := button.Hovered() || button.FocusVisible()
	color := p.colors.Text2
	if active {
		color = p.colors.Text
	}
	button.Children(func() {
		chip := ui.Box(c).Size(d.ToolbarButtonSize, d.ToolbarButtonSize).Radius(d.RadiusM).Center()
		if active {
			chip.Background(ui.Hex(p.colors.Surface3))
		}
		chip.Children(func() { ui.Icon(c, icon).Size(d.ToolbarIconSize, d.ToolbarIconSize).TextColor(ui.Hex(color)) })
	})
	return button.Clicked()
}

func (p *Panel) updateToolbarButton(c *ui.Context, version string) bool {
	ver := version
	if ver != "" && ver[0] >= '0' && ver[0] <= '9' {
		ver = "v" + ver
	}
	label := i18n.Tf("发现新版本 %s，点击更新", "Update available (%s)", ver)
	button := ui.ButtonBase(c.Key("update-available")).KeepFocus().Label(i18n.T("发现新版本", "Update Available")).Tooltip(label).Size(40, 40).Shrink(0).Center()
	amber := ui.Hex(p.colors.Favorite)
	bgAlpha := float32(0.14)
	if button.Hovered() || button.FocusVisible() {
		bgAlpha = 0.24
	}
	button.Children(func() {
		ui.Box(c).Size(d.ToolbarButtonSize, d.ToolbarButtonSize).Radius(d.RadiusM).Center().
			Background(amber.Alpha(bgAlpha)).Border(1, amber.Alpha(0.32)).Children(func() {
			ui.Icon(c, updateAvailableIcon).Size(d.ToolbarIconSize, d.ToolbarIconSize).TextColor(amber)
			ui.Box(c).Size(6, 6).Radius(d.RadiusPill).Background(amber).Absolute().Top(3).Right(3)
		})
	})
	return button.Clicked()
}

func (p *Panel) toolbar(c *ui.Context, w float32) {
	ui.Row(c).FillWidth().Height(2*d.SpaceXL).Padding(0, d.SpaceL).AlignItems(ui.Center).Gap(d.SpaceM).Children(func() {
		searchWidth := min(d.SearchMaxWidth, w*d.SearchWidthFraction)
		if p.isList() {
			searchWidth = min(280, w*0.34)
		}
		field := ui.TextInputBase(c.Key("search"), &p.query).Bind(&p.search).Label(i18n.T("搜索剪切板", "Search clipboard")).Placeholder(i18n.T("搜索剪切板…", "Search clipboard…")).Width(searchWidth).Height(2*d.SpaceL).Shrink(0).Padding(0, d.SpaceM, 0, d.SpaceM+d.ToolbarIconSize).Radius(d.RadiusM).Background(ui.Hex(p.colors.Card)).TextColor(ui.Hex(p.colors.Text)).CaretColor(ui.Hex(p.colors.Accent)).PlaceholderColor(ui.Hex(p.colors.Text3))
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == ui.Cmd {
				return p.cardCommand(k.Key)
			}
			if k.Mods != 0 {
				return false
			}
			if p.isList() && (k.Key == ui.KeyLeft || k.Key == ui.KeyRight) {
				return false
			}
			return p.navigate(k.Key)
		})
		if !field.Composing() && p.editID == 0 && p.titleEdit == nil && !p.previewOpen && !p.confirmOpen {
			p.keys(c)
		}
		if field.Focused() {
			field.Border(1, ui.Hex(p.colors.Accent)).Shadow(0, 0, 0, d.FocusHalo, p.soft())
		} else {
			field.Border(1, ui.Hex(p.colors.Hairline)).Shadow(0, 1, 2, 0, ui.Hex(p.colors.CardShadow))
		}
		// The magnifier sits in the field's left padding; the toolbar row is
		// 2*SpaceXL tall with the field centered in it.
		const searchGlyph = 14
		ui.Icon(c, searchIcon).Size(searchGlyph, searchGlyph).Absolute().Left(d.SpaceL + d.SpaceM - 2).Top((2*d.SpaceXL - searchGlyph) / 2).TextColor(ui.Hex(p.colors.Text3))
		if field.Changed() {
			pos := p.position()
			pos.X, pos.Y = 0, 0
			p.refresh()
		}
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Scrollbars(false).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
				for _, t := range p.history.Tabs {
					if p.editID == t.ID {
						p.tabEditor(c)
					} else {
						p.tabButton(c, t)
					}
				}
				if p.editID < 0 {
					p.tabEditor(c)
				} else {
					add := ui.ButtonBase(c.Key("add-tab")).Size(2*d.SpaceL, 2*d.SpaceL).Radius(d.RadiusPill).Center().Label(i18n.T("添加分区", "Add Tab")).Tooltip(i18n.T("添加分区", "Add Tab"))
					addColor := p.colors.Text3
					if add.Hovered() {
						add.Background(ui.Hex(p.colors.Surface3))
						addColor = p.colors.Text
					}
					add.Children(func() { ui.Icon(c, plusIcon).Size(16, 16).TextColor(ui.Hex(addColor)) })
					if add.Clicked() {
						p.editID = -1
						p.editName = ""
						p.focusEditor = true
					}
				}
			})
		})
		ui.Row(c).AlignItems(ui.Center).Gap(0).Shrink(0).Children(func() {
			layoutIcon, layoutLabel := listModeIcon, i18n.T("切换为列表模式", "Switch to List View")
			if p.isList() {
				layoutIcon, layoutLabel = cardModeIcon, i18n.T("切换为卡片模式", "Switch to Card View")
			}
			if p.toolbarButton(c, "layout-toggle", layoutLabel, layoutIcon) {
				p.toggleLayout()
			}
			if avail := p.updateAvailable(); avail != "" {
				if p.updateToolbarButton(c, avail) {
					p.hide(nil)
					if p.TriggerUpdate != nil {
						p.TriggerUpdate()
					} else if p.OpenSettings != nil {
						p.OpenSettings()
					}
				}
			}
			if p.OpenSettings != nil {
				if p.toolbarButton(c, "settings", i18n.T("设置", "Settings"), settingsIcon) {
					p.hide(nil)
					p.OpenSettings()
				}
			}
		})
	})
}
func (p *Panel) tabEditor(c *ui.Context) {
	edit := ui.TextInputBase(c.Key("tab-editor"), &p.editName).Width(8*d.SpaceL).Height(2*d.SpaceL).Label(i18n.T("分区名称", "Tab Name")).Placeholder(i18n.T("分区名称", "Tab name")).Padding(0, d.SpaceS).Radius(d.RadiusM).Background(ui.Hex(p.colors.Surface2)).Border(1, ui.Hex(p.colors.Accent)).TextColor(ui.Hex(p.colors.Text))
	if p.focusEditor {
		p.focusEditor = false
		edit.Focus()
		edit.ScrollIntoView()
	}
	if edit.Submitted() {
		p.saveTab()
	} else if c.Shortcut(0, ui.KeyEscape) {
		p.editID = 0
	}
}
func (p *Panel) tabButton(c *ui.Context, t store.Tab) {
	active := t.ID == p.tab
	displayName := i18n.TabName(t.ID, t.Name)
	btn := ui.ButtonBase(c.Key(t.ID)).KeepFocus().Label(displayName).Height(2*d.SpaceL).Padding(0, d.SpaceM).Radius(d.RadiusPill).AlignItems(ui.Center)
	col, countCol := p.colors.Text2, p.colors.Text3
	if active {
		btn.Background(p.soft()).Border(1, ui.Hex(p.colors.Accent).Alpha(d.AccentBorderOpacity))
		col, countCol = p.colors.AccentText, p.colors.AccentText
	} else if btn.Hovered() {
		btn.Background(ui.Hex(p.colors.Surface3)).Border(1, ui.Transparent)
		col = p.colors.Text
	} else {
		btn.Border(1, ui.Transparent)
	}
	btn.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceXS + 2).Children(func() {
			name := ui.Text(c, displayName).SingleLine().TextColor(ui.Hex(col))
			if active {
				name.FontWeight(600)
			}
			count := ui.Text(c, strconv.Itoa(t.Count)).FontSize(d.FontCaption).TextColor(ui.Hex(countCol))
			if active {
				count.Opacity(.75)
			}
		})
	})
	if btn.Clicked() {
		p.switchTab(t.ID)
	}
	if t.ID > store.FavoriteTab {
		btn.ContextMenu(func(m *ui.Menu) {
			if m.Item(i18n.T("重命名", "Rename")).Chosen() {
				p.editID = t.ID
				p.editName = t.Name
				p.focusEditor = true
			}
			if m.Item(i18n.T("删除分区", "Delete Tab")).Danger().Chosen() {
				p.deleteTab = t.ID
				p.deleteClip = 0
				p.confirmOpen = true
			}
		})
	}
}
func (p *Panel) strip(c *ui.Context, w float32) {
	cards := p.cards()
	if len(cards) == 0 {
		ui.Column(c).Grow(1).Center().Gap(d.SpaceXS).Children(func() {
			title, detail := i18n.T("这个分区还没东西", "This tab is empty"), i18n.T("右键任意卡片 → 添加到 Tab…", "Right-click any card → Add to Tab…")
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
		return
	}
	pos := p.position()
	const stride = d.CardWidth + d.CardGap
	// Leave spacers for offscreen records; scrolling never creates a view or
	// decodes a thumbnail for the entire history.
	first := max(0, min(len(cards)-1, int(pos.X/float32(stride))-3))
	end := min(len(cards), first+int(math.Ceil(float64(w)/float64(stride)))+7)
	strip := ui.ScrollHorizontal(c.Key(fmt.Sprintf("strip-%d", p.tab))).Label(i18n.T("卡片列表", "Cards")).Grow(1).TrackScroll(pos)
	strip.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || math.Abs(float64(ev.DY)) <= math.Abs(float64(ev.DX)) {
			return false
		}
		pos.X = max(0, min(pos.X+ev.DY, float32(len(cards)*stride-d.CardGap+2*d.SpaceL)-w))
		return true
	})
	strip.Children(func() {
		ui.Row(c).FillHeight().AlignItems(ui.Start).Padding(d.SpaceS, d.SpaceL, d.SpaceXS, d.SpaceL).Children(func() {
			if first > 0 {
				ui.Box(c).Width(float32(first * stride)).Shrink(0)
			}
			for i := first; i < end; i++ {
				group := groupName(cards[i], c.Now())
				firstInGroup := i == 0 || group != groupName(cards[i-1], c.Now())
				ui.Column(c.Key(cards[i].ID)).Width(d.CardWidth).Shrink(0).Gap(d.SpaceXS).Children(func() {
					if firstInGroup {
						ui.Text(c, group).Height(d.SpaceL).FontSize(d.FontCaption).FontWeight(600).TextColor(ui.Hex(p.colors.Text3))
					} else {
						ui.Box(c).Height(d.SpaceL)
					}
					p.card(c, cards[i])
				})
				if i != len(cards)-1 {
					ui.Box(c).Width(d.CardGap).Shrink(0)
				}
			}
			if end < len(cards) {
				ui.Box(c).Width(float32((len(cards)-end)*stride - d.CardGap)).Shrink(0)
			}
		})
	})
}

package panel

import (
	"fmt"
	"math"
	"strconv"
	"time"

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
	surface := ui.Hex(p.colors.Surface)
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
		ui.Text(c, p.notice).Absolute().Right(d.SpaceL).Bottom(d.SpaceXXL).Padding(d.SpaceS, d.SpaceM).Radius(d.RadiusS).Background(ui.Hex(p.colors.Surface3)).TextColor(ui.Hex(p.colors.Text))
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

func (p *Panel) toolbar(c *ui.Context, w float32) {
	ui.Row(c).FillWidth().Height(2*d.SpaceXL).Padding(0, d.SpaceL).AlignItems(ui.Center).Gap(d.SpaceM).Children(func() {
		searchWidth := min(d.SearchMaxWidth, w*d.SearchWidthFraction)
		if p.isList() {
			searchWidth = min(280, w*0.34)
		}
		field := ui.TextInputBase(c.Key("search"), &p.query).Bind(&p.search).Label("搜索剪切板").Placeholder("搜索剪切板…").Width(searchWidth).Height(2*d.SpaceL).Shrink(0).Padding(0, d.SpaceM).Radius(d.RadiusM).Background(ui.Hex(p.colors.Surface2)).TextColor(ui.Hex(p.colors.Text)).CaretColor(ui.Hex(p.colors.Accent)).PlaceholderColor(ui.Hex(p.colors.Text3))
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
			field.Border(1, ui.Hex(p.colors.Border))
		}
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
					add := ui.ButtonBase(c.Key("add-tab")).Size(2*d.SpaceL, 2*d.SpaceL).Radius(d.RadiusPill).Center().Border(1, ui.Hex(p.colors.BorderStrong)).BorderStyle(ui.BorderDashed).Label("添加分区")
					add.Children(func() { ui.Text(c, "＋").TextColor(ui.Hex(p.colors.Text2)).FontSize(d.FontSubtitle) })
					if add.Clicked() {
						p.editID = -1
						p.editName = ""
						p.focusEditor = true
					}
				}
			})
		})
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceXS).Shrink(0).Children(func() {
			layoutIcon, layoutLabel := listModeIcon, "切换为列表模式"
			if p.isList() {
				layoutIcon, layoutLabel = cardModeIcon, "切换为卡片模式"
			}
			toggle := ui.ButtonBase(c.Key("layout-toggle")).KeepFocus().Label(layoutLabel).Tooltip(layoutLabel).Size(40, 40).Shrink(0).Center()
			toggleColor := p.colors.Text2
			if toggle.Hovered() || toggle.FocusVisible() {
				toggleColor = p.colors.Accent
			}
			toggle.Children(func() { ui.Icon(c, layoutIcon).Size(d.ToolbarIconSize, d.ToolbarIconSize).TextColor(ui.Hex(toggleColor)) })
			if toggle.Clicked() {
				p.toggleLayout()
			}
			if p.OpenSettings != nil {
				button := ui.ButtonBase(c.Key("settings")).Label("设置").Tooltip("设置").Size(40, 40).Shrink(0).Center()
				color := p.colors.Text2
				if button.Hovered() || button.FocusVisible() {
					color = p.colors.Accent
				}
				button.Children(func() { ui.Icon(c, settingsIcon).Size(d.ToolbarIconSize, d.ToolbarIconSize).TextColor(ui.Hex(color)) })
				if button.Clicked() {
					p.hide(nil)
					p.OpenSettings()
				}
			}
		})
	})
}
func (p *Panel) tabEditor(c *ui.Context) {
	edit := ui.TextInputBase(c.Key("tab-editor"), &p.editName).Width(8*d.SpaceL).Height(2*d.SpaceL).Label("分区名称").Placeholder("分区名称").Padding(0, d.SpaceS).Radius(d.RadiusM).Background(ui.Hex(p.colors.Surface2)).Border(1, ui.Hex(p.colors.Accent)).TextColor(ui.Hex(p.colors.Text))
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
	btn := ui.ButtonBase(c.Key(t.ID)).KeepFocus().Label(t.Name).Height(2*d.SpaceL).Padding(0, d.SpaceM).Radius(d.RadiusPill).AlignItems(ui.Center)
	col := p.colors.Text2
	if active {
		btn.Background(p.soft()).Border(1, ui.Hex(p.colors.Accent).Alpha(d.AccentBorderOpacity))
		col = p.colors.AccentText
	}
	btn.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(d.SpaceS).Children(func() {
			ui.Text(c, t.Name).SingleLine().TextColor(ui.Hex(col))
			ui.Text(c, strconv.Itoa(t.Count)).FontSize(d.FontCaption).TextColor(ui.Hex(col))
		})
	})
	if btn.Clicked() {
		p.switchTab(t.ID)
	}
	if t.ID > store.FavoriteTab {
		btn.ContextMenu(func(m *ui.Menu) {
			if m.Item("重命名").Chosen() {
				p.editID = t.ID
				p.editName = t.Name
				p.focusEditor = true
			}
			if m.Item("删除分区").Danger().Chosen() {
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
			title, detail := "这个分区还没东西", "右键任意卡片 → 添加到 Tab…"
			if p.query != "" {
				title, detail = "没有匹配的记录", ""
			} else if p.tab == store.HistoryTab {
				title, detail = "剪切板还没东西", "复制一段内容后会显示在这里"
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
	strip := ui.ScrollHorizontal(c.Key(fmt.Sprintf("strip-%d", p.tab))).Label("卡片列表").Grow(1).TrackScroll(pos)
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
						ui.Text(c, group).Height(d.SpaceL).FontSize(d.FontCaption).TextColor(ui.Hex(p.colors.Text2))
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

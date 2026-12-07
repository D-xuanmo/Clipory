// Package preferences implements the native settings window and the first-run guide.
package preferences

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/D-xuanmo/Clipory/assets"
	"github.com/D-xuanmo/Clipory/internal/pastekey"
	"github.com/D-xuanmo/Clipory/internal/settings"
	"github.com/D-xuanmo/Clipory/internal/store"
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

const CheckForUpdatesLabel = "检查更新"

var ctx = context.Background()

type Window struct {
	db       *store.Store
	onChange func() error
	native   *mygo.Window

	page             settingsPage
	guide            bool
	quitting         bool
	loaded           bool
	atLogin          bool
	encrypted        bool
	pasteAccess      error
	clipboardStatus  string
	clipboardBlocked bool

	message      string
	busy         string
	confirmTitle string
	confirmBody  string
	confirmOpen  bool
	confirm      func()

	values            map[string]string
	checks            map[string]*bool
	selections        map[string]*string
	recording         bool
	ignoredAppDetails map[string]ignoredAppDisplay
	sizeMB            string
	usage             store.DiskUsage
	editingTab        int64
	tabName           string
	tabs              []store.TabCount
}

func New(db *store.Store, onChange func() error) *Window {
	return &Window{db: db, onChange: onChange}
}

func (w *Window) Show()           { w.open(false) }
func (w *Window) ShowOnboarding() { w.open(true) }
func (w *Window) Visible() bool   { return w.native != nil && w.native.IsVisible() }

func (w *Window) open(guide bool) {
	if w.busy != "" {
		w.native.Show()
		w.native.Focus()
		return
	}
	resize := w.native == nil || w.guide != guide || !w.Visible()
	w.guide, w.message = guide, ""
	w.recording, w.confirm = false, nil
	if w.native == nil {
		w.native = mygo.NewWindow(mygo.WindowOptions{Title: "Clipory · 设置", Width: 750, Height: 535, MinWidth: 580, MinHeight: 430, Hidden: true, Content: ui.View(w.view)})
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if w.busy != "" {
				e.PreventDefault()
				return
			}
			w.quitting = true
		})
		mygo.App.OnQuitCanceled(func() { w.quitting = false })
		w.native.OnClose(func(e *mygo.CloseEvent) {
			if !w.quitting {
				e.PreventDefault()
				w.Dismiss()
			}
		})
		w.native.OnFocus(func() {
			if w.guide {
				w.refreshPermissions()
			}
			w.native.Invalidate()
		})
	}
	w.reload()
	if guide {
		w.native.SetTitle("欢迎使用 Clipory")
		if resize {
			w.native.SetMinimumSize(420, 320)
			w.native.SetSize(520, 378)
			w.native.Center()
		}
		w.refreshPermissions()
	} else {
		w.native.SetTitle("Clipory · 设置")
		if resize {
			w.native.SetMinimumSize(580, 430)
			w.native.SetSize(720, 500)
			w.native.Center()
		}
	}
	w.native.Show()
	w.native.Focus()
	w.native.Invalidate()
}

func (w *Window) Dismiss() {
	if !w.Visible() || w.busy != "" {
		return
	}
	if w.guide {
		if err := w.db.SetSetting(ctx, "onboarding.seen", "true"); err != nil {
			w.fail(err)
			w.native.Invalidate()
			return
		}
	}
	w.recording, w.guide, w.confirm = false, false, nil
	w.native.Hide()
}

func (w *Window) reload() {
	w.loaded = false
	w.checks = make(map[string]*bool)
	w.selections = make(map[string]*string)
	values := make(map[string]string)
	for key := range settings.Defaults() {
		v, err := w.db.Setting(ctx, key)
		if err != nil {
			w.fail(err)
			return
		}
		values[key] = v
	}
	w.values = values
	w.atLogin = mygo.App.OpenAtLogin()
	w.encrypted = w.db.Encrypted()
	if n, err := strconv.Atoi(values["ignore.max_bytes"]); err == nil {
		w.sizeMB = strconv.Itoa(n >> 20)
	}
	w.loaded = true
	if !w.guide {
		w.loadPage()
	}
}

func (w *Window) loadPage() {
	switch w.page {
	case privacyPage:
		w.ignoredAppDetails = make(map[string]ignoredAppDisplay)
	case historyPage:
		stats, err := w.db.Usage(ctx)
		if err != nil {
			w.fail(err)
			return
		}
		w.usage = stats
	case tabsPage:
		tabs, err := w.db.TabCounts(ctx)
		if err != nil {
			w.fail(err)
			return
		}
		w.tabs = tabs
	}
}

func (w *Window) fail(err error) {
	w.message = err.Error()
	log.Printf("Clipory settings: %v", err)
}

func (w *Window) save(key, value string) {
	old := w.values[key]
	if old == value {
		return
	}
	if err := w.db.SetSetting(ctx, key, value); err != nil {
		w.fail(err)
		return
	}
	w.values[key], w.message = value, ""
	if err := w.onChange(); err != nil {
		// Registration/appearance can fail at runtime (for example a reserved
		// shortcut). Keep the stored preference and live panel in agreement.
		if key == "hotkey.toggle" || strings.HasPrefix(key, "appearance.") || strings.HasPrefix(key, "general.") {
			restore := w.db.SetSetting(ctx, key, old)
			if restore == nil {
				w.values[key] = old
				restore = w.onChange()
			}
			err = errors.Join(err, restore)
		}
		w.fail(err)
	}
}

func (w *Window) ask(title, body string, action func()) {
	w.confirmTitle, w.confirmBody, w.confirm, w.confirmOpen = title, body, action, true
}

func (w *Window) work(label string, action func() error) {
	if w.busy != "" {
		return
	}
	w.busy, w.message = label, ""
	go func() {
		err := action()
		w.native.Update(func() {
			w.busy = ""
			if err == nil {
				err = w.onChange()
			}
			w.reload()
			if err != nil {
				w.fail(err)
			}
		})
	}()
}

func (w *Window) view(c *ui.Context) {
	if w.guide {
		w.guideView(c)
		return
	}
	pal := palette(c)
	ui.Row(c).Fill().Background(ui.Hex(pal.Background)).Children(func() {
		w.sidebar(c, pal)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			page := pages[w.page]
			ui.Scroll(c.Key(page.name)).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Padding(24, 20).Gap(16).Disabled(w.busy != "").Children(func() {
					ui.Text(c, page.name).Role(ui.RoleHeading).Level(1).FontSize(22).FontWeight(650).TextColor(ui.Hex(pal.Text))
					if !w.loaded {
						if ui.Button(c, "重试").Clicked() {
							w.reload()
						}
						return
					}
					settingGroup(c).Children(func() {
						switch w.page {
						case generalPage:
							w.general(c)
						case tabsPage:
							w.tabManagement(c)
						case historyPage:
							w.history(c)
						case privacyPage:
							w.privacy(c)
						case aboutPage:
							w.about(c)
						}
					})
					if w.page == privacyPage {
						settingGroup(c.Key("appFilters")).Role(ui.RoleGroup).Label("应用过滤").Children(func() {
							w.ignoredApplications(c)
						})
					}
				})
			})
			ui.Row(c).FillWidth().Padding(10, 20).Gap(12).AlignItems(ui.Center).Children(func() {
				switch {
				case w.busy != "":
					ui.Text(c, w.busy).Grow(1).MinWidth(0).FontSize(14)
				case w.message != "":
					ui.Text(c, w.message).Grow(1).MinWidth(0).FontSize(14).TextColor(ui.Hex(pal.Danger))
				default:
					ui.Box(c).Grow(1)
				}
				if ui.Button(c, "完成").Disabled(w.busy != "").Clicked() {
					w.Dismiss()
				}
			})
		})
	})
	if w.confirm != nil {
		answer := ui.AlertDialogWith(c, &w.confirmOpen, w.confirmTitle, w.confirmBody, ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认", Destructive: true})
		if answer != -1 || !w.confirmOpen {
			action := w.confirm
			w.confirm = nil
			if answer == 1 {
				action()
			}
		}
	} else if c.Shortcut(0, ui.KeyEscape) && !w.recording {
		w.Dismiss()
	}
}

func settingGroup(c *ui.Context) ui.Element {
	border := ui.Hex(palette(c).Border)
	return ui.Column(c).FillWidth().Radius(12).Border(1, border).Background(border).Gap(1).Clip()
}

func settingRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().MinHeight(49).Padding(9, 14).AlignItems(ui.Center).Gap(8).Background(ui.Hex(palette(c).Surface))
}

func row(c *ui.Context, title string, control func()) {
	settingRow(c.Key(title)).Children(func() {
		ui.Text(c, title).Grow(1).MinWidth(0).FontSize(14)
		control()
	})
}

func (w *Window) toggle(c *ui.Context, key, title string) {
	row(c, title, func() {
		w.switchValue(c, key, title, w.values[key] == "true", func(value bool) { w.save(key, strconv.FormatBool(value)) })
	})
}

type option struct{ value, label string }

func (w *Window) choice(c *ui.Context, key, title string, options ...option) {
	row(c, title, func() {
		labels := make([]string, len(options))
		selected := w.values[key]
		for i, o := range options {
			labels[i] = o.label
			if o.value == w.values[key] {
				selected = o.label
			}
		}
		draft := w.selections[key]
		if draft == nil {
			draft = new(string)
			*draft = selected
			w.selections[key] = draft
		}
		if !ui.Select(c, draft, labels).Label(title).Changed() {
			return
		}
		selected = *draft
		delete(w.selections, key)
		for _, o := range options {
			if o.label != selected {
				continue
			}
			if (key == "history.limit" || key == "history.days") && isTighterLimit(w.values[key], o.value) {
				w.ask("应用新的保留策略？", "超出新上限的历史将被清理。收藏的记录会保留。", func() { w.save(key, o.value); w.loadPage() })
			} else {
				w.save(key, o.value)
			}
			break
		}
	})
}

func (w *Window) switchValue(c *ui.Context, key, title string, actual bool, save func(bool)) {
	value := w.checks[key]
	if value == nil {
		value = new(bool)
		*value = actual
		w.checks[key] = value
	}
	if ui.Switch(c, value).Label(title).Changed() {
		save(*value)
		delete(w.checks, key)
	}
}

func isTighterLimit(old, next string) bool {
	a, _ := strconv.Atoi(old)
	b, _ := strconv.Atoi(next)
	return b > 0 && (a == 0 || b < a)
}

func displayBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

const aboutIconSize = 52
const repositoryURL = "https://github.com/D-xuanmo/Clipory"

func (w *Window) about(c *ui.Context) {
	ink := ui.Hex("#1653F9")
	if c.Theme().Dark {
		ink = ui.Hex("#FFFFFF")
	}
	settingRow(c).Padding(16, 14).Gap(10).Role(ui.RoleHeading).Level(2).Label("clipory").Children(func() {
		if icon, err := aboutIcon(); err == nil {
			ui.Image(c, icon).Size(aboutIconSize, aboutIconSize).AccessHidden(true)
		} else {
			ui.Text(c, "应用图标加载失败").Description(err.Error())
		}
		ui.Icon(c, wordmark).Width(design.WordmarkWidth).TextColor(ink).AccessHidden(true)
	})
	row(c, "版本", func() {
		ui.Text(c, mygo.App.Version()).FontSize(14)
		if ui.Button(c, CheckForUpdatesLabel).Clicked() {
			updater.CheckForUpdates()
		}
	})
	row(c, "许可证", func() { ui.Text(c, "MIT License").FontSize(14) })
	row(c, "Git 仓库", func() {
		if ui.Link(c, repositoryURL, "").FontSize(14).Clicked() {
			w.message = ""
			c.OpenURLThen(repositoryURL, func(err error) {
				if err != nil {
					w.fail(fmt.Errorf("无法打开仓库地址：%w", err))
				}
			})
		}
	})
	settingRow(c).Children(func() {
		if ui.Button(c, "查看使用引导").Clicked() {
			w.ShowOnboarding()
		}
	})
}

var wordmark = ui.MustParseSVG(assets.Wordmark)
var aboutIcon = sync.OnceValues(func() (*ui.Bitmap, error) {
	return ui.DecodeBitmapScaled(assets.AppIcon, design.BitmapOversample*aboutIconSize)
})

func (w *Window) refreshPermissions() {
	w.pasteAccess = pastekey.CheckAccess()
	w.clipboardStatus, w.clipboardBlocked = clipboardPermission()
}

func palette(c *ui.Context) design.Palette {
	if c.Theme().Dark {
		return design.Dark
	}
	return design.Light
}

func (w *Window) guideView(c *ui.Context) {
	pal := palette(c)
	access := "辅助功能已授权。选中记录后按回车即可粘贴。"
	switch {
	case runtime.GOOS == "darwin" && errors.Is(w.pasteAccess, pastekey.ErrAccessibility):
		access = "在系统设置中为 Clipory 开启辅助功能。授权前仍可打开面板和手动粘贴。"
	case w.pasteAccess != nil:
		access = w.pasteAccess.Error()
	case runtime.GOOS == "windows":
		access = "可以向相同权限级别的前台应用粘贴。"
	}
	ui.Column(c).Fill().Background(ui.Hex(pal.Surface)).Children(func() {
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(20).Gap(12).Children(func() {
				ui.Text(c, "开始使用 Clipory").FontSize(23)
				ui.Text(c, "点击菜单栏或托盘里的「打开 Clipory」，或按 "+w.values["hotkey.toggle"]+" 唤出面板。").FillWidth()
				for _, item := range []struct{ title, detail string }{
					{"剪贴板读取", w.clipboardStatus + " 复制的内容保存在本机，带有系统密码标记的内容会自动跳过。"},
					{"粘贴回前台应用", access},
				} {
					ui.Column(c.Key(item.title)).FillWidth().Padding(12).Gap(4).Radius(9).Background(ui.Hex(pal.Surface2)).Border(1, ui.Hex(pal.Border)).Children(func() {
						ui.Text(c, item.title).FontSize(15)
						ui.Text(c, item.detail).FontSize(13).FillWidth().TextColor(ui.Hex(pal.Text2))
					})
				}
				if w.message != "" {
					ui.Text(c, w.message).FillWidth().TextColor(ui.Hex(pal.Danger))
				}
			})
		})
		ui.Row(c).FillWidth().Background(ui.Hex(pal.Surface2)).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex(pal.Border)).Padding(9, 16).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "稍后").Clicked() {
				w.Dismiss()
			}
			ui.Box(c).Grow(1)
			if runtime.GOOS == "darwin" && (w.pasteAccess != nil || w.clipboardBlocked) {
				if ui.Button(c, "打开系统设置").Clicked() {
					var err error
					if w.pasteAccess != nil {
						err = design.OpenAccessibilitySettings()
					} else {
						err = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension")
					}
					if err != nil {
						w.fail(err)
					}
				}
			} else if ui.Button(c, "完成").Clicked() {
				w.Dismiss()
			}
		})
	})
}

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
	"time"

	"github.com/D-xuanmo/Clipory/assets"
	"github.com/D-xuanmo/Clipory/internal/i18n"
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

// UpdateHooks connects the settings window to the app updater without requiring
// the plugin to be active in headless unit tests.
type UpdateHooks struct {
	AvailableVersion   func() string
	LastCheck          func() time.Time
	Check              func()
	AutomaticChecks    func() bool
	SetAutomaticChecks func(bool)
}

type Window struct {
	db       *store.Store
	onChange func() error
	native   *mygo.Window
	Updates  UpdateHooks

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

// Invalidate redraws the settings window when external state (such as update
// availability) changes.
func (w *Window) Invalidate() {
	if w.native != nil {
		w.native.Update(func() {
			if w.native.IsVisible() {
				w.native.Invalidate()
			}
		})
	}
}

func (w *Window) availableUpdate() string {
	if w.Updates.AvailableVersion != nil {
		return strings.TrimSpace(w.Updates.AvailableVersion())
	}
	return ""
}

func (w *Window) lastUpdateCheck() time.Time {
	if w.Updates.LastCheck != nil {
		return w.Updates.LastCheck()
	}
	return time.Time{}
}

func (w *Window) checkForUpdates() {
	if w.Updates.Check != nil {
		w.Updates.Check()
		return
	}
	updater.CheckForUpdates()
}

func (w *Window) windowTitle(guide bool) string {
	if guide {
		return i18n.T("欢迎使用 Clipory", "Welcome to Clipory")
	}
	return i18n.T("Clipory · 设置", "Clipory · Settings")
}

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
		w.native = mygo.NewWindow(mygo.WindowOptions{Title: w.windowTitle(false), Width: 760, Height: 580, MinWidth: 640, MinHeight: 460, Hidden: true, Content: ui.View(w.view)})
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
		w.native.OnBlur(func() {
			if w.recording {
				w.recording = false
				w.native.Invalidate()
			}
		})
	}
	w.reload()
	if guide {
		w.native.SetTitle(w.windowTitle(true))
		if resize {
			w.native.SetMinimumSize(420, 320)
			w.native.SetSize(520, 390)
			w.native.Center()
		}
		w.refreshPermissions()
	} else {
		w.native.SetTitle(w.windowTitle(false))
		if resize {
			w.native.SetMinimumSize(640, 460)
			w.native.SetSize(760, 580)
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
	i18n.Set(values["appearance.language"])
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
	if key == "appearance.language" {
		i18n.Set(value)
		if w.native != nil {
			w.native.SetTitle(w.windowTitle(w.guide))
		}
	}
	if err := w.onChange(); err != nil {
		// Registration/appearance can fail at runtime (for example a reserved
		// shortcut). Keep the stored preference and live panel in agreement.
		if key == "hotkey.toggle" || strings.HasPrefix(key, "appearance.") || strings.HasPrefix(key, "general.") {
			restore := w.db.SetSetting(ctx, key, old)
			if restore == nil {
				w.values[key] = old
				if key == "appearance.language" {
					i18n.Set(old)
					if w.native != nil {
						w.native.SetTitle(w.windowTitle(w.guide))
					}
				}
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
	pal := applyTheme(c)
	if w.guide {
		w.guideView(c, pal)
		return
	}
	ui.Row(c).Fill().Background(pal.canvas).Children(func() {
		w.sidebar(c, pal)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			page := pages[w.page]
			// Tarsier-style top header bar with hairline divider.
			ui.Row(c).FillWidth().Height(44).Padding(0, 24).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(pal.hairline).Children(func() {
				ui.Text(c, pageTitle(w.page)).Role(ui.RoleHeading).Level(1).FontSize(14).FontWeight(600).TextColor(pal.text)
			})
			ui.Scroll(c.Key(page.key)).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Padding(16, 22).Gap(14).Disabled(w.busy != "").Children(func() {
					if !w.loaded {
						if actionButton(c, pal, "retry", i18n.T("重试", "Retry"), btnPrimary).Clicked() {
							w.reload()
						}
						return
					}
					switch w.page {
					case generalPage:
						w.general(c, pal)
					case tabsPage:
						w.tabManagement(c, pal)
					case historyPage:
						w.history(c, pal)
					case privacyPage:
						w.privacy(c, pal)
					case aboutPage:
						w.about(c, pal)
					}
				})
			})
			ui.Row(c).FillWidth().Height(footerHeight).Shrink(0).Padding(0, 24).Gap(12).AlignItems(ui.Center).
				BorderWidth(1, 0, 0, 0).BorderColor(pal.hairline).Children(func() {
				switch {
				case w.busy != "":
					ui.Text(c, w.busy).Grow(1).MinWidth(0).FontSize(12.5).TextColor(pal.text2)
				case w.message != "":
					ui.Text(c, w.message).Grow(1).MinWidth(0).FontSize(12.5).TextColor(pal.danger)
				default:
					ui.Box(c).Grow(1)
				}
				if actionButton(c, pal, "done", i18n.T("完成", "Done"), btnSecondary).Disabled(w.busy != "").Clicked() {
					w.Dismiss()
				}
			})
		})
	})
	if w.confirm != nil {
		answer := ui.AlertDialogWith(c, &w.confirmOpen, w.confirmTitle, w.confirmBody, ui.AlertButton{Label: i18n.T("取消", "Cancel")}, ui.AlertButton{Label: i18n.T("确认", "Confirm"), Destructive: true})
		if answer != -1 || !w.confirmOpen {
			action := w.confirm
			w.confirm = nil
			if answer == 1 {
				action()
			}
		}
	} else if !w.recording && c.Shortcut(0, ui.KeyEscape) {
		w.Dismiss()
	}
}

func (w *Window) toggle(c *ui.Context, pal prefsPalette, key, title, subtitle string) {
	settingRow(c, pal, title, subtitle, func() {
		w.switchValue(c, key, title, w.values[key] == "true", func(value bool) { w.save(key, strconv.FormatBool(value)) })
	})
}

type option struct{ value, label string }

func (w *Window) segmented(c *ui.Context, pal prefsPalette, key, title, subtitle string, options ...option) {
	settingRow(c, pal, title, subtitle, func() {
		segmentedControl(c, pal, key, w.values[key], options, func(value string) {
			if (key == "history.limit" || key == "history.days") && isTighterLimit(w.values[key], value) {
				w.ask(
					i18n.T("应用新的保留策略？", "Apply new retention policy?"),
					i18n.T("超出新上限的历史将被清理。收藏的记录会保留。", "Older history beyond the new limit will be removed. Favorites will be kept."),
					func() { w.save(key, value); w.loadPage() },
				)
			} else {
				w.save(key, value)
			}
		})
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

const aboutIconSize = 48
const repositoryURL = "https://github.com/D-xuanmo/Clipory"
const releasesURL = "https://github.com/D-xuanmo/Clipory/releases"

func (w *Window) about(c *ui.Context, pal prefsPalette) {
	ink := ui.Hex("#1653F9")
	if pal.dark {
		ink = ui.Hex("#FFFFFF")
	}
	card := ui.Column(c.Key("aboutCard")).FillWidth().Padding(16).Gap(0).Radius(12).
		Background(pal.card).Border(1, pal.hairline).Shadow(0, 1.5, 4, 0, pal.cardShadow)
	card.Children(func() {
		// Brand hero row.
		ui.Row(c).FillWidth().Padding(4, 0, 14, 0).Gap(12).AlignItems(ui.Center).Role(ui.RoleHeading).Level(2).Label("clipory").Children(func() {
			if icon, err := aboutIcon(); err == nil {
				ui.Image(c, icon).Size(aboutIconSize, aboutIconSize).Radius(11).Clip().Shrink(0).AccessHidden(true)
			} else {
				ui.Text(c, i18n.T("应用图标加载失败", "Failed to load app icon")).Description(err.Error())
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Icon(c, wordmark).Width(design.WordmarkWidth).TextColor(ink).AccessHidden(true)
				ui.Text(c, i18n.T("本地优先、轻量加密的剪贴板历史管理工具", "Local-first, encrypted clipboard history manager")).FontSize(11.5).TextColor(pal.text2)
			})
		})
		rowDivider(c, pal)

		// Tarsier-style software update block.
		avail := w.availableUpdate()
		lastCheck := w.lastUpdateCheck()
		curVer := formatVersion(mygo.App.Version())
		ui.Column(c.Key("updateBlock")).FillWidth().Padding(10, 0).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						ui.Text(c, i18n.T("软件更新", "Software Update")).FontSize(13).FontWeight(500).TextColor(pal.text)
						if avail != "" {
							ui.Row(c).Padding(2, 8).Radius(999).Gap(5).AlignItems(ui.Center).Background(pal.updateFill).Shrink(0).Children(func() {
								ui.Box(c).Size(6, 6).Radius(999).Background(pal.update).Shrink(0)
								ui.Text(c, i18n.Tf("发现新版本 %s", "New %s", formatVersion(avail))).SingleLine().FontSize(11).FontWeight(600).TextColor(pal.updateText)
							})
						} else if !lastCheck.IsZero() {
							pillBadge(c, i18n.T("已是最新", "Up to Date"), pal.successFill, pal.success)
						}
					})
					var statusLine string
					switch {
					case avail != "" && !lastCheck.IsZero():
						statusLine = i18n.Tf("当前 %s → 最新 %s · 检测于 %s", "Current %s → Latest %s · Checked %s", curVer, formatVersion(avail), lastCheck.Local().Format("15:04"))
					case avail != "":
						statusLine = i18n.Tf("当前 %s → 最新 %s", "Current %s → Latest %s", curVer, formatVersion(avail))
					case !lastCheck.IsZero():
						statusLine = i18n.Tf("当前 %s · 上次检测 %s", "Current %s · Last checked %s", curVer, lastCheck.Local().Format("2006-01-02 15:04"))
					default:
						statusLine = i18n.Tf("当前版本 %s", "Current version %s", curVer)
					}
					ui.Text(c, statusLine).FontSize(11.5).TextColor(pal.text2)
				})
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if avail != "" {
						if actionButtonWithIcon(c, pal, "updateNow", i18n.T("立即更新", "Update Now"), downloadUpdateIcon, btnPrimary).Clicked() {
							w.checkForUpdates()
						}
					} else {
						if actionButtonWithIcon(c, pal, "checkUpdates", i18n.T(CheckForUpdatesLabel, "Check for Updates"), refreshUpdateIcon, btnSecondary).Clicked() {
							w.checkForUpdates()
						}
					}
				})
			})
			if avail != "" {
				ui.Row(c).FillWidth().Padding(9, 12).Radius(8).Background(pal.subtle).Border(1, pal.updateBorder).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, i18n.Tf("Clipory %s 已发布，点击「立即更新」下载并安装", "Clipory %s is available — click \"Update Now\" to download and install", formatVersion(avail))).FontSize(11.5).TextColor(pal.text).Grow(1).MinWidth(0)
					if ui.Link(c, i18n.T("发布说明 →", "Release Notes →"), "").FontSize(11.5).TextColor(pal.accent).Shrink(0).Clicked() {
						w.message = ""
						c.OpenURLThen(releasesURL, func(err error) {
							if err != nil {
								w.fail(fmt.Errorf(i18n.T("无法打开发布说明：%w", "Unable to open release notes: %w"), err))
							}
						})
					}
				})
			}
		})
		if w.Updates.AutomaticChecks != nil && w.Updates.SetAutomaticChecks != nil {
			rowDivider(c, pal)
			settingRow(c, pal, i18n.T("自动检查更新", "Check for Updates Automatically"), "", func() {
				w.switchValue(c, "autoUpdate", i18n.T("自动检查更新", "Check for Updates Automatically"), w.Updates.AutomaticChecks(), func(enabled bool) {
					w.Updates.SetAutomaticChecks(enabled)
				})
			})
		}
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("许可证", "License"), "", func() {
			pillBadge(c, "MIT License", pal.subtle, pal.text2)
		})
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("Git 仓库", "Git Repository"), "", func() {
			if ui.Link(c, repositoryURL, "").FontSize(12).TextColor(pal.accent).Clicked() {
				w.message = ""
				c.OpenURLThen(repositoryURL, func(err error) {
					if err != nil {
						w.fail(fmt.Errorf(i18n.T("无法打开仓库地址：%w", "Unable to open repository URL: %w"), err))
					}
				})
			}
		})
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("使用引导", "Onboarding Guide"), "", func() {
			if actionButton(c, pal, "onboarding", i18n.T("查看使用引导", "Show Guide"), btnSecondary).Clicked() {
				w.ShowOnboarding()
			}
		})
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

func (w *Window) guideView(c *ui.Context, pal prefsPalette) {
	access := i18n.T("辅助功能已授权。选中记录后按回车即可粘贴。", "Accessibility permission granted. Press Enter on any item to paste.")
	switch {
	case runtime.GOOS == "darwin" && errors.Is(w.pasteAccess, pastekey.ErrAccessibility):
		access = i18n.T("在系统设置中为 Clipory 开启辅助功能。授权前仍可打开面板和手动粘贴。", "Enable Accessibility for Clipory in System Settings. You can still open the panel and paste manually before granting it.")
	case w.pasteAccess != nil:
		access = w.pasteAccess.Error()
	case runtime.GOOS == "windows":
		access = i18n.T("可以向相同权限级别的前台应用粘贴。", "Can paste into foreground apps running at the same privilege level.")
	}
	ui.Column(c).Fill().Background(pal.canvas).Children(func() {
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(22, 24).Gap(14).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					if icon, err := aboutIcon(); err == nil {
						ui.Image(c, icon).Size(40, 40).Radius(9).Clip().Shrink(0).AccessHidden(true)
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, i18n.T("开始使用 Clipory", "Get Started with Clipory")).FontSize(18).FontWeight(700).TextColor(pal.text)
						ui.Text(c, i18n.Tf(
							"点击菜单栏或托盘里的「打开 Clipory」，或按 %s 唤出面板。",
							"Click \"Open Clipory\" in the menu bar or press %s to show the panel.",
							w.values["hotkey.toggle"],
						)).FontSize(12).FillWidth().TextColor(pal.text2)
					})
				})
				for _, item := range []struct{ key, title, detail string }{
					{
						"clipboard",
						i18n.T("剪贴板读取", "Clipboard Access"),
						w.clipboardStatus + i18n.T(" 复制的内容保存在本机，带有系统密码标记的内容会自动跳过。", " Copied items stay on this device, and password-marked items are skipped automatically."),
					},
					{
						"paste",
						i18n.T("粘贴回前台应用", "Paste to Frontmost App"),
						access,
					},
				} {
					ui.Column(c.Key(item.key)).FillWidth().Padding(14).Gap(4).Radius(12).Background(pal.card).Border(1, pal.hairline).Shadow(0, 1.5, 4, 0, pal.cardShadow).Children(func() {
						ui.Text(c, item.title).FontSize(13.5).FontWeight(600).TextColor(pal.text)
						ui.Text(c, item.detail).FontSize(12).FillWidth().TextColor(pal.text2)
					})
				}
				if w.message != "" {
					ui.Text(c, w.message).FillWidth().FontSize(12).TextColor(pal.danger)
				}
			})
		})
		ui.Row(c).FillWidth().Height(50).Background(pal.sidebar).BorderWidth(1, 0, 0, 0).BorderColor(pal.hairline).Padding(0, 20).AlignItems(ui.Center).Children(func() {
			if actionButton(c, pal, "later", i18n.T("稍后", "Later"), btnSecondary).Clicked() {
				w.Dismiss()
			}
			ui.Box(c).Grow(1)
			if runtime.GOOS == "darwin" && (w.pasteAccess != nil || w.clipboardBlocked) {
				if actionButton(c, pal, "openSystemSettings", i18n.T("打开系统设置", "Open System Settings"), btnPrimary).Clicked() {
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
			} else if actionButton(c, pal, "guideDone", i18n.T("完成", "Done"), btnPrimary).Clicked() {
				w.Dismiss()
			}
		})
	})
}

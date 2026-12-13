package preferences

import (
	"strconv"
	"strings"

	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (w *Window) general(c *ui.Context, pal prefsPalette) {
	sectionCard(c, pal, "behaviorSection", i18n.T("快捷键与行为", "Shortcuts & Behavior"), "", pages[generalPage].icon, pal.blue, func() {
		settingRow(c, pal, i18n.T("全局热键", "Global Hotkey"), "", func() {
			button := ui.ButtonBase(c.Key("recordShortcut")).Label(i18n.T("录制全局热键", "Record Global Hotkey")).Height(28).Padding(0, 12).Radius(7).Center()
			if button.Clicked() {
				w.recording = !w.recording
				w.message = ""
				if w.recording {
					button.Focus()
				}
			} else if w.recording && !button.Focused() {
				// Clicking elsewhere leaves recording mode instead of stranding
				// the prompt without keyboard focus.
				w.recording = false
			}
			label := w.values["hotkey.toggle"]
			bg, border, fg := pal.subtle, pal.hairline, pal.text
			if w.recording {
				label = i18n.T("按下组合键 · Esc 取消", "Press shortcut · Esc to cancel")
				bg, border, fg = pal.accentPillFill, pal.accentPillLine, pal.accent
				button.HandleInput(func(e ui.InputEvent) bool {
					if e.Kind != ui.InputKeyDown || e.Repeat {
						return false
					}
					if e.Key == ui.KeyEscape {
						w.recording = false
						return true
					}
					value := accelerator(e)
					if value != "" {
						w.recording = false
						w.save("hotkey.toggle", value)
					} else if e.Key != ui.KeyUnknown {
						w.message = i18n.T("请同时按下修饰键与字母、数字或功能键。", "Press a modifier together with a letter, number, or function key.")
					}
					return true
				})
			} else if button.Hovered() || button.FocusVisible() {
				bg = pal.hover
			}
			button.Background(bg).Border(1, border).Children(func() {
				ui.Text(c, label).SingleLine().FontSize(12).FontWeight(600).TextColor(fg)
			})
		})
		rowDivider(c, pal)
		w.segmented(c, pal, "general.enter_action", i18n.T("回车行为", "Enter Action"), "",
			option{"paste", i18n.T("粘贴到前台应用", "Paste to App")}, option{"copy", i18n.T("仅复制", "Copy Only")})
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("登录时启动", "Launch at Login"), "", func() {
			w.switchValue(c, "login", i18n.T("登录时启动", "Launch at Login"), w.atLogin, func(enabled bool) {
				err := mygo.App.SetOpenAtLogin(enabled)
				w.atLogin = mygo.App.OpenAtLogin()
				if err != nil {
					w.fail(err)
				} else if w.atLogin != enabled {
					w.message = i18n.T("请在系统登录项设置中确认 Clipory 的状态。", "Please confirm Clipory's status in your system Login Items settings.")
				} else {
					w.message = ""
				}
			})
		})
	})

	sectionCard(c, pal, "appearanceSection", i18n.T("外观与显示", "Appearance & Display"), "", appearanceSectionIcon, pal.purple, func() {
		w.segmented(c, pal, "appearance.language", i18n.T("界面语言", "Language"), "",
			option{"auto", i18n.T("跟随系统", "System")}, option{"zh", "简体中文"}, option{"en", "English"})
		rowDivider(c, pal)
		w.segmented(c, pal, "appearance.theme", i18n.T("主题", "Theme"), "",
			option{"dark", i18n.T("深色", "Dark")}, option{"light", i18n.T("浅色", "Light")}, option{"auto", i18n.T("跟随系统", "System")})
		rowDivider(c, pal)
		w.segmented(c, pal, "appearance.layout", i18n.T("面板布局", "Panel Layout"), "",
			option{"card", i18n.T("卡片", "Cards")}, option{"list", i18n.T("列表", "List")})
		rowDivider(c, pal)
		w.segmented(c, pal, "general.position", i18n.T("面板位置", "Panel Position"), "",
			option{"bottom", i18n.T("屏幕底部", "Bottom")}, option{"center", i18n.T("屏幕居中", "Center")}, option{"cursor", i18n.T("跟随光标", "Cursor")})
		rowDivider(c, pal)
		w.toggle(c, pal, "appearance.show_source", i18n.T("显示来源应用", "Show Source App"), "")
		rowDivider(c, pal)
		w.toggle(c, pal, "appearance.vibrancy", i18n.T("毛玻璃背景", "Translucent Background"), "")
	})
}

func accelerator(e ui.InputEvent) string {
	key := e.PhysicalKey
	if key == ui.KeyUnknown {
		key = e.Key
	}
	var name string
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		name = string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		name = string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		name = "F" + strconv.Itoa(int(key-ui.KeyF1)+1)
	default:
		name = map[ui.Key]string{ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete", ui.KeyLeft: "Left", ui.KeyRight: "Right", ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyBackquote: "`", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\"}[key]
	}
	if name == "" || e.Mods == 0 && !(key >= ui.KeyF1 && key <= ui.KeyF12) {
		return ""
	}
	var parts []string
	for _, m := range []struct {
		flag ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Super, "Super"}, {ui.Shift, "Shift"}} {
		if e.Mods&m.flag != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, name), "+")
}

func (w *Window) history(c *ui.Context, pal prefsPalette) {
	sectionCard(c, pal, "retentionSection", i18n.T("保留策略", "Retention Policy"), "", pages[historyPage].icon, pal.cyan, func() {
		w.segmented(c, pal, "history.limit", i18n.T("历史上限", "History Limit"), "",
			option{"1000", i18n.T("1,000 条", "1,000")}, option{"10000", i18n.T("10,000 条", "10,000")}, option{"0", i18n.T("无限", "Unlimited")})
		rowDivider(c, pal)
		w.segmented(c, pal, "history.days", i18n.T("保留时长", "Retention Period"), "",
			option{"7", i18n.T("7 天", "7 Days")}, option{"30", i18n.T("30 天", "30 Days")}, option{"0", i18n.T("永久", "Forever")})
		rowDivider(c, pal)
		w.toggle(c, pal, "history.attachments", i18n.T("保存图片与文件路径", "Save Images & File Paths"), "")
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("单条大小上限", "Max Item Size"), "", func() {
			field := ui.TextInput(c, &w.sizeMB).Width(56).Label(i18n.T("单条大小上限（MiB）", "Max Item Size (MiB)"))
			ui.Text(c, "MiB").FontSize(12).TextColor(pal.text2)
			if actionButton(c, pal, "applySize", i18n.T("应用", "Apply"), btnSecondary).Clicked() || field.Submitted() {
				n, err := strconv.Atoi(strings.TrimSpace(w.sizeMB))
				if err != nil || n < 1 || n > 256 {
					w.message = i18n.T("请输入 1 到 256 之间的整数。", "Enter a whole number between 1 and 256.")
					return
				}
				w.save("ignore.max_bytes", strconv.Itoa(n<<20))
			}
		})
	})

	sectionCard(c, pal, "storageSection", i18n.T("本地存储", "Local Storage"), "", storageSectionIcon, pal.amber, func() {
		details := i18n.Tf("数据库 %s · 附件 %s", "Database %s · Attachments %s", displayBytes(w.usage.DatabaseBytes), displayBytes(w.usage.AttachmentBytes))
		settingRow(c, pal, i18n.T("当前占用", "Disk Usage"), details, func() {
			pillBadge(c, displayBytes(w.usage.DatabaseBytes+w.usage.AttachmentBytes), pal.subtle, pal.text2).Tooltip(details).Description(details)
			if actionButton(c, pal, "cleanStorage", i18n.T("清理…", "Clean Up…"), btnSecondary).Clicked() {
				w.ask(
					i18n.T("清理存储空间？", "Clean up storage?"),
					i18n.T("按当前保留策略清理历史，并回收无引用附件。收藏的记录会保留。", "Prune history using the current retention policy and reclaim unused attachments. Favorites will be kept."),
					func() {
						w.work(i18n.T("正在清理…", "Cleaning up…"), func() error { return w.db.Clean(ctx) })
					},
				)
			}
		})
	})
}

func (w *Window) privacy(c *ui.Context, pal prefsPalette) {
	sectionCard(c, pal, "privacySection", i18n.T("安全与隐私", "Security & Privacy"), "", pages[privacyPage].icon, pal.green, func() {
		settingRow(c, pal, i18n.T("忽略系统标记的敏感内容", "Ignore Sensitive Clipboard Data"), "", func() {
			pillBadge(c, i18n.T("始终开启", "Always On"), pal.successFill, pal.success)
		})
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("本地库加密", "Local Database Encryption"), "", func() {
			w.switchValue(c, "encrypted", i18n.T("本地库加密", "Local Database Encryption"), w.encrypted, func(enable bool) {
				title := i18n.T("加密本地数据库？", "Encrypt local database?")
				body := i18n.T("历史数据库和搜索索引将使用系统密钥加密。图片和缩略图仍以明文保存。转换期间请保持应用运行。", "The history database and search index will be encrypted using your system keychain. Images and thumbnails remain unencrypted. Keep Clipory open while converting.")
				if !enable {
					title = i18n.T("关闭本地库加密？", "Disable database encryption?")
					body = i18n.T("历史数据库将转换为明文。转换期间请保持应用运行。", "The history database will be converted to plaintext. Keep Clipory open while converting.")
				}
				w.ask(title, body, func() {
					w.work(i18n.T("正在转换数据库…", "Converting database…"), func() error { return w.db.SetEncrypted(ctx, enable) })
				})
			})
		})
		rowDivider(c, pal)
		w.toggle(c, pal, "privacy.paused", i18n.T("暂停记录", "Pause Recording"), "")
		rowDivider(c, pal)
		settingRow(c, pal, i18n.T("清空全部历史", "Clear All History"), "", func() {
			if actionButton(c, pal, "clearHistory", i18n.T("清空…", "Clear…"), btnDestructive).Clicked() {
				w.ask(
					i18n.T("永久清空全部历史？", "Permanently clear all history?"),
					i18n.T("所有记录、收藏和历史图片都将删除，无法恢复。自定义分区会保留。", "All history items, favorites, and cached images will be permanently deleted. Custom tabs will remain."),
					func() {
						w.work(i18n.T("正在清空历史…", "Clearing history…"), func() error { return w.db.ClearHistory(ctx) })
					},
				)
			}
		})
	})

	sectionCard(c, pal, "appFilters", i18n.T("应用过滤", "App Filters"), i18n.T("添加后，跳过所选应用和无法识别来源的复制内容。", "Skip copies from selected apps and copies with an unidentified source."), filterSectionIcon, pal.purple, func() {
		w.ignoredApplications(c, pal)
	}).Role(ui.RoleGroup).Label(i18n.T("应用过滤", "App Filters"))
}

func (w *Window) tabManagement(c *ui.Context, pal prefsPalette) {
	if w.editingTab == 0 {
		sectionCard(c, pal, "newTabSection", i18n.T("新建分区", "New Tab"), "", addTabSectionIcon, pal.amber, func() {
			settingRow(c, pal, i18n.T("分区名称", "Tab Name"), "", func() {
				field := ui.TextInput(c.Key("newTab"), &w.tabName).Width(160).Label(i18n.T("新分区名称", "New Tab Name")).Placeholder(i18n.T("分区名称", "Tab name"))
				if actionButton(c, pal, "addTab", i18n.T("添加", "Add"), btnPrimary).Clicked() || field.Submitted() {
					_, err := w.db.CreateTab(ctx, w.tabName)
					w.finishTab(err)
				}
			})
		})
	}

	sectionCard(c, pal, "existingTabsSection", i18n.T("已有分区", "Existing Tabs"), "", pages[tabsPage].icon, pal.blue, func() {
		for i, tab := range w.tabs {
			if i > 0 {
				rowDivider(c, pal)
			}
			displayName := i18n.TabName(tab.ID, tab.Name)
			ui.Row(c.Key(tab.ID)).FillWidth().MinHeight(44).Padding(8, 0).AlignItems(ui.Center).Gap(10).Children(func() {
				if w.editingTab == tab.ID {
					field := ui.TextInput(c, &w.tabName).Grow(1).Label(i18n.T("分区新名称", "Rename Tab"))
					if actionButton(c, pal, "saveTab", i18n.T("保存", "Save"), btnPrimary).Clicked() || field.Submitted() {
						w.finishTab(w.db.RenameTab(ctx, tab.ID, w.tabName))
					}
					if actionButton(c, pal, "cancelTab", i18n.T("取消", "Cancel"), btnSecondary).Clicked() {
						w.editingTab, w.tabName = 0, ""
					}
					return
				}
				ui.Text(c, displayName).FontSize(13).FontWeight(500).TextColor(pal.text).Grow(1).MinWidth(0)
				pillBadge(c, i18n.Tf("%d 条", "%d items", tab.Count), pal.subtle, pal.text2)
				if tab.ID <= 2 {
					return
				}
				if actionButton(c, pal, "renameTab", i18n.T("重命名", "Rename"), btnSecondary).Clicked() {
					w.editingTab, w.tabName = tab.ID, tab.Name
				}
				if actionButton(c, pal, "deleteTab", i18n.T("删除", "Delete"), btnDestructive).Clicked() {
					w.ask(
						i18n.Tf("删除「%s」？", "Delete \"%s\"?", tab.Name),
						i18n.T("仅移除分区，历史记录仍然保留。", "Only the tab will be removed. Your clipboard history will be kept."),
						func() { w.finishTab(w.db.DeleteTab(ctx, tab.ID)) },
					)
				}
			})
		}
	})
}

func (w *Window) finishTab(err error) {
	if err != nil {
		w.fail(err)
		return
	}
	w.editingTab, w.tabName, w.message = 0, "", ""
	w.loadPage()
	if err = w.onChange(); err != nil {
		w.fail(err)
	}
}

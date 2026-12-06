package preferences

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (w *Window) general(c *ui.Context) {
	row(c, "登录时启动", func() {
		w.switchValue(c, "login", "登录时启动", w.atLogin, func(enabled bool) {
			err := mygo.App.SetOpenAtLogin(enabled)
			w.atLogin = mygo.App.OpenAtLogin()
			if err != nil {
				w.fail(err)
			} else if w.atLogin != enabled {
				w.message = "请在系统登录项设置中确认 Clipory 的状态。"
			} else {
				w.message = ""
			}
		})
	})
	row(c, "全局热键", func() {
		label := w.values["hotkey.toggle"]
		if w.recording {
			label = "按下组合键 · Esc 取消"
		}
		button := ui.Button(c.Key("recordShortcut"), label).Label("录制全局热键")
		if button.Clicked() {
			w.recording = true
			w.message = ""
		}
		if w.recording {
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
					w.message = "请同时按下修饰键与字母、数字或功能键。"
				}
				return true
			})
		}
	})
	w.choice(c, "general.enter_action", "回车行为", option{"paste", "粘贴到前台应用"}, option{"copy", "仅复制"})
	w.choice(c, "general.position", "面板位置", option{"bottom", "屏幕底部 · 全宽"}, option{"center", "屏幕居中"}, option{"cursor", "跟随光标"})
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

func (w *Window) history(c *ui.Context) {
	w.choice(c, "history.limit", "历史上限", option{"1000", "1,000 条"}, option{"10000", "10,000 条"}, option{"0", "无限"})
	w.choice(c, "history.days", "保留时长", option{"7", "7 天"}, option{"30", "30 天"}, option{"0", "永久"})
	w.toggle(c, "history.attachments", "保存图片与文件路径")
	row(c, "单条大小上限", func() {
		field := ui.TextInput(c, &w.sizeMB).Width(56).Label("单条大小上限（MiB）")
		ui.Text(c, "MiB").FontSize(14)
		if ui.Button(c, "应用").Clicked() || field.Submitted() {
			n, err := strconv.Atoi(strings.TrimSpace(w.sizeMB))
			if err != nil || n < 1 || n > 256 {
				w.message = "请输入 1 到 256 之间的整数。"
				return
			}
			w.save("ignore.max_bytes", strconv.Itoa(n<<20))
		}
	})
	row(c, "当前占用", func() {
		details := fmt.Sprintf("数据库 %s · 附件 %s", displayBytes(w.usage.DatabaseBytes), displayBytes(w.usage.AttachmentBytes))
		ui.Text(c, displayBytes(w.usage.DatabaseBytes+w.usage.AttachmentBytes)).FontSize(14).Tooltip(details).Description(details)
		if ui.Button(c, "清理…").Clicked() {
			w.ask("清理存储空间？", "按当前保留策略清理历史，并回收无引用附件。收藏的记录会保留。", func() {
				w.work("正在清理…", func() error { return w.db.Clean(ctx) })
			})
		}
	})
}

func (w *Window) privacy(c *ui.Context) {
	row(c, "忽略系统标记的敏感内容", func() { ui.Text(c, "始终开启").FontSize(14) })
	row(c, "忽略指定应用", func() {
		if ui.Button(c, "管理…").Clicked() {
			w.editingApps = !w.editingApps
			w.ignored = w.values["privacy.ignored_apps"]
		}
	})
	if w.editingApps {
		ui.Column(c).FillWidth().Padding(12, 14).Gap(8).Background(ui.Hex(palette(c).Surface)).Children(func() {
			const format = "每行一个应用名、Bundle ID 或完整路径"
			ui.TextArea(c, &w.ignored).Label("忽略应用名单").Placeholder(format).Description(format).FillWidth().Height(78)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "名单非空时也会忽略未知来源").FontSize(14).Grow(1).MinWidth(0)
				if ui.Button(c, "保存名单").Clicked() {
					w.save("privacy.ignored_apps", strings.TrimSpace(w.ignored))
					if w.message == "" {
						w.editingApps = false
					}
				}
			})
		})
	}
	row(c, "本地库加密", func() {
		w.switchValue(c, "encrypted", "本地库加密", w.encrypted, func(enable bool) {
			title, body := "加密本地数据库？", "历史数据库和搜索索引将使用系统密钥加密。图片和缩略图仍以明文保存。转换期间请保持应用运行。"
			if !enable {
				title, body = "关闭本地库加密？", "历史数据库将转换为明文。转换期间请保持应用运行。"
			}
			w.ask(title, body, func() { w.work("正在转换数据库…", func() error { return w.db.SetEncrypted(ctx, enable) }) })
		})
	})
	w.toggle(c, "privacy.paused", "暂停记录")
	row(c, "清空全部历史", func() {
		if ui.Button(c, "清空…").Clicked() {
			w.ask("永久清空全部历史？", "所有记录、收藏和历史图片都将删除，无法恢复。自定义分区会保留。", func() {
				w.work("正在清空历史…", func() error { return w.db.ClearHistory(ctx) })
			})
		}
	})
}

func (w *Window) appearance(c *ui.Context) {
	w.choice(c, "appearance.theme", "主题", option{"dark", "深色"}, option{"light", "浅色"}, option{"auto", "跟随系统"})
	w.choice(c, "appearance.card_width", "卡片尺寸", option{"196", "紧凑 · 196"}, option{"232", "标准 · 232"}, option{"280", "宽松 · 280"})
	heightOptions := []option{{"240", "矮 · 240"}, {"300", "标准 · 300"}, {"380", "高 · 380"}}
	h := w.values["appearance.panel_height"]
	if h != "240" && h != "300" && h != "380" {
		heightOptions = append(heightOptions, option{h, "自定义 · " + h})
	}
	w.choice(c, "appearance.panel_height", "面板高度", heightOptions...)
	w.toggle(c, "appearance.show_source", "显示来源应用")
	w.toggle(c, "appearance.vibrancy", "毛玻璃背景")
}

func (w *Window) tabManagement(c *ui.Context) {
	if w.editingTab == 0 {
		row(c, "新建分区", func() {
			field := ui.TextInput(c.Key("newTab"), &w.tabName).Width(116).Label("新分区名称").Placeholder("分区名称")
			if ui.Button(c, "添加").Clicked() || field.Submitted() {
				_, err := w.db.CreateTab(ctx, w.tabName)
				w.finishTab(err)
			}
		})
	}
	for _, tab := range w.tabs {
		settingRow(c.Key(tab.ID)).Children(func() {
			if w.editingTab == tab.ID {
				field := ui.TextInput(c, &w.tabName).Grow(1).Label("分区新名称")
				if ui.Button(c, "保存").Clicked() || field.Submitted() {
					w.finishTab(w.db.RenameTab(ctx, tab.ID, w.tabName))
				}
				if ui.Button(c, "取消").Clicked() {
					w.editingTab, w.tabName = 0, ""
				}
				return
			}
			ui.Text(c, tab.Name).FontSize(14).Grow(1).MinWidth(0)
			ui.Text(c, fmt.Sprintf("%d 条", tab.Count)).FontSize(14).TextColor(ui.Hex(palette(c).Text2))
			if tab.ID <= 2 {
				return
			}
			if ui.Button(c, "重命名").Clicked() {
				w.editingTab, w.tabName = tab.ID, tab.Name
			}
			if ui.Button(c, "删除").Clicked() {
				w.ask("删除「"+tab.Name+"」？", "仅移除分区，历史记录仍然保留。", func() { w.finishTab(w.db.DeleteTab(ctx, tab.ID)) })
			}
		})
	}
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

package preferences

import (
	"errors"
	"math"
	"path/filepath"
	"testing"

	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/settings"
	"github.com/D-xuanmo/Clipory/internal/store"
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo/ui"
)

func TestSidebarIconAtDisplayScale(t *testing.T) {
	const size = design.SidebarIconSize
	icon := pages[generalPage].icon
	renderIcon := func(side int) *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			c.Root().Background(ui.Transparent)
			ui.Icon(c, icon).Size(float32(side), float32(side))
		}, side, side)
	}
	tt := renderIcon(size)
	for _, scale := range []float32{1, 1.5, 2, 3, 1} {
		tt.SetScale(scale)
		frame := tt.Image()
		pixels := int(math.Round(size * float64(scale)))
		if frame.Bounds().Dx() != pixels || frame.Bounds().Dy() != pixels {
			t.Fatalf("scale %g: frame %v, want %dx%d", scale, frame.Bounds(), pixels, pixels)
		}
		// Render the reference at the target pixel size on a 1x surface. Both
		// frames then use the platform's coverage correction at their edges.
		reference := renderIcon(pixels).Image()
		hasEdge := false
		for y := range pixels {
			for x := range pixels {
				a := frame.RGBAAt(x, y).A
				if want := reference.RGBAAt(x, y).A; a != want {
					t.Fatalf("scale %g at (%d,%d): alpha %d, want %d", scale, x, y, a, want)
				}
				hasEdge = hasEdge || (a > 0 && a < 255)
			}
		}
		if !hasEdge {
			t.Fatalf("scale %g: icon has no antialiased edge pixels", scale)
		}
	}
}

func TestSettingsControls(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	i18n.Set(i18n.ModeZH)
	t.Cleanup(func() { i18n.Set(i18n.ModeZH) })
	w := New(db, func() error { return nil })
	w.values = settings.Defaults()
	w.checks = make(map[string]*bool)
	w.selections = make(map[string]*string)
	w.loaded = true
	tt := ui.NewTester(w.view, 780, 700)
	if tt.HasText("粘贴后自动关闭") {
		t.Fatal("general settings still offers the retired paste option")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	control := func(role ui.Role, name string) {
		t.Helper()
		item, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("control %q (role %v) missing", name, role)
		}
		b := item.Bounds
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	}
	want := func(key, expected string) {
		t.Helper()
		actual, err := db.Setting(ctx, key)
		if err != nil || actual != expected {
			t.Fatalf("%s=%q, want %q: %v", key, actual, expected, err)
		}
	}
	click("录制全局热键")
	if !w.recording || !tt.HasText("按下组合键 · Esc 取消") {
		t.Fatal("clicking shortcut button did not immediately enter recording state")
	}
	tt.Key(0, ui.KeyEscape)
	if w.recording || tt.HasText("按下组合键 · Esc 取消") {
		t.Fatal("Escape did not cancel shortcut recording")
	}
	click("录制全局热键")
	click("录制全局热键")
	if w.recording {
		t.Fatal("clicking shortcut button a second time did not cancel recording")
	}
	click("录制全局热键")
	tt.ClickAt(260, 20) // Click outside the button to cancel recording.
	if w.recording {
		t.Fatal("clicking outside did not cancel shortcut recording")
	}
	click("录制全局热键")
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyJ)
	want("hotkey.toggle", "Ctrl+Alt+J")
	lastY := float32(-1)
	for _, name := range []string{"通用", "Tab 管理", "历史", "隐私", "关于"} {
		button, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || button.Bounds.Y <= lastY {
			t.Fatalf("sidebar item %q missing or out of order", name)
		}
		lastY = button.Bounds.Y
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "外观"); ok {
		t.Fatal("appearance still has its own sidebar item")
	}
	if tt.HasText("卡片尺寸") || tt.HasText("面板高度") {
		t.Fatal("general settings still shows size controls")
	}
	click("列表")
	want("appearance.layout", "list")
	control(ui.RoleSwitch, "显示来源应用")
	want("appearance.show_source", "false")
	control(ui.RoleSwitch, "毛玻璃背景")
	want("appearance.vibrancy", "false")
	click("浅色")
	want("appearance.theme", "light")
	click("深色")
	want("appearance.theme", "dark")
	click("English")
	want("appearance.language", "en")
	if !tt.HasText("General") || !tt.HasText("Appearance & Display") {
		t.Fatalf("switching to English did not update settings UI: %v", tt.Texts())
	}
	click("简体中文")
	want("appearance.language", "zh")
	if !tt.HasText("通用") || !tt.HasText("外观与显示") {
		t.Fatalf("switching back to Chinese did not update settings UI: %v", tt.Texts())
	}
	click("Tab 管理")
	click("新分区名称")
	tt.Type("工作")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("工作") {
		t.Fatal("created tab did not appear")
	}
	click("删除")
	click("取消")
	if !tt.HasText("工作") {
		t.Fatal("cancel removed a tab")
	}
	click("删除")
	click("确认")
	if tt.HasText("工作") {
		t.Fatal("confirmed tab deletion did not remove the tab")
	}
	click("隐私")
	group, grouped := tt.AccessByRole(ui.RoleGroup, "应用过滤")
	clearHistory, found := tt.AccessByRole(ui.RoleButton, "清空…")
	if !grouped || !found || group.Bounds.Y <= clearHistory.Bounds.Y+clearHistory.Bounds.H {
		t.Fatal("app filters must form a separate group below the privacy controls")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "添加应用…"); !ok {
		t.Fatal("privacy page is missing the app picker")
	}
	w.save(ignoredAppsKey, "Legacy App")
	app := filepath.Join(t.TempDir(), "Example.exe")
	w.addIgnoredApps([]string{app, app})
	w.addIgnoredApps(nil)
	want(ignoredAppsKey, "Legacy App\n"+app)
	tt.Frame()
	control(ui.RoleButton, "移除 Example")
	want(ignoredAppsKey, "Legacy App")
	control(ui.RoleButton, "移除 Legacy App")
	want(ignoredAppsKey, "")
	control(ui.RoleSwitch, "暂停记录")
	want("privacy.paused", "true")
	click("历史")
	if !tt.HasText("当前占用") {
		t.Fatal("storage page missing")
	}
	click("关于")
	if _, ok := tt.AccessByRole(ui.RoleHeading, "clipory"); !ok {
		t.Fatal("about page missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "检查更新"); !ok {
		t.Fatal("about page is missing the update check")
	}
	checked := 0
	w.Updates.AvailableVersion = func() string { return "0.0.9" }
	w.Updates.Check = func() { checked++ }
	tt.Frame()
	if !tt.HasText("发现新版本 v0.0.9") || !tt.HasText("v0.0.9") {
		t.Fatalf("about page did not render Tarsier-style update badge: %v", tt.Texts())
	}
	click("立即更新")
	if checked != 1 {
		t.Fatalf("Update Now button did not trigger check/install: checked=%d", checked)
	}
	w.Updates.AvailableVersion = nil
	tt.Frame()
	tt.FailOpenURL(errors.New("no browser"))
	control(ui.RoleLink, repositoryURL)
	if !tt.HasText("无法打开仓库地址") {
		t.Fatal("failed repository link did not show an error")
	}
	tt.FailOpenURL(nil)
	click(repositoryURL)
	if urls := tt.OpenedURLs(); len(urls) != 2 || urls[0] != repositoryURL || urls[1] != repositoryURL || w.message != "" {
		t.Fatalf("repository link opened %v, message %q", urls, w.message)
	}
}

func TestRejectShortcutPersistsPreviousBinding(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	original, err := db.Setting(ctx, "hotkey.toggle")
	if err != nil {
		t.Fatal(err)
	}
	w := New(db, func() error {
		key, err := db.Setting(ctx, "hotkey.toggle")
		if err == nil && key != original {
			return errors.New("shortcut in use")
		}
		return err
	})
	w.values = map[string]string{"hotkey.toggle": original}
	w.save("hotkey.toggle", "Ctrl+Alt+X")
	got, err := db.Setting(ctx, "hotkey.toggle")
	if err != nil || got != original || w.values["hotkey.toggle"] != original || w.message == "" {
		t.Fatalf("persisted=%q shown=%q message=%q error=%v", got, w.values["hotkey.toggle"], w.message, err)
	}
}

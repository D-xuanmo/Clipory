package preferences

import (
	"errors"
	"testing"

	"github.com/D-xuanmo/Clipory/internal/settings"
	"github.com/D-xuanmo/Clipory/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestSettingsControls(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w := New(db, func() error { return nil })
	w.values = settings.Defaults()
	w.checks = make(map[string]*bool)
	w.selections = make(map[string]*string)
	w.loaded = true
	tt := ui.NewTester(w.view, 720, 500)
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
	control(ui.RoleSwitch, "显示来源应用")
	want("appearance.show_source", "false")
	control(ui.RoleSwitch, "毛玻璃背景")
	want("appearance.vibrancy", "false")
	control(ui.RolePopUpButton, "主题")
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	want("appearance.theme", "auto")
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

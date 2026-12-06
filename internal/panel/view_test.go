package panel

import (
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Exercise the released view's controls and menus against a real M1 database.
func TestTabWorkflow(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id, err := db.Capture(ctx, core.Sample{Text: "周会记录", Source: core.Source{App: "飞书"}}, "", time.Now())
	check(err)
	_, err = db.Capture(ctx, core.Sample{Text: "第二条", Source: core.Source{App: "Finder"}}, "", time.Now())
	check(err)
	check(db.AddToTab(ctx, store.FavoriteTab, id))
	p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, screen: mygo.Rectangle{Width: 1200, Height: 900}}
	p.refresh()
	tt := ui.NewTester(p.view, 1200, 300)
	want := func(label string) {
		t.Helper()
		if !tt.HasText(label) {
			t.Fatalf("missing %q; view=%v", label, tt.Texts())
		}
	}
	absent := func(label string) {
		t.Helper()
		if tt.HasText(label) {
			t.Fatalf("unexpected %q; view=%v", label, tt.Texts())
		}
	}
	want("剪切板 · 2 条")
	check(tt.Click("收藏"))
	want("收藏 · 1 条")
	want("周会记录")
	absent("第二条")
	check(tt.Click("添加分区"))
	tt.Type("工作")
	tt.Key(0, ui.KeyEnter)
	want("工作 · 0 条")
	want("这个分区还没东西")
	check(tt.Click("剪切板"))
	check(tt.RightClick("周会记录"))
	check(tt.ChooseMenuItem("添加到 Tab…", "工作"))
	check(tt.Click("工作"))
	want("工作 · 1 条")
	want("周会记录")
	absent("第二条")
	check(tt.Click("搜索剪切板"))
	tt.Type("第二")
	want("工作 · 0 条")
	check(tt.Click("剪切板"))
	want("剪切板 · 1 条")
	want("第二条")
	absent("周会记录")
	check(tt.Click("收藏"))
	want("收藏 · 0 条")
	check(tt.Click("搜索剪切板"))
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	check(tt.RightClick("工作"))
	check(tt.ChooseMenuItem("重命名"))
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("项目")
	tt.Key(0, ui.KeyEnter)
	want("项目")
	check(tt.RightClick("项目"))
	check(tt.ChooseMenuItem("删除分区"))
	want("只删这个分区，记录仍在剪切板。")
	check(tt.Click("删除"))
	check(tt.Click("剪切板"))
	want("剪切板 · 2 条")
	want("周会记录")
	absent("项目")
	check(tt.RightClick("周会记录"))
	check(tt.ChooseMenuItem("预览"))
	want("文本预览")
	tt.Key(0, ui.KeyEscape)
	absent("文本预览")
	if _, err := db.CreateTab(ctx, " 收藏 "); err == nil {
		t.Fatal("allowed duplicate built-in name")
	}
	if _, err := db.CreateTab(ctx, "   "); err == nil {
		t.Fatal("allowed blank name")
	}
	if err := db.RenameTab(ctx, store.FavoriteTab, "Other"); err == nil {
		t.Fatal("renamed built-in")
	}
}

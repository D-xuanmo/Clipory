package panel

import (
	"errors"
	"fmt"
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
	now := time.Now()
	id, err := db.Capture(ctx, core.Sample{Text: "周会记录", Source: core.Source{App: "飞书"}}, "", now.Add(-time.Minute))
	check(err)
	latest, err := db.Capture(ctx, core.Sample{Text: "第二条", Source: core.Source{App: "Finder"}}, "", now)
	check(err)
	check(db.AddToTab(ctx, store.FavoriteTab, id))
	p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, showSource: true, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, screen: mygo.Rectangle{Width: 1200, Height: 900}}
	opened := 0
	p.OpenSettings = func() { opened++ }
	p.refresh()
	bounds := p.bounds()
	if bounds.X != d.SpaceM || bounds.Width != p.screen.Width-2*d.SpaceM || bounds.Y+bounds.Height != p.screen.Height-d.SpaceM {
		t.Fatalf("unexpected bottom panel bounds: %+v", bounds)
	}
	tt := ui.NewTester(p.view, bounds.Width, bounds.Height)
	gear, found := tt.Find("设置")
	if !found || gear.W < 40 || gear.H < 40 {
		t.Fatalf("settings target too small: %+v", gear)
	}
	if gear.Y < d.SpaceM {
		t.Fatalf("toolbar needs top padding: settings button at y=%v", gear.Y)
	}
	check(tt.Click("设置"))
	if opened != 1 || p.visible {
		t.Fatal("settings should replace the picker")
	}
	p.visible = true // Reopen the headless picker after settings.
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
	absent("剪切板 · 2 条")
	absent("← →")
	absent("Space")
	wantCount := func(n int) {
		t.Helper()
		if got := len(p.cards()); got != n {
			t.Fatalf("filtered card count = %d, want %d", got, n)
		}
	}
	wantCount(2)
	if p.cards()[0].ID != latest || p.cards()[1].ID != id {
		t.Fatal("history should show the newer card before the older favorite")
	}
	if groupName(p.cards()[1], now) != "最近一小时" {
		t.Fatal("favorite should appear in its time group")
	}
	check(tt.Click("收藏"))
	wantCount(1)
	want("周会记录")
	absent("第二条")
	check(tt.Click("添加分区"))
	tt.Type("工作")
	tt.Key(0, ui.KeyEnter)
	wantCount(0)
	want("这个分区还没东西")
	check(tt.Click("剪切板"))
	check(tt.RightClick("周会记录"))
	check(tt.ChooseMenuItem("添加到 Tab…", "工作"))
	check(tt.Click("工作"))
	wantCount(1)
	want("周会记录")
	absent("第二条")
	check(tt.Click("搜索剪切板"))
	tt.Type("第二")
	wantCount(0)
	check(tt.Click("剪切板"))
	wantCount(1)
	want("第二条")
	absent("周会记录")
	check(tt.Click("收藏"))
	wantCount(0)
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
	wantCount(2)
	want("周会记录")
	absent("项目")
	check(tt.RightClick("周会记录"))
	check(tt.ChooseMenuItem("预览"))
	want("文本预览")
	want("已收藏")
	if err := tt.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	want("普通记录")
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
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
	tt.Key(0, ui.KeySlash)
	if !tt.Focused("搜索剪切板") {
		t.Fatal("slash did not focus search")
	}
	tt.Type("finder")
	want("第二条")
	absent("周会记录")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("飞书")
	want("周会记录")
	absent("第二条")
	// Composition owns arrows and Enter until the input method commits text.
	tt.Compose("zhou", 4)
	selected := p.selected
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	if p.selected != selected || !p.visible {
		t.Fatal("panel acted on an input-method key")
	}
}

func TestTabScrollAndSelection(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 18; i++ {
		if _, err = db.Capture(ctx, core.Sample{Text: fmt.Sprintf("项目记录 %02d", i)}, "", time.Now().Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, showSource: true, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, screen: mygo.Rectangle{Width: 1000, Height: 900}}
	p.refresh()
	bounds := p.bounds()
	tt := ui.NewTester(p.view, bounds.Width, bounds.Height)
	rect, ok := tt.Find("项目记录 16")
	if !ok {
		t.Fatalf("missing second card: %v", tt.Texts())
	}
	var copied []string
	var writeErr error
	p.writeClip = func(_ string, clip core.Clip) error {
		if writeErr != nil {
			return writeErr
		}
		copied = append(copied, clip.Content)
		return nil
	}
	tt.ClickAt(rect.X+4, rect.Y+4)
	tt.Advance(2 * time.Second)
	if len(copied) != 0 || !p.visible || p.previewOpen {
		t.Fatal("single click should only select the card")
	}
	if p.index() != 1 {
		t.Fatalf("single click selected row %d", p.index())
	}
	doubleClick := func() {
		tt.ClickAt(rect.X+4, rect.Y+4)
		tt.Advance(40 * time.Millisecond)
		tt.ClickAt(rect.X+4, rect.Y+4)
		tt.Advance(2 * time.Second)
	}
	writeErr = errors.New("clipboard unavailable")
	doubleClick()
	if !p.visible || p.notice != writeErr.Error() || len(copied) != 0 {
		t.Fatal("failed copy should show the error and leave the panel open for retry")
	}
	writeErr = nil
	doubleClick()
	if len(copied) != 1 || copied[0] != "项目记录 16" || p.previewOpen || p.visible || p.notice != "" {
		t.Fatalf("double click should copy and hide; copied=%v visible=%v preview=%v", copied, p.visible, p.previewOpen)
	}
	p.visible = true // Reopen the picker after copying.
	tt.Key(0, ui.KeySpace)
	if !p.previewOpen {
		t.Fatal("Space did not open preview")
	}
	tt.Key(0, ui.KeyEscape)
	for range 8 {
		tt.Key(0, ui.KeyRight)
	}
	offset := p.position().X
	if p.index() != 9 || offset <= 0 {
		t.Fatalf("keyboard selection index=%d, scroll=%f", p.index(), offset)
	}
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	if p.tab != store.FavoriteTab || p.position().X != 0 {
		t.Fatal("favorite tab inherited history scroll")
	}
	if err := tt.Click("剪切板"); err != nil {
		t.Fatal(err)
	}
	if p.tab != store.HistoryTab || p.position().X != offset {
		t.Fatalf("history scroll %f, expected %f", p.position().X, offset)
	}
	if err := tt.Click("添加分区"); err != nil {
		t.Fatal(err)
	}
	tt.Type("草稿")
	tt.Key(0, ui.KeyEscape)
	if p.editID != 0 || !p.visible || tt.HasText("草稿") {
		t.Fatal("Escape did not cancel inline editing")
	}
}

package panel

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestImageCardDisplaysWholeImage(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	img := image.NewRGBA(image.Rect(0, 0, 96, 288))
	top := color.RGBA{R: 255, A: 255}
	bottom := color.RGBA{B: 255, A: 255}
	// Use different colors at the edges so a center crop cannot pass.
	draw.Draw(img, image.Rect(0, 0, 96, 48), image.NewUniform(top), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 48, 96, 240), image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 240, 96, 288), image.NewUniform(bottom), image.Point{}, draw.Src)
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	photoDir := dir
	for len([]rune(photoDir)) < 520 {
		photoDir = filepath.Join(photoDir, strings.Repeat("a", 80))
	}
	if err := os.MkdirAll(photoDir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(photoDir, "测试 photo.PNG")
	if err := os.WriteFile(path, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	shortPath := filepath.Join(dir, "图片.png")
	if err := os.WriteFile(shortPath, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := transfer.FileData(path)
	if err != nil {
		t.Fatal(err)
	}
	files, err := data.Files()
	if err != nil {
		t.Fatal(err)
	}
	urls, err := data.URLs()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, label string
		sample      core.Sample
	}{
		{"pixels", "图片卡片", core.Sample{PNG: raw.Bytes()}},
		{"file", "文件卡片", core.Sample{Files: []string{shortPath}}},
		{"file with clipboard pixels and inaccessible original", "文件卡片", core.Sample{Files: []string{filepath.Join(dir, "unavailable.png")}, PNG: raw.Bytes()}},
		{"long file path", "文件卡片", core.Sample{Files: files}},
		{"pathname", "文本卡片", core.Sample{Text: path}},
		{"file URI", "文本卡片", core.Sample{Text: urls[0]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := db.Capture(ctx, tc.sample, "", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			defer db.DeleteClip(ctx, id)
			p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, showSource: true, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, screen: mygo.Rectangle{Width: 1000, Height: 900}}
			p.refresh()
			bounds := p.bounds()
			tt := ui.NewTester(p.view, bounds.Width, bounds.Height)
			card, ok := tt.Find(tc.label)
			if !ok {
				t.Fatalf("missing %s: %v", tc.label, tt.Texts())
			}
			waitForImage(t, tt)
			frame := tt.Image()
			x := int(card.X + card.W/2)
			foundTop, foundBottom := false, false
			for y := int(card.Y); y < int(card.Y+card.H); y++ {
				pixel := frame.RGBAAt(x, y)
				foundTop = foundTop || pixel == top
				foundBottom = foundBottom || pixel == bottom
			}
			if !foundTop || !foundBottom {
				t.Fatalf("image edges visible in the card: top=%t bottom=%t", foundTop, foundBottom)
			}
			var copied []int64
			p.writeClip = func(_ string, clip core.Clip) error {
				copied = append(copied, clip.ID)
				return nil
			}
			xCenter, yCenter := card.X+card.W/2, card.Y+card.H/2
			tt.ClickAt(xCenter, yCenter)
			tt.Advance(40 * time.Millisecond)
			tt.ClickAt(xCenter, yCenter)
			if len(copied) != 1 || copied[0] != id || p.visible {
				t.Fatalf("double-click on image: copied %v, visible %t", copied, p.visible)
			}
		})
	}
}

func TestCachedPixelsOnExistingFileCard(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	original := filepath.Join(dir, "unavailable.png")
	now := time.Now()
	sample := core.Sample{Files: []string{original}}
	id, err := db.Capture(ctx, sample, "", now)
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.Clip(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, screen: mygo.Rectangle{Width: 1000, Height: 900}}
	p.refresh()
	bounds := p.bounds()
	tt := ui.NewTester(p.view, bounds.Width, bounds.Height)
	waitFor := func(label string) {
		t.Helper()
		for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
			tt.Frame()
			if _, ok := tt.Find(label); ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("missing %q: %v", label, tt.Texts())
	}
	waitFor("找不到原图")
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	sample.PNG = raw.Bytes()
	if updated, err := db.Capture(ctx, sample, "", now.Add(time.Millisecond)); err != nil || updated != id {
		t.Fatalf("recapture returned %d, %v", updated, err)
	}
	if err := db.Clean(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := db.Clip(ctx, id)
	if err != nil || after.Content != before.Content || after.Hash != before.Hash || after.Kind != "files" || store.FilePreview(after.Meta) == "" {
		t.Fatalf("recaptured record: %+v, error %v", after, err)
	}
	p.refresh()
	waitFor("图片文件缩略图")
	if err := db.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, store.FilePreview(after.Meta))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphaned preview after clearing history: %v", err)
	}
}

func waitForImage(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		tt.Frame()
		if _, ok := tt.Find("图片文件缩略图"); ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("image did not appear: %v", tt.Texts())
}

func TestRasterizedArtifactDetailOnRetina(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// At 2x display scale each four-pixel source stripe covers two screen
	// pixels. A card sampling the old 232px thumbnail cannot resolve them.
	src := image.NewGray(image.Rect(0, 0, 1024, 384))
	for y := range 384 {
		for x := range 1024 {
			if (x/4)%2 == 0 {
				src.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []core.Sample{
		{PNG: buf.Bytes()},
		{Files: []string{filepath.Join(dir, "temporary-artifact.png")}, PNG: buf.Bytes()},
	} {
		id, err := db.Capture(ctx, sample, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		r, err := db.Clip(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		p := &Panel{db: db, dir: dir, colors: d.Dark}
		card := &store.Card{ID: id, Kind: r.Kind, Bytes: r.Bytes, Excerpt: r.Content, Meta: r.Meta}
		tt := ui.NewTester(func(c *ui.Context) { p.body(c, card, r.Content, false) }, 256, 96)
		tt.SetScale(2)
		waitForImage(t, tt)
		frame := tt.Image()
		for x := 32; x < 480; x += 4 {
			if light, dark := frame.RGBAAt(x, 96).R, frame.RGBAAt(x+2, 96).R; light < 220 || dark > 35 {
				t.Fatalf("%s stripe at %d: light=%d dark=%d", r.Kind, x, light, dark)
			}
		}
	}
}

func TestCopiedSVGAtDisplayScale(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Fractional diagonal at a small intrinsic size. Enlarging a 16px bitmap
	// produces a much wider transition than rasterizing the path at 1x or 2x.
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><path fill="#ff0000" d="M0 0H16L0 15.75Z"/></svg>`
	path := filepath.Join(dir, "diagonal.SVG")
	if err := os.WriteFile(path, []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	var fallback bytes.Buffer
	if err := png.Encode(&fallback, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	for name, sample := range map[string]core.Sample{
		"SVG file":            {Files: []string{path}, PNG: fallback.Bytes()},
		"SVG clipboard image": {SVG: []byte(svg), PNG: fallback.Bytes()},
	} {
		t.Run(name, func(t *testing.T) {
			id, err := db.Capture(ctx, sample, "", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			record, err := db.Clip(ctx, id)
			if err != nil || store.FilePreview(record.Meta) == "" {
				t.Fatalf("captured SVG with PNG fallback: %v, %v", record, err)
			}
			p := &Panel{db: db, dir: dir, colors: d.Dark}
			card := &store.Card{ID: id, Kind: record.Kind, Excerpt: record.Content, Bytes: record.Bytes, Meta: record.Meta}
			for _, preview := range []bool{false, true} {
				side := d.CardHeight
				if preview {
					side = d.PreviewBodyHeight
				}
				tt := ui.NewTester(func(c *ui.Context) {
					c.Root().Background(ui.RGB(0, 0, 0))
					p.body(c, card, record.Content, preview)
				}, side, side)
				for _, scale := range []float32{1, 2} {
					tt.SetScale(scale)
					waitForImage(t, tt)
					frame := tt.Image()
					width := frame.Bounds().Dx()
					y := width / 2
					edges := 0
					for x := width / 4; x < 3*width/4; x++ {
						if r := frame.RGBAAt(x, y).R; r > 0 && r < 255 {
							edges++
						}
					}
					if frame.RGBAAt(width/4, y).R != 255 || frame.RGBAAt(3*width/4, y).R != 0 || edges < 1 || edges > 2 {
						t.Fatalf("preview=%t scale=%g: diagonal has %d transition pixels, want 1 or 2 with red and black on opposite sides", preview, scale, edges)
					}
				}
			}
		})
	}
}

func TestUnreadableImageShowsOnlyPermissionMessage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private.png")
	if err := os.WriteFile(path, []byte("test"), 0000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); !errors.Is(err, os.ErrPermission) {
		t.Skip("test filesystem allows reading a mode-000 file")
	}
	p := &Panel{dir: dir, colors: d.Dark}
	card := &store.Card{ID: 1, Kind: "text", Bytes: len(path)}
	for _, preview := range []bool{false, true} {
		tt := ui.NewTester(func(c *ui.Context) { p.body(c, card, path, preview) }, d.CardWidth, d.CardHeight)
		for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
			tt.Frame()
			if _, ok := tt.Find("没有权限读取原图"); ok {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if got := tt.Texts(); len(got) != 1 || got[0] != "没有权限读取原图" {
			t.Fatalf("preview=%t image body: %v", preview, got)
		}
	}
}

func TestCardHoverLayout(t *testing.T) {
	p := &Panel{colors: d.Light, showSource: true}
	card := &store.Card{ID: 1, Kind: "text", App: "Finder", Excerpt: "示例正文", CustomTitle: strings.Repeat("这是一段很长的自定义标题", 6)}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(d.SpaceL).Children(func() { p.card(c, card) })
	}, d.CardWidth+2*d.SpaceL, d.CardHeight+2*d.SpaceL)
	rect := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q: %v", label, tt.Texts())
		}
		return r
	}
	tile, title, icon, body := rect("文本卡片"), rect(card.CustomTitle), rect("Finder首字符图标"), rect("示例正文")
	// The title follows the kind glyph, which starts at the body's left edge.
	if title.X <= body.X || title.X > body.X+d.KindIconSize+d.SpaceS || icon.X+icon.W != body.X+body.W || icon.W != d.SourceIconSize {
		t.Fatalf("misaligned header: title=%v icon=%v body=%v", title, icon, body)
	}
	for _, hover := range []bool{true, false} {
		if hover {
			tt.Move(body.X+1, body.Y+1)
		} else {
			tt.Move(0, 0)
		}
		if rect("文本卡片") != tile || rect("示例正文") != body || rect("Finder首字符图标") != icon || rect(card.CustomTitle).X != title.X {
			t.Fatalf("card or content moved when hover=%t", hover)
		}
		button, visible := tt.Find("删除")
		if visible != hover || visible && button.X+button.W > icon.X {
			t.Fatalf("unexpected action layout: hover=%t visible=%t button=%v icon=%v", hover, visible, button, icon)
		}
	}
}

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
	for _, showSource := range []bool{false, true} {
		p.showSource = showSource
		tt.Frame()
		title, hasTitle := tt.Find("文本")
		body, hasBody := tt.Find("第二条")
		_, hasAppName := tt.Find("Finder")
		_, hasIcon := tt.Find("Finder首字符图标")
		if !hasTitle || !hasBody || title.Y >= body.Y || hasAppName || hasIcon != showSource || tt.HasText("文本 · ") {
			t.Fatalf("unexpected card header or footer with showSource=%t: %v", showSource, tt.Texts())
		}
	}
	gear, found := tt.Find("设置")
	if !found || gear.W < 40 || gear.H < 40 {
		t.Fatalf("settings target too small: %+v", gear)
	}
	if _, hasUpdate := tt.Find("发现新版本"); hasUpdate {
		t.Fatal("update button should stay hidden when no update is available")
	}
	updated := 0
	p.AvailableVersion = func() string { return "0.0.9" }
	p.TriggerUpdate = func() { updated++ }
	tt.Frame()
	updateBtn, hasUpdate := tt.Find("发现新版本")
	gear, found = tt.Find("设置")
	if !hasUpdate || !found || updateBtn.X+updateBtn.W > gear.X+1 {
		t.Fatalf("update icon must sit to the left of settings: update=%v gear=%v", updateBtn, gear)
	}
	check(tt.Click("发现新版本"))
	if updated != 1 || p.visible {
		t.Fatalf("clicking update icon did not trigger update and hide panel: updated=%d visible=%t", updated, p.visible)
	}
	p.AvailableVersion = nil
	p.visible = true
	tt.Frame()
	gear, _ = tt.Find("设置")
	if gear.Y < d.SpaceM {
		t.Fatalf("toolbar needs top padding: settings button at y=%v", gear.Y)
	}
	search, hasSearch := tt.Find("搜索剪切板")
	group, hasGroup := tt.Find("最近一小时")
	if gap := group.Y - (search.Y + search.H); !hasSearch || !hasGroup || gap < d.SpaceS || gap > d.SpaceM {
		t.Fatalf("unexpected gap between search and history group: search=%v group=%v", search, group)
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
	editTitle := func() {
		t.Helper()
		check(tt.RightClick("周会记录"))
		check(tt.ChooseMenuItem("修改标题"))
		if !tt.Focused("卡片标题") {
			t.Fatal("title editor did not receive keyboard focus")
		}
	}
	editTitle()
	tt.Type("周会待办")
	tt.Key(0, ui.KeyEnter)
	want("周会待办")
	if !p.visible || p.cards()[0].CustomTitle != "" || p.cards()[1].CustomTitle != "周会待办" {
		t.Fatal("editing the unselected card should only rename that card")
	}
	check(tt.Click("收藏"))
	wantCount(1)
	want("周会记录")
	want("周会待办")
	editTitle()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("不保存")
	tt.Key(0, ui.KeyEscape)
	want("周会待办")
	absent("不保存")
	editTitle()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	check(tt.Click("保存"))
	if _, ok := tt.Find("文本"); !ok || p.cards()[0].CustomTitle != "" {
		t.Fatal("clearing the title should restore the content type")
	}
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
	absent("文本预览")
	picker := tt
	tt = ui.NewTester(p.previewView, d.PreviewWidth, d.PreviewBodyHeight+2*d.SpaceL)
	want("周会记录")
	absent("文本预览")
	absent("已收藏")
	absent("取消收藏")
	absent("仅复制")
	absent("关闭")
	tt.Key(0, ui.KeyEscape)
	if p.previewOpen {
		t.Fatal("Escape did not close preview")
	}
	tt = picker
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

func TestSearchDeleteShortcut(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, value := range []string{"needle", "other"} {
		if _, err := db.Capture(ctx, core.Sample{Text: value}, "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	p := &Panel{db: db, dir: dir, visible: true, tab: store.HistoryTab, colors: d.Dark, scroll: map[int64]*ui.ScrollState{}, screen: mygo.Rectangle{Width: 1000, Height: 900}}
	p.refresh()
	b := p.bounds()
	tt := ui.NewTester(p.view, b.Width, b.Height)
	if err := tt.Click("搜索剪切板"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []ui.Key{ui.KeyBackspace, ui.KeyDelete} {
		tt.Type("needle")
		if len(p.cards()) != 1 {
			t.Fatal("expected one matching card before deleting the query")
		}
		if key == ui.KeyDelete {
			tt.Key(ui.Cmd, ui.KeyA)
		}
		tt.Key(ui.Cmd, key)
		if p.confirmOpen || p.query != "" || len(p.cards()) != 2 {
			t.Fatalf("search deletion with key %v: dialog=%t query=%q cards=%d", key, p.confirmOpen, p.query, len(p.cards()))
		}
		tt.Key(ui.Cmd, key)
		if p.confirmOpen || !tt.Focused("搜索剪切板") {
			t.Fatal("deleting in an empty search field should keep editing the field")
		}
	}
	if err := tt.Click("needle"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []ui.Key{ui.KeyBackspace, ui.KeyDelete} {
		tt.Key(ui.Cmd, key)
		if !p.confirmOpen || p.deleteClip != p.selected || p.deleteClip == 0 {
			t.Fatalf("card deletion with key %v did not ask to delete the selected card", key)
		}
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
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
	ui.NewTester(p.previewView, d.PreviewWidth, d.PreviewBodyHeight).Key(0, ui.KeyEscape)
	tt.Frame() // The popup invalidates the picker when focus returns.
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

func TestListModeLayoutAndPreview(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	longTail := "TAIL-FULL-CONTENT-VISIBLE"
	longText := strings.Repeat("这是一段用于验证完整预览的长文本内容。", 40) + longTail
	if len(longText) <= 512 {
		t.Fatalf("test text too short: %d", len(longText))
	}
	idOld, err := db.Capture(ctx, core.Sample{Text: longText, Source: core.Source{App: "VS Code"}}, "", now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Capture(ctx, core.Sample{Text: "#5B8CFF", Source: core.Source{App: "Figma"}}, "", now.Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		if _, err := db.Capture(ctx, core.Sample{Text: fmt.Sprintf("列表记录 %02d", i), Source: core.Source{App: "Finder"}}, "", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	p := &Panel{
		db: db, dir: dir, visible: true, tab: store.HistoryTab, showSource: true,
		placement: "bottom", layout: "card", colors: d.Dark,
		scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{},
		screen: mygo.Rectangle{X: 100, Y: 50, Width: 1440, Height: 900},
		cursor: mygo.Point{X: 200, Y: 200},
	}
	p.refresh()

	// Toggle from card mode to list mode via toolbar button.
	cardBounds := p.bounds()
	tt := ui.NewTester(p.view, cardBounds.Width, cardBounds.Height)
	if err := tt.Click("切换为列表模式"); err != nil {
		t.Fatal(err)
	}
	if !p.isList() {
		t.Fatal("toolbar button did not switch to list mode")
	}
	if got, err := db.Setting(ctx, "appearance.layout"); err != nil || got != "list" {
		t.Fatalf("persisted appearance.layout=%q, err=%v", got, err)
	}

	// List mode must always center regardless of placement setting.
	for _, place := range []string{"bottom", "center", "cursor"} {
		p.placement = place
		b := p.bounds()
		wantX := p.screen.X + (p.screen.Width-d.ListPanelWidth)/2
		wantY := p.screen.Y + (p.screen.Height-d.ListPanelHeight)/2
		if b.Width != d.ListPanelWidth || b.Height != d.ListPanelHeight || b.X != wantX || b.Y != wantY {
			t.Fatalf("placement=%s list bounds=%+v, want centered %dx%d at (%d,%d)", place, b, d.ListPanelWidth, d.ListPanelHeight, wantX, wantY)
		}
	}

	listBounds := p.bounds()
	tt = ui.NewTester(p.view, listBounds.Width, listBounds.Height)
	listPane, hasList := tt.Find("记录列表")
	detailPane, hasDetail := tt.Find("内容预览")
	if !hasList || !hasDetail || listPane.X+listPane.W > detailPane.X+1 {
		t.Fatalf("expected dual-pane layout: list=%+v detail=%+v", listPane, detailPane)
	}
	if !tt.HasText("列表记录 15") || !tt.HasText("仅复制") || !tt.HasText("粘贴") {
		t.Fatalf("missing list or preview controls: %v", tt.Texts())
	}

	// Navigating down through the list should scroll vertically and load full text in the preview pane.
	for range len(p.cards()) - 1 {
		tt.Key(0, ui.KeyDown)
	}
	if p.selected != idOld {
		t.Fatalf("selected=%d, want oldest record %d", p.selected, idOld)
	}
	if p.position().Y <= 0 {
		t.Fatalf("expected vertical scroll offset > 0, got %f", p.position().Y)
	}
	tt.Frame()
	if !strings.Contains(p.detailText, longTail) {
		t.Fatal("preview pane did not load full text beyond 512-byte excerpt")
	}
	if !tt.HasText("VS Code") {
		t.Fatalf("preview pane missing source app name: %v", tt.Texts())
	}

	// Favorite shortcut and right-pane unfavorite action stay in sync.
	tt.Key(ui.Cmd, ui.KeyP)
	if !p.cards()[p.index()].Tabs[store.FavoriteTab] || !tt.HasText("已收藏") {
		t.Fatal("Cmd+P did not favorite selected record in list mode")
	}
	if err := tt.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	if p.cards()[p.index()].Tabs[store.FavoriteTab] || !tt.HasText("普通记录") {
		t.Fatal("preview unfavorite button did not update selected record")
	}

	// Right-pane copy-only button writes clipboard and closes panel.
	var copied []int64
	p.writeClip = func(_ string, clip core.Clip) error {
		copied = append(copied, clip.ID)
		return nil
	}
	if err := tt.Click("仅复制"); err != nil {
		t.Fatal(err)
	}
	if len(copied) != 1 || copied[0] != idOld || p.visible {
		t.Fatalf("detail copy button: copied=%v visible=%t", copied, p.visible)
	}

	// Reopen and switch back to card mode.
	p.visible = true
	p.refresh()
	if p.cards()[0].ID != idOld {
		t.Fatalf("reused clip %d did not move to front; first=%d", idOld, p.cards()[0].ID)
	}
	tt.Frame()
	if err := tt.Click("切换为卡片模式"); err != nil {
		t.Fatal(err)
	}
	if p.isList() {
		t.Fatal("toolbar button did not switch back to card mode")
	}
	if got, err := db.Setting(ctx, "appearance.layout"); err != nil || got != "card" {
		t.Fatalf("persisted appearance.layout=%q, err=%v", got, err)
	}
}

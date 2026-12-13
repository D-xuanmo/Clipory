package store

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/D-xuanmo/Clipory/internal/core"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func openTest(t *testing.T, dir string) *Store {
	t.Helper()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func TestCaptureAndSearch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a # b")
	s := openTest(t, dir)
	ctx := context.Background()
	start := time.UnixMilli(100000)
	text := "中文剪贴板 100% \"引号\""
	add := func(after time.Duration) int64 {
		t.Helper()
		id, e := s.Capture(ctx, core.Sample{Text: text}, "", start.Add(after))
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	first := add(0)
	if got := add(core.DedupWindow); got != first {
		t.Fatal("5s boundary did not deduplicate")
	}
	other, e := s.Capture(ctx, core.Sample{Text: "另一条记录"}, "", start.Add(core.DedupWindow+time.Second))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SetCardTitle(ctx, first, "常用文本"); e != nil {
		t.Fatal(e)
	}
	tab, e := s.CreateTab(ctx, "工作")
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []int64{2, tab, tab} {
		if e = s.AddToTab(ctx, v, first); e != nil {
			t.Fatal(e)
		}
	}
	// Recopying the same content long after the old dedup window bumps the
	// existing record to the front while preserving its title and tabs.
	if got := add(time.Hour); got != first {
		t.Fatalf("recopy created new record %d instead of reusing %d", got, first)
	}
	if id, e := s.Capture(ctx, core.Sample{Text: "secret", Secret: true}, "", start); e != nil || id != 0 {
		t.Fatal("secret captured", e)
	}
	reopened := openTest(t, dir)
	for _, q := range []string{"", "剪", "剪贴", "剪贴板", "%", "\"引号\""} {
		rows, e := reopened.Search(ctx, 1, q, 20)
		wantLen := 1
		if q == "" {
			wantLen = 2
		}
		if e != nil || len(rows) != wantLen {
			t.Fatalf("%q found %d, err=%v", q, len(rows), e)
		}
		if rows[0].ID != first || rows[0].UseCount != 3 || rows[0].CreatedAt != start.UnixMilli() || rows[0].LastUsedAt != start.Add(time.Hour).UnixMilli() {
			t.Fatalf("incorrect order or dedup fields: %+v", rows[0])
		}
	}
	// TouchClip moves an older record back to the front.
	if e = reopened.TouchClip(ctx, other, start.Add(2*time.Hour)); e != nil {
		t.Fatal(e)
	}
	history, e := reopened.PanelHistory(ctx, "")
	if e != nil || len(history.Cards[HistoryTab]) != 2 || history.Cards[HistoryTab][0].ID != other || history.Cards[HistoryTab][1].CustomTitle != "常用文本" {
		t.Fatalf("unexpected history order after TouchClip: %+v, err=%v", history.Cards[HistoryTab], e)
	}
	rows, e := s.Search(ctx, 1, "*", 20)
	if e != nil || len(rows) != 0 {
		t.Fatal("unexpected wildcard", e)
	}
	if e = s.DeleteTab(ctx, tab); e != nil {
		t.Fatal(e)
	}
	rows, e = s.Search(ctx, 2, "", 20)
	if e != nil || len(rows) != 1 {
		t.Fatal("favorites lost after tab removal", e)
	}
	if e = s.DeleteClip(ctx, first); e != nil {
		t.Fatal(e)
	}
	rows, e = s.Search(ctx, 2, "", 20)
	if e != nil || len(rows) != 0 {
		t.Fatal("deleted record remained", e)
	}
	if e = s.AddToTab(ctx, 2, first); e == nil {
		t.Fatal("deleted clip could be re-added")
	}
	if e = s.DeleteTab(ctx, 1); e == nil {
		t.Fatal("built-in tab could be removed")
	}
}
func TestConcurrentDedup(t *testing.T) {
	dir := t.TempDir()
	stores := []*Store{openTest(t, dir), openTest(t, dir)}
	ctx := context.Background()
	at := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(s *Store) {
			defer wg.Done()
			if _, e := s.Capture(ctx, core.Sample{Text: "parallel"}, "", at); e != nil {
				t.Error(e)
			}
		}(stores[i%2])
	}
	wg.Wait()
	rows, e := stores[0].Search(ctx, 1, "", 20)
	if e != nil || len(rows) != 1 || rows[0].UseCount != 16 {
		t.Fatal("concurrent dedup failed", rows, e)
	}
}
func TestPNG(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, dir)
	ctx := context.Background()
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 640, 320))); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Capture(ctx, core.Sample{PNG: b.Bytes()}, "", time.Now()); e != nil {
		t.Fatal(e)
	}
	rows, e := s.Search(ctx, 1, "", 1)
	if e != nil || len(rows) != 1 {
		t.Fatal(e)
	}
	c := rows[0]
	var meta struct{ Thumbnail string }
	if e = json.Unmarshal([]byte(c.Meta), &meta); e != nil {
		t.Fatal(e)
	}
	if e = s.SetCardTitle(ctx, c.ID, " 原型图 "); e != nil {
		t.Fatal(e)
	}
	reopened := openTest(t, dir)
	history, e := reopened.PanelHistory(ctx, "")
	if e != nil || len(history.Cards[HistoryTab]) != 1 || history.Cards[HistoryTab][0].CustomTitle != "原型图" {
		t.Fatalf("reopened image title: %+v, error %v", history, e)
	}
	if e = reopened.SetCardTitle(ctx, c.ID, " "); e != nil {
		t.Fatal(e)
	}
	restored, e := s.Clip(ctx, c.ID)
	if e != nil || restored.Meta != c.Meta || restored.Content != c.Content || restored.Hash != c.Hash || restored.Kind != c.Kind {
		t.Fatalf("resetting the title changed the image: %+v, error %v", restored, e)
	}
	raw, e := os.ReadFile(filepath.Join(dir, c.Content))
	if e != nil || !bytes.Equal(raw, b.Bytes()) || filepath.IsAbs(c.Content) {
		t.Fatal("raw image mismatch", e)
	}
	raw, e = os.ReadFile(filepath.Join(dir, meta.Thumbnail))
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width != 232 || cfg.Height != 116 {
		t.Fatal("invalid thumbnail", cfg, e)
	}
	if _, e = s.Capture(ctx, core.Sample{PNG: []byte("invalid")}, "", time.Now()); e == nil {
		t.Fatal("invalid PNG silently accepted")
	}
}

func TestLargePNG(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux has a probe only")
	}
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewGray(image.Rect(0, 0, 8192, 8000))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, meta, err := saveImage(dir, original.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil || !bytes.Equal(payload, original.Bytes()) {
		t.Fatal("large PNG was not preserved", err)
	}
	var m struct{ Thumbnail string }
	if err = json.Unmarshal([]byte(meta), &m); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, m.Thumbnail))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil || c.Width != 232 || c.Height < 226 || c.Height > 227 {
		t.Fatalf("large image thumbnail: %+v err=%v", c, err)
	}
}

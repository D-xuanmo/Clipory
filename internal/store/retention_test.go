package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/settings"
)

func TestPolicyGuardsQueuedSamples(t *testing.T) {
	s := openTest(t, t.TempDir())
	ctx := context.Background()
	set := func(key, value string) {
		t.Helper()
		if err := s.SetSetting(ctx, key, value); err != nil {
			t.Fatal(err)
		}
	}
	check := func(sample core.Sample, want bool) {
		t.Helper()
		id, err := s.Capture(ctx, sample, "", time.Now())
		if err != nil || (id != 0) != want {
			t.Fatalf("capture accepted=%v want=%v err=%v", id != 0, want, err)
		}
	}
	src := core.Source{App: "TestApp", BundleID: "com.example.app"}
	clip := core.Sample{Text: "hello", Source: src}
	set("privacy.paused", "true")
	check(clip, false)
	set("privacy.paused", "false")
	set("privacy.ignored_apps", "com.example.other\n COM.EXAMPLE.APP ")
	check(clip, false)
	check(core.Sample{Text: "unknown source"}, false)
	set("privacy.ignored_apps", "com.apple.Passwords")
	check(clip, true)
	passwords := core.Source{App: "密码", BundleID: "com.apple.Passwords"}
	check(core.Sample{Text: "marked source", Source: passwords}, false)
	passwords.Inferred = true
	check(core.Sample{Text: "foreground source", Source: passwords}, false)
	check(core.Sample{Text: "unknown source"}, false)
	inferred := core.Sample{Text: "ordinary copy", Source: core.Source{App: "Foreground", Inferred: true}}
	check(inferred, true)
	history, err := s.PanelHistory(ctx, "Foreground")
	if err != nil || len(history.Cards[HistoryTab]) != 1 || history.Cards[HistoryTab][0].App != "Foreground" {
		t.Fatalf("search by inferred source: cards=%v err=%v", history.Cards[HistoryTab], err)
	}
	set("history.attachments", "false")
	check(core.Sample{PNG: []byte("invalid image that must never be decoded"), Source: src}, false)
	check(core.Sample{Files: []string{"/example.txt"}, Source: src}, false)
	set("ignore.max_bytes", "4")
	check(clip, false)
	clip.Text = "abcd"
	check(clip, true)
	if err := s.SetSetting(ctx, "ignore.passwords", "false"); err == nil {
		t.Fatal("disabled mandatory filtering")
	}
	clip.Secret = true
	check(clip, false)
}

func TestV1ProfileMigration(t *testing.T) {
	ctx := context.Background()
	for _, shortcut := range []string{"Alt+Command+V", "Control+Shift+H"} {
		dir := t.TempDir()
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.db.Exec(`DELETE FROM settings WHERE key NOT IN ('appearance.theme','appearance.panel_height','general.hide_on_blur','hotkey.toggle','ignore.passwords','ignore.max_bytes')`)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.SetSetting(ctx, "hotkey.toggle", shortcut); err != nil {
			t.Fatal(err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
		s = openTest(t, dir)
		wantShortcut := shortcut
		if runtime.GOOS == "darwin" && shortcut == "Alt+Command+V" {
			wantShortcut = settings.Defaults()["hotkey.toggle"]
		}
		for k, want := range map[string]string{"history.limit": "0", "history.days": "0", "hotkey.toggle": wantShortcut, "onboarding.seen": "false"} {
			got, err := s.Setting(ctx, k)
			if err != nil || got != want {
				t.Fatalf("%s got %q want %q, err=%v", k, got, want, err)
			}
		}
		// A subsequent launch must not rewrite a user's explicit choice.
		if err = s.SetSetting(ctx, "hotkey.toggle", "Alt+Command+V"); err != nil {
			t.Fatal(err)
		}
		again := openTest(t, dir)
		if got, err := again.Setting(ctx, "hotkey.toggle"); err != nil || got != "Alt+Command+V" {
			t.Fatalf("customized hotkey was reset: %q, %v", got, err)
		}
	}
}

func TestRetentionAndAttachmentCleanup(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, dir)
	ctx := context.Background()
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := now.AddDate(0, 0, -8)
	img := core.Sample{PNG: raw.Bytes()}
	add := func(sample core.Sample, at time.Time) int64 {
		t.Helper()
		id, err := s.Capture(ctx, sample, "", at)
		if err != nil || id == 0 {
			t.Fatalf("capture id=%d, err=%v", id, err)
		}
		return id
	}
	first := add(img, old)
	record, err := s.Clip(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a second row sharing the same blob (e.g. from pre-dedup history).
	var second int64
	if err = s.db.QueryRowContext(ctx, `UPDATE settings SET value=1+max(CAST(value AS INTEGER),(SELECT coalesce(max(id),0) FROM clips)) WHERE key='history.last_id' RETURNING value`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `INSERT INTO clips(id,content,kind,content_hash,byte_size,meta_json,created_at,last_used_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		second, record.Content, record.Kind, record.Hash, record.Bytes, record.Meta, old.Add(time.Minute).UnixMilli(), old.Add(time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err = s.AddToTab(ctx, FavoriteTab, second); err != nil {
		t.Fatal(err)
	}
	tab, err := s.CreateTab(ctx, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddToTab(ctx, tab, first); err != nil {
		t.Fatal(err)
	}
	if err = s.SetSetting(ctx, "history.days", "7"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Clip(ctx, first); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("expired clip survived", err)
	}
	if _, err = s.Clip(ctx, second); err != nil {
		t.Fatal("favorite expired", err)
	}
	if _, err = os.Stat(filepath.Join(dir, record.Content)); err != nil {
		t.Fatal("shared image was removed", err)
	}
	counts, err := s.TabCounts(ctx)
	if err != nil || len(counts) != 3 || counts[0].Count != 1 || counts[1].Count != 1 || counts[2].Count != 0 {
		t.Fatal("inconsistent tab counts", counts, err)
	}
	u, err := s.Usage(ctx)
	if err != nil || u.AttachmentBytes <= int64(raw.Len()) || u.DatabaseBytes == 0 {
		t.Fatal("invalid disk usage", u, err)
	}
	queued := time.Now()
	if err = s.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, record.Content)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unreferenced image survived clear", err)
	}
	id, err := s.Capture(ctx, core.Sample{Text: "queued before clearing"}, "", queued)
	if err != nil || id != 0 {
		t.Fatal("queued clip repopulated history", id, err)
	}
	id = add(core.Sample{Text: "copied after clearing"}, time.Now())
	if id == first || id == second {
		t.Fatal("reused an ID held by a stale preview")
	}
	counts, err = s.TabCounts(ctx)
	if err != nil || len(counts) != 3 || counts[2].ID != tab {
		t.Fatal("clear deleted a custom tab", counts, err)
	}
}

func TestRetentionLimitKeepsFavorites(t *testing.T) {
	s := openTest(t, t.TempDir())
	ctx := context.Background()
	if _, err := s.db.Exec(`WITH RECURSIVE ids(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM ids WHERE i<1002)
		INSERT INTO clips(id,content,kind,content_hash,created_at,last_used_at)
		SELECT i, 'value '||i,'text',i,?,?+i FROM ids`, time.Now().UnixMilli(), time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddToTab(ctx, FavoriteTab, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "history.limit", "1000"); err != nil {
		t.Fatal(err)
	}
	counts, err := s.TabCounts(ctx)
	if err != nil || counts[0].Count != 1000 || counts[1].Count != 1 {
		t.Fatal(counts, err)
	}
	for _, id := range []int64{2, 3} {
		if _, err = s.Clip(ctx, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatal("old unpinned clip remained", id, err)
		}
	}
	// A normal cleanup owns content-addressed attachments only.
	blobs := filepath.Join(s.dir, "blobs")
	if err := os.MkdirAll(blobs, 0700); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(blobs, strings.Repeat("a", 64)+".png")
	other := filepath.Join(blobs, "notes.txt")
	for _, name := range []string{other, orphan} {
		if err := os.WriteFile(name, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Clean(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan survived", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("removed unrelated file", err)
	}
}

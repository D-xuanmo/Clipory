package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
)

func TestChangeDatabaseEncryption(t *testing.T) {
	dir := t.TempDir()
	var created atomic.Bool
	keys := func(_ string, create bool) (string, error) {
		if create {
			created.Store(true)
		}
		if !created.Load() {
			return "", fmt.Errorf("missing key")
		}
		return strings.Repeat("4a", 32), nil
	}
	db, err := openProfile(dir, false, keys)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	ctx := context.Background()
	id, err := db.Capture(ctx, core.Sample{Text: "原始记录与全文检索"}, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AddToTab(ctx, FavoriteTab, id); err != nil {
		t.Fatal(err)
	}
	other, err := openProfile(dir, false, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SetEncrypted(ctx, true); err == nil {
		t.Fatal("rekey with another open profile")
	}
	if err = other.Close(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if err = db.SetEncrypted(ctx, want); err != nil {
			t.Fatal(err)
		}
		if db.Encrypted() != want {
			t.Fatal("wrong active format")
		}
		assertWAL(t, db)
		if got, err := db.Search(ctx, FavoriteTab, "全文检索", 10); err != nil || len(got) != 1 || got[0].ID != id {
			t.Fatal("connection was not switched live", got, err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		_, cipher, err := databaseFormat(db.connector.path)
		if err != nil || cipher != want {
			t.Fatalf("disk format: %v %v", cipher, err)
		}
		db, err = openProfile(dir, false, keys)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := db.Search(ctx, FavoriteTab, "全文检索", 10)
		if err != nil || len(hits) != 1 || hits[0].ID != id {
			t.Fatalf("reopened membership/search: %v, %v", hits, err)
		}
	}
}

func assertWAL(t *testing.T, db *Store) {
	t.Helper()
	var mode string
	if err := db.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal mode %s err=%v", mode, err)
	}
}

func TestFailedConversionAndInterruptedTemp(t *testing.T) {
	dir := t.TempDir()
	db, err := openProfile(dir, false, func(string, bool) (string, error) { return "invalid", nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id, err := db.Capture(ctx, core.Sample{Text: "keep on failure"}, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SetEncrypted(ctx, true); err == nil {
		t.Fatal("invalid key accepted")
	}
	assertWAL(t, db)
	if db.Encrypted() {
		t.Fatal("active format changed after failure")
	}
	if c, err := db.Clip(ctx, id); err != nil || c.Content != "keep on failure" {
		t.Fatal("original record lost", err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{conversionFile, conversionFile + "-journal", keyRefTemp, "user-notes.db"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte("interrupted operation"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	db = openTest(t, dir)
	for _, name := range []string{conversionFile, conversionFile + "-journal", keyRefTemp} {
		if _, err = os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale %s, err=%v", name, err)
		}
	}
	if _, err = os.Stat(filepath.Join(dir, "user-notes.db")); err != nil {
		t.Fatal("removed unrelated file", err)
	}
	if _, err = db.Clip(ctx, id); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentWritesDuringConversion(t *testing.T) {
	db, err := openProfile(t.TempDir(), false, func(string, bool) (string, error) { return strings.Repeat("bd", 32), nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for worker := 0; worker < 3; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 20; n++ {
				_, err := db.Capture(ctx, core.Sample{Text: fmt.Sprintf("worker %d item %d", worker, n)}, "", time.Now())
				if err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	for n := 0; n < 4; n++ {
		if err := db.SetEncrypted(ctx, n%2 == 0); err != nil {
			t.Error(err)
			break
		}
	}
	wg.Wait()
	counts, err := db.TabCounts(ctx)
	if err != nil || len(counts) == 0 || counts[0].Count != 60 {
		t.Fatal("concurrent capture lost records", counts, err)
	}
	assertWAL(t, db)
}

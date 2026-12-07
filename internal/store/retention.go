package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
)

type captureSettings struct {
	core.CapturePolicy
	limit, days int
	clearedAt   int64
}

func loadPolicy(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (captureSettings, error) {
	var p captureSettings
	var ignored string
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT value FROM settings WHERE key='privacy.paused'),
		(SELECT value FROM settings WHERE key='privacy.ignored_apps'),
		(SELECT value FROM settings WHERE key='history.attachments'),
		(SELECT value FROM settings WHERE key='ignore.max_bytes'),
		(SELECT value FROM settings WHERE key='history.days'),
		(SELECT value FROM settings WHERE key='history.limit'),
		(SELECT value FROM settings WHERE key='history.cleared_at')`).Scan(
		&p.Paused, &ignored, &p.SaveAttachments, &p.MaxBytes, &p.days, &p.limit, &p.clearedAt)
	for _, line := range strings.Split(ignored, "\n") {
		if entry := strings.TrimSpace(line); entry != "" {
			p.IgnoredApps = append(p.IgnoredApps, entry)
		}
	}
	return p, err
}

func (s *Store) CapturePolicy(ctx context.Context) (core.CapturePolicy, error) {
	p, err := loadPolicy(ctx, s.db)
	return p.CapturePolicy, err
}

func validatePolicySetting(key, value string) error {
	switch key {
	case "history.limit":
		if value != "0" && value != "1000" && value != "10000" {
			return errors.New("历史上限须为 1,000、10,000 或无限")
		}
	case "history.days":
		if value != "0" && value != "7" && value != "30" {
			return errors.New("历史保留时长须为 7 天、30 天或永久")
		}
	case "history.attachments", "privacy.paused":
		if value != "true" && value != "false" {
			return errors.New("无效的开关值")
		}
	case "ignore.max_bytes":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 256<<20 {
			return errors.New("单条大小须大于零，最多 256 MB")
		}
	case "ignore.passwords":
		if value != "true" {
			return errors.New("密码类内容始终不予记录")
		}
	}
	return nil
}

func prune(ctx context.Context, tx *sql.Tx, p captureSettings, at time.Time) (bool, error) {
	const unpinned = `deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM tab_items WHERE tab_id=2 AND clip_id=clips.id)`
	var removed int64
	exec := func(query string, args ...any) error {
		r, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		removed += n
		return err
	}
	if p.days > 0 {
		if err := exec("DELETE FROM clips WHERE last_used_at < ? AND "+unpinned, at.AddDate(0, 0, -p.days).UnixMilli()); err != nil {
			return false, err
		}
	}
	if p.limit > 0 {
		// Find the excess first: most captures need no sorting or joins.
		var excess int
		if err := tx.QueryRowContext(ctx, "SELECT count(*)-? FROM clips WHERE deleted_at IS NULL", p.limit).Scan(&excess); err != nil {
			return false, err
		}
		if excess > 0 {
			if err := exec("DELETE FROM clips WHERE id IN (SELECT id FROM clips WHERE "+unpinned+" ORDER BY last_used_at,id LIMIT ?)", excess); err != nil {
				return false, err
			}
		}
	}
	if removed > 0 {
		_, err := tx.ExecContext(ctx, "DELETE FROM tab_items WHERE NOT EXISTS (SELECT 1 FROM clips WHERE id=clip_id)")
		return true, err
	}
	return false, nil
}

func (s *Store) EnforceRetention(ctx context.Context, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	p, err := loadPolicy(ctx, tx)
	if err != nil {
		return err
	}
	removed, err := prune(ctx, tx, p, at)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if removed {
		return s.cleanBlobs(ctx)
	}
	return nil
}

// Clean reclaims tombstones, expired history and unreferenced attachments.
// It never follows file paths contained in clipboard file-list entries.
func (s *Store) Clean(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	p, err := loadPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if _, err = prune(ctx, tx, p, time.Now()); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM clips WHERE deleted_at IS NOT NULL"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.reclaim(ctx)
}

func (s *Store) ClearHistory(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM tab_items"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM clips"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE settings SET value=? WHERE key='history.cleared_at'", time.Now().UnixNano()); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.reclaim(ctx)
}

func (s *Store) reclaim(ctx context.Context) error {
	if err := s.cleanBlobs(ctx); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO clips_fts(clips_fts) VALUES('rebuild')"); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return err
	}
	var busy, pages, done int
	if err := s.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &pages, &done); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("历史已清理；仍有读写操作占用数据库，稍后重试以回收日志空间")
	}
	return nil
}

func (s *Store) cleanBlobs(ctx context.Context) error {
	// An immediate transaction excludes all writers, including another process.
	// Delete files only after the record-deletion transaction has committed.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT content FROM clips WHERE kind='image' AND deleted_at IS NULL
		UNION SELECT DISTINCT json_extract(meta_json,'$.filePreview') FROM clips
		WHERE deleted_at IS NULL AND CASE WHEN json_valid(meta_json) THEN json_type(meta_json,'$.filePreview')='text' END`)
	if err != nil {
		return err
	}
	referenced := map[string]bool{}
	for rows.Next() {
		var rel string
		if err = rows.Scan(&rel); err != nil {
			rows.Close()
			return err
		}
		referenced[rel] = true
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if err = rows.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, path := range []string{"blobs", "blobs/thumbs", "blobs/previews"} {
		// Never descend through a replaced asset directory, including a link
		// that leads outside the profile. OpenRoot also confines the removal.
		info, err := root.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("附件目录不是目录: %s", path)
		}
		entries, err := fs.ReadDir(root.FS(), path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.Type().IsRegular() {
				continue
			}
			if path == "blobs/previews" {
				if !isPreviewName(name) || referenced[path+"/"+name] {
					continue
				}
			} else if len(name) != 68 || (filepath.Ext(name) != ".png" && !(path == "blobs" && core.IsSVGFilename(name))) || referenced["blobs/"+name] {
				continue
			} else if _, err := hex.DecodeString(name[:64]); err != nil {
				continue
			}
			if err := root.Remove(filepath.Join(path, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return tx.Commit()
}

type DiskUsage struct {
	DatabaseBytes, AttachmentBytes int64
}

func (s *Store) Usage(ctx context.Context) (DiskUsage, error) {
	var u DiskUsage
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		st, err := os.Stat(filepath.Join(s.dir, "clipory.db"+suffix))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return u, err
		}
		u.DatabaseBytes += st.Size()
	}
	for _, sub := range []string{"blobs", "icons"} {
		err := filepath.WalkDir(filepath.Join(s.dir, sub), func(_ string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			u.AttachmentBytes += info.Size()
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return u, fmt.Errorf("统计 %s: %w", sub, err)
		}
	}
	return u, nil
}

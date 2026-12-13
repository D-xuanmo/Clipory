// Package store owns Clipory's local SQLite database.
package store

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"image/png"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/settings"
)

//go:embed schema.sql
var schema string

func (s *Store) migrate() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO tabs(id,name,builtin,position,created_at) VALUES(1,'剪切板',1,0,?),(2,'收藏',1,1,?)", time.Now().UnixMilli(), time.Now().UnixMilli()); err != nil {
			return err
		}
		if _, err = tx.Exec("PRAGMA user_version=1"); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("unsupported database version %d", version)
	}
	defaults := settings.Defaults()
	if version == 1 {
		// Older profiles collected without retention limits. Do not silently
		// remove their history the first time they open the new version.
		defaults["history.days"], defaults["history.limit"] = "0", "0"
		if runtime.GOOS == "darwin" {
			_, err = tx.Exec(`UPDATE settings SET value=? WHERE key='hotkey.toggle' AND value='Alt+Command+V'
				AND NOT EXISTS (SELECT 1 FROM settings WHERE key='history.limit')`, defaults["hotkey.toggle"])
			if err != nil {
				return err
			}
		}
	}
	for key, value := range defaults {
		if _, err = tx.Exec("INSERT OR IGNORE INTO settings(key,value) VALUES(?,?)", key, value); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`CREATE INDEX IF NOT EXISTS idx_clips_live_used ON clips(last_used_at,id) WHERE deleted_at IS NULL`); err != nil {
		return err
	}
	// Retention physically deletes old rows. Keep IDs stable even if the last
	// clip is removed while a preview or a second process still holds its ID.
	if _, err = tx.Exec(`INSERT OR IGNORE INTO settings(key,value)
		SELECT 'history.last_id',coalesce(max(id),0) FROM clips`); err != nil {
		return err
	}
	return tx.Commit()
}

// Capture serializes hash lookup and increment/insert in an immediate
// transaction so separate connections cannot both insert the first sample.
func (s *Store) Capture(ctx context.Context, sample core.Sample, iconKey string, at time.Time) (int64, error) {
	t := at.UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	policy, err := loadPolicy(ctx, tx)
	if err != nil {
		return 0, err
	}
	if at.UnixNano() <= policy.clearedAt && policy.clearedAt != 0 {
		return 0, nil
	}
	c, ok := policy.Prepare(sample)
	if !ok {
		return 0, nil
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM clips WHERE content_hash=? AND deleted_at IS NULL ORDER BY last_used_at DESC,id DESC LIMIT 1`, c.Hash).Scan(&id)
	switch {
	case err == nil:
		if c.SourceApp != "" || c.BundleID != "" {
			_, err = tx.ExecContext(ctx, "UPDATE clips SET last_used_at=max(last_used_at,?),use_count=use_count+1,source_app=?,source_bundle_id=?,icon_key=? WHERE id=?", t, c.SourceApp, c.BundleID, iconKey, id)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE clips SET last_used_at=max(last_used_at,?),use_count=use_count+1 WHERE id=?", t, id)
		}
	case errors.Is(err, sql.ErrNoRows):
		if c.Kind == "image" && len(sample.SVG) > 0 {
			c.Content, err = saveSVG(s.dir, sample.SVG)
			if err != nil {
				return 0, err
			}
		} else if c.Kind == "image" {
			c.Content, c.Meta, err = saveImage(s.dir, sample.PNG)
			if err != nil {
				return 0, err
			}
		}
		err = tx.QueryRowContext(ctx, `UPDATE settings SET value=1+max(CAST(value AS INTEGER),
			(SELECT coalesce(max(id),0) FROM clips)) WHERE key='history.last_id' RETURNING value`).Scan(&id)
		if err != nil {
			return 0, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO clips(id,content,kind,content_hash,byte_size,source_app,source_bundle_id,icon_key,meta_json,created_at,last_used_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, c.Content, c.Kind, c.Hash, c.Bytes, c.SourceApp, c.BundleID, iconKey, c.Meta, t, t)
	}
	if err != nil {
		return 0, err
	}
	fileImage := c.Kind == "files" && len(sample.Files) == 1 && core.IsImageFilename(sample.Files[0])
	if (fileImage || (c.Kind == "image" && len(sample.SVG) > 0)) && len(sample.PNG) > 0 && len(sample.PNG) <= policy.MaxBytes {
		if _, decodeErr := png.DecodeConfig(bytes.NewReader(sample.PNG)); decodeErr != nil {
			log.Printf("invalid clipboard image preview: %v", decodeErr)
		} else if err := s.saveFilePreview(ctx, tx, id, sample.PNG); err != nil {
			log.Printf("cache image preview for clip %d: %v", id, err)
		}
	}
	removed, err := prune(ctx, tx, policy, at)
	if err != nil {
		return 0, err
	}
	if removed {
		// A full history of protected favorites may evict the new record itself.
		var retained bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM clips WHERE id=?)", id).Scan(&retained); err != nil {
			return 0, err
		}
		if !retained {
			id = 0
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	if removed {
		return id, s.cleanBlobs(ctx)
	}
	return id, nil
}

const columns = `c.id,c.content,c.kind,c.content_hash,c.byte_size,coalesce(c.source_app,''),coalesce(c.source_bundle_id,''),coalesce(c.icon_key,''),coalesce(c.meta_json,''),c.is_secret,c.created_at,c.last_used_at,c.use_count`
const recentFirst = "ORDER BY c.last_used_at DESC,c.id DESC"

// Search treats input as literal text. FTS5's trigram tokenizer cannot
// index one or two runes; instr covers those queries without wildcard syntax.
func (s *Store) Search(ctx context.Context, tab int64, query string, limit int) ([]core.Clip, error) {
	q := "SELECT " + columns + " FROM clips c "
	var args []any
	if tab > 1 {
		q += "JOIN tab_items ti ON c.id=ti.clip_id AND ti.tab_id=? "
		args = append(args, tab)
	}
	predicate, values := match(query)
	q += predicate
	args = append(args, values...)
	q += recentFirst + " LIMIT ?"
	rows, err := s.db.QueryContext(ctx, q, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	clips := make([]core.Clip, 0)
	for rows.Next() {
		var c core.Clip
		if err = rows.Scan(&c.ID, &c.Content, &c.Kind, &c.Hash, &c.Bytes, &c.SourceApp, &c.BundleID, &c.IconKey, &c.Meta, &c.Secret, &c.CreatedAt, &c.LastUsedAt, &c.UseCount); err != nil {
			return nil, err
		}
		clips = append(clips, c)
	}
	return clips, rows.Err()
}
func (s *Store) DeleteClip(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE clips SET deleted_at=? WHERE id=? AND deleted_at IS NULL", time.Now().UnixMilli(), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM tab_items WHERE clip_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", key).Scan(&value)
	return value, err
}
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	if err := validatePolicySetting(key, value); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value); err != nil {
		return err
	}
	var removed bool
	if key == "history.days" || key == "history.limit" {
		policy, err := loadPolicy(ctx, tx)
		if err != nil {
			return err
		}
		removed, err = prune(ctx, tx, policy, time.Now())
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if removed {
		return s.cleanBlobs(ctx)
	}
	return nil
}

func match(query string) (string, []any) {
	var args []any
	q := "WHERE c.deleted_at IS NULL AND c.is_secret=0 "
	switch {
	case len([]rune(query)) >= 3:
		q += "AND (c.id IN (SELECT rowid FROM clips_fts WHERE clips_fts MATCH ?) OR instr(lower(c.source_app),lower(?))>0) "
		args = append(args, `"`+strings.ReplaceAll(query, `"`, `""`)+`"`, query)
	case query != "":
		q += "AND (instr(lower(c.content),lower(?))>0 OR instr(lower(c.source_app),lower(?))>0) "
		args = append(args, query, query)
	}
	return q, args
}

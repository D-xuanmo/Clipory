// Package store owns Clipory's local SQLite database.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/settings"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

type Store struct {
	db  *sql.DB
	dir string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(filepath.Join(dir, "clipory.db"))
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String()+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, dir: dir}
	if _, err = db.Exec("PRAGMA journal_mode=WAL"); err == nil {
		err = s.migrate()
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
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
		for k, v := range settings.Defaults() {
			if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?)", k, v); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("PRAGMA user_version=1"); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("unsupported database version %d", version)
	}
	return tx.Commit()
}

// Capture serializes hash lookup and increment/insert in an immediate
// transaction so separate connections cannot both insert the first sample.
func (s *Store) Capture(ctx context.Context, sample core.Sample, iconKey string, at time.Time) (int64, error) {
	c, ok := core.Prepare(sample)
	if !ok {
		return 0, nil
	}
	t := at.UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM clips WHERE content_hash=? AND deleted_at IS NULL AND last_used_at BETWEEN ? AND ? ORDER BY last_used_at DESC,id DESC LIMIT 1`, c.Hash, t-core.DedupWindow.Milliseconds(), t).Scan(&id)
	switch {
	case err == nil:
		_, err = tx.ExecContext(ctx, "UPDATE clips SET last_used_at=?,use_count=use_count+1 WHERE id=?", t, id)
	case errors.Is(err, sql.ErrNoRows):
		if c.Kind == "image" {
			c.Content, c.Meta, err = saveImage(s.dir, sample.PNG)
			if err != nil {
				return 0, err
			}
		}
		var r sql.Result
		r, err = tx.ExecContext(ctx, `INSERT INTO clips(content,kind,content_hash,byte_size,source_app,source_bundle_id,icon_key,meta_json,created_at,last_used_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, c.Content, c.Kind, c.Hash, c.Bytes, c.SourceApp, c.BundleID, iconKey, c.Meta, t, t)
		if err == nil {
			id, err = r.LastInsertId()
		}
	}
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

const columns = `c.id,c.content,c.kind,c.content_hash,c.byte_size,coalesce(c.source_app,''),coalesce(c.source_bundle_id,''),coalesce(c.icon_key,''),coalesce(c.meta_json,''),c.is_secret,c.created_at,c.last_used_at,c.use_count`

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
	q += "ORDER BY c.last_used_at DESC,c.id DESC LIMIT ?"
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
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

func match(query string) (string, []any) {
	var args []any
	q := "WHERE c.deleted_at IS NULL AND c.is_secret=0 "
	switch {
	case len([]rune(query)) >= 3:
		q += "AND c.id IN (SELECT rowid FROM clips_fts WHERE clips_fts MATCH ?) "
		args = append(args, `"`+strings.ReplaceAll(query, `"`, `""`)+`"`)
	case query != "":
		q += "AND instr(lower(c.content),lower(?))>0 "
		args = append(args, query)
	}
	return q, args
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/i18n"
)

type TabCount struct {
	Tab
	Count int
}

// TabCounts reads only metadata even when the history contains large payloads.
func (s *Store) TabCounts(ctx context.Context) ([]TabCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.name,CASE WHEN t.id=1 THEN
		(SELECT count(*) FROM clips WHERE deleted_at IS NULL AND is_secret=0)
		ELSE (SELECT count(*) FROM tab_items ti JOIN clips c ON c.id=ti.clip_id
		        WHERE ti.tab_id=t.id AND c.deleted_at IS NULL AND c.is_secret=0) END
		FROM tabs t ORDER BY t.position,t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []TabCount
	for rows.Next() {
		var t TabCount
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

func (s *Store) CreateTab(ctx context.Context, name string) (int64, error) {
	return s.saveTabName(ctx, 0, name)
}

func (s *Store) RenameTab(ctx context.Context, id int64, name string) error {
	if id < 3 {
		return errors.New(i18n.T("内置分区不能改名", "Built-in tabs cannot be renamed"))
	}
	_, err := s.saveTabName(ctx, id, name)
	return err
}

// The immediate transaction serializes name checks across connections, including
// databases created by M1 where duplicate names were previously allowed.
func (s *Store) saveTabName(ctx context.Context, id int64, name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errors.New(i18n.T("请输入分区名称", "Please enter a tab name"))
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tabs WHERE name=? COLLATE NOCASE AND id<>?)", name, id).Scan(&exists); err != nil {
		return 0, err
	}
	if exists {
		return 0, errors.New(i18n.T("分区名称已存在", "A tab with this name already exists"))
	}
	if id == 0 {
		r, err := tx.ExecContext(ctx, `INSERT INTO tabs(name,position,created_at) SELECT ?,COALESCE(MAX(position),0)+1,? FROM tabs`, name, time.Now().UnixMilli())
		if err != nil {
			return 0, err
		}
		id, err = r.LastInsertId()
		if err != nil {
			return 0, err
		}
	} else {
		r, err := tx.ExecContext(ctx, "UPDATE tabs SET name=? WHERE builtin=0 AND id=?", name, id)
		if err != nil {
			return 0, err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return 0, sql.ErrNoRows
		}
	}
	return id, tx.Commit()
}
func (s *Store) RemoveFromTab(ctx context.Context, tab, clip int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM tab_items WHERE tab_id=? AND clip_id=?", tab, clip)
	return err
}

func (s *Store) AddToTab(ctx context.Context, tab, clip int64) error {
	// Tab 1 is the live history and never stores memberships.
	if tab == 1 {
		return errors.New("history already contains every live clip")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var one int
	if err = tx.QueryRowContext(ctx, "SELECT 1 FROM tabs,clips WHERE tabs.id=? AND clips.id=? AND clips.deleted_at IS NULL", tab, clip).Scan(&one); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO tab_items(tab_id,clip_id,added_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", tab, clip, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) DeleteTab(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "DELETE FROM tabs WHERE id=? AND builtin=0", id)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM tab_items WHERE tab_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

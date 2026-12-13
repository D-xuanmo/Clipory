package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
)

const HistoryTab int64 = 1
const FavoriteTab int64 = 2

type Tab struct {
	ID    int64
	Name  string
	Count int
}
type Card struct {
	ID, LastUsed                      int64
	Kind, Excerpt, App, IconKey, Meta string
	CustomTitle                       string
	Bytes                             int
	Tabs                              map[int64]bool
}
type PanelHistory struct {
	Tabs  []Tab
	Cards map[int64][]*Card
}

// PanelHistory loads excerpts once. Memberships, counts and the strip all
// describe the same SQLite snapshot; full clipboard payloads stay on disk.
func (s *Store) PanelHistory(ctx context.Context, query string) (PanelHistory, error) {
	h := PanelHistory{Cards: make(map[int64][]*Card)}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return h, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT t.id,t.name,
 CASE WHEN t.id=? THEN (SELECT count(*) FROM clips WHERE deleted_at IS NULL AND is_secret=0)
 ELSE (SELECT count(*) FROM tab_items i JOIN clips c ON c.id=i.clip_id
 WHERE i.tab_id=t.id AND c.deleted_at IS NULL AND c.is_secret=0) END
 FROM tabs t ORDER BY t.position,t.id`, HistoryTab)
	if err != nil {
		return h, err
	}
	for rows.Next() {
		var t Tab
		if err = rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			rows.Close()
			return h, err
		}
		h.Tabs = append(h.Tabs, t)
	}
	if err = rows.Close(); err != nil {
		return h, err
	}
	if err = rows.Err(); err != nil {
		return h, err
	}
	predicate, args := match(query)
	rows, err = tx.QueryContext(ctx, `SELECT c.id,c.last_used_at,c.kind,substr(c.content,1,512),coalesce(c.source_app,''),coalesce(c.icon_key,''),coalesce(c.meta_json,''),c.byte_size,
 coalesce(CASE WHEN json_valid(c.meta_json) THEN c.meta_json->>'title' END,'')
 FROM clips c `+predicate+recentFirst, args...)
	if err != nil {
		return h, err
	}
	byID := make(map[int64]*Card)
	for rows.Next() {
		c := new(Card)
		if err = rows.Scan(&c.ID, &c.LastUsed, &c.Kind, &c.Excerpt, &c.App, &c.IconKey, &c.Meta, &c.Bytes, &c.CustomTitle); err != nil {
			rows.Close()
			return h, err
		}
		h.Cards[HistoryTab] = append(h.Cards[HistoryTab], c)
		byID[c.ID] = c
	}
	if err = rows.Close(); err != nil {
		return h, err
	}
	if err = rows.Err(); err != nil {
		return h, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT tab_id,clip_id FROM tab_items")
	if err != nil {
		return h, err
	}
	for rows.Next() {
		var tab, id int64
		if err = rows.Scan(&tab, &id); err != nil {
			rows.Close()
			return h, err
		}
		if c := byID[id]; c != nil {
			if c.Tabs == nil {
				c.Tabs = map[int64]bool{}
			}
			c.Tabs[tab] = true
		}
	}
	if err = rows.Close(); err != nil {
		return h, err
	}
	if err = rows.Err(); err != nil {
		return h, err
	}
	for _, c := range h.Cards[HistoryTab] {
		for tab := range c.Tabs {
			h.Cards[tab] = append(h.Cards[tab], c)
		}
	}
	return h, tx.Commit()
}

func (s *Store) SetCardTitle(ctx context.Context, id int64, title string) error {
	// A null in the merge patch removes the override and preserves other metadata.
	result, err := s.db.ExecContext(ctx, `UPDATE clips SET meta_json=json_patch(coalesce(nullif(meta_json,''),'{}'),json_object('title',nullif(?,'')))
		WHERE id=? AND deleted_at IS NULL AND is_secret=0`, strings.TrimSpace(title), id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) Clip(ctx context.Context, id int64) (core.Clip, error) {
	var c core.Clip
	err := s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM clips c WHERE id=? AND deleted_at IS NULL AND is_secret=0", id).Scan(&c.ID, &c.Content, &c.Kind, &c.Hash, &c.Bytes, &c.SourceApp, &c.BundleID, &c.IconKey, &c.Meta, &c.Secret, &c.CreatedAt, &c.LastUsedAt, &c.UseCount)
	return c, err
}

// TouchClip moves an existing clip to the front of recent history when reused
// from the panel.
func (s *Store) TouchClip(ctx context.Context, id int64, at time.Time) error {
	t := at.UnixMilli()
	_, err := s.db.ExecContext(ctx, `UPDATE clips
		SET last_used_at=max(?,coalesce((SELECT max(last_used_at)+1 FROM clips WHERE deleted_at IS NULL AND id<>?),?)),
		    use_count=use_count+1
		WHERE id=? AND deleted_at IS NULL AND is_secret=0`, t, id, t, id)
	return err
}

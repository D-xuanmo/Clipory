package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/platform"
)

func isPreviewName(name string) bool {
	digest := strings.TrimSuffix(name, path.Ext(name))
	if len(digest) != sha256.Size*2 || !core.IsImageFilename(name) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func FilePreview(meta string) string {
	var m struct{ FilePreview string }
	if json.Unmarshal([]byte(meta), &m) == nil && m.FilePreview == "blobs/previews/"+path.Base(m.FilePreview) && isPreviewName(path.Base(m.FilePreview)) {
		return m.FilePreview
	}
	return ""
}

func (s *Store) saveFilePreview(ctx context.Context, tx *sql.Tx, id int64, data []byte) error {
	rel := fmt.Sprintf("blobs/previews/%x.png", sha256.Sum256(data))
	if err := platform.CacheFile(filepath.Join(s.dir, rel), data); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE clips SET meta_json=json_set(coalesce(nullif(meta_json,''),'{}'),'$.filePreview',?)
		WHERE id=? AND kind IN ('files','image') AND deleted_at IS NULL AND is_secret=0`, rel, id)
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

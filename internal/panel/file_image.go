package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func looksLikePath(s string) bool {
	return filepath.IsAbs(s) || strings.HasPrefix(s, "file://")
}

func localImagePath(kind, content string) string {
	path := content
	if kind == "files" {
		var files []string
		if json.Unmarshal([]byte(content), &files) != nil || len(files) != 1 {
			return ""
		}
		path = files[0]
	} else {
		path = strings.TrimSpace(path)
		if strings.HasPrefix(path, "file://") {
			data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.URIList, []byte(path))))
			files, err := data.Files()
			if err != nil || len(files) != 1 || strings.ContainsAny(path, "\r\n") {
				return ""
			}
			path = files[0]
		}
	}
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") || strings.ContainsRune(path, 0) {
		return ""
	}
	if core.IsImageFilename(path) {
		return path
	}
	return ""
}

// A visible card owns its thumbnail. Scrolling it away cancels queued work
// and releases the decoded pixels. Files on disk may change between visits.
type fileThumbnail struct {
	cancel context.CancelFunc
	result atomic.Pointer[fileImageResult]
}

type fileImageResult struct {
	bitmap  *ui.Bitmap
	message string
}

func (t *fileThumbnail) Close() error {
	t.cancel()
	return nil
}

var fileDecoders = make(chan struct{}, 2)

func (p *Panel) fileImage(c *ui.Context, area ui.Element, card *store.Card, content string, preview bool) *fileImageResult {
	if card.Kind != "files" && (card.Kind != "text" || !looksLikePath(strings.TrimSpace(content))) {
		return nil
	}
	truncated := !preview && card.Bytes > len(content)
	path := localImagePath(card.Kind, content)
	cached := store.FilePreview(card.Meta)
	if !truncated && path == "" && cached == "" {
		return nil
	}
	side := 2 * d.CardWidth
	if preview {
		side = 2 * d.PreviewWidth
	}
	id, kind := card.ID, card.Kind
	thumb := ui.Local(area, struct {
		id     int64
		cached string
	}{id, cached}, func() *fileThumbnail {
		work, cancel := context.WithCancel(context.Background())
		t := &fileThumbnail{cancel: cancel}
		services := c.Services()
		go func() {
			select {
			case fileDecoders <- struct{}{}:
				defer func() { <-fileDecoders }()
			case <-work.Done():
				return
			}
			if work.Err() != nil {
				return
			}
			if cached != "" {
				bitmap, err := readFileThumbnail(filepath.Join(p.dir, cached), side)
				if err == nil {
					if work.Err() == nil {
						t.result.Store(&fileImageResult{bitmap: bitmap})
						services.Invalidate()
					}
					return
				}
				log.Printf("read cached preview for clip %d: %v", id, err)
			}
			if truncated {
				record, err := p.db.Clip(work, id)
				if err != nil {
					if work.Err() == nil {
						log.Printf("read clip %d for thumbnail: %v", id, err)
					}
					return
				}
				path = localImagePath(kind, record.Content)
			}
			if path == "" {
				return
			}
			bitmap, err := readFileThumbnail(path, side)
			if work.Err() != nil {
				return
			}
			result := &fileImageResult{bitmap: bitmap}
			if err != nil {
				log.Printf("display image file %s: %v", filepath.Base(path), err)
				switch {
				case errors.Is(err, os.ErrPermission):
					result.message = "没有权限读取原图"
				case errors.Is(err, os.ErrNotExist):
					result.message = "找不到原图"
				default:
					result.message = "无法读取原图"
				}
			}
			t.result.Store(result)
			services.Invalidate()
		}()
		return t
	})
	return (*thumb).result.Load()
}

func readFileThumbnail(path string, side int) (*ui.Bitmap, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular image file")
	}
	return loadFileBitmap(path, side)
}

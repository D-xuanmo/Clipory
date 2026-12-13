package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/i18n"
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
	image   ui.ImageSource
	message string
}

// Prefer the vector original over a raster supplied by the clipboard. Other
// files use the captured snapshot first, as their contents may have changed.
func imagePaths(dir, original, cached string, stored bool) []string {
	if cached == "" {
		return []string{original}
	}
	saved := filepath.Join(dir, cached)
	if stored || core.IsSVGFilename(original) {
		return []string{original, saved}
	}
	return []string{saved, original}
}

func (t *fileThumbnail) Close() error {
	t.cancel()
	return nil
}

var fileDecoders = make(chan struct{}, 2)

func (p *Panel) fileImage(c *ui.Context, area ui.Element, card *store.Card, content string, preview bool) *fileImageResult {
	side := d.BitmapOversample * d.CardWidth
	if preview {
		side = d.BitmapOversample * d.PreviewWidth
	}
	return p.fileImageSized(c, area, card, content, preview, side)
}

func (p *Panel) fileImageSized(c *ui.Context, area ui.Element, card *store.Card, content string, preview bool, side int) *fileImageResult {
	stored := card.Kind == "image"
	if !stored && card.Kind != "files" && (card.Kind != "text" || !looksLikePath(strings.TrimSpace(content))) {
		return nil
	}
	truncated := !stored && !preview && card.Bytes > len(content)
	path := localImagePath(card.Kind, content)
	cached := store.FilePreview(card.Meta)
	if stored {
		if !filepath.IsLocal(content) {
			return &fileImageResult{message: i18n.T("无效的图片存储路径", "Invalid image storage path")}
		}
		path = filepath.Join(p.dir, content)
		if cached == "" {
			var meta struct{ Thumbnail string }
			if json.Unmarshal([]byte(card.Meta), &meta) == nil && filepath.IsLocal(meta.Thumbnail) {
				cached = meta.Thumbnail
			}
		}
	}
	if !truncated && path == "" && cached == "" {
		return nil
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
			if truncated {
				record, err := p.db.Clip(work, id)
				if err != nil {
					if work.Err() == nil {
						log.Printf("read clip %d for thumbnail: %v", id, err)
					}
					return
				}
				content = record.Content
				path = localImagePath(kind, content)
			}
			var result fileImageResult
			var err error
			for _, candidate := range imagePaths(p.dir, path, cached, stored) {
				if candidate == "" || work.Err() != nil {
					continue
				}
				result.image, err = readFileThumbnail(candidate, side)
				if err == nil {
					break
				}
				log.Printf("display image file %s: %v", filepath.Base(candidate), err)
			}
			if err != nil {
				result.image = nil
				switch {
				case errors.Is(err, os.ErrPermission):
					result.message = i18n.T("没有权限读取原图", "No permission to read original image")
				case errors.Is(err, os.ErrNotExist):
					result.message = i18n.T("找不到原图", "Original image not found")
				default:
					result.message = i18n.T("无法读取原图", "Unable to read original image")
				}
			}
			if work.Err() != nil || (result.image == nil && result.message == "") {
				return
			}
			t.result.Store(&result)
			services.Invalidate()
		}()
		return t
	})
	return (*thumb).result.Load()
}

func readFileThumbnail(path string, side int) (ui.ImageSource, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular image file")
	}
	if core.IsSVGFilename(path) {
		const maxSVGBytes = 64 << 20
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxSVGBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxSVGBytes {
			return nil, errors.New("SVG exceeds preview size limit")
		}
		return ui.ParseSVG(data)
	}
	return loadFileBitmap(path, side)
}

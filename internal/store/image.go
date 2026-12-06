package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/D-xuanmo/Clipory/internal/platform"
	"golang.org/x/image/draw"
	"image"
	"image/png"
	"path/filepath"
)

func saveImage(dir string, data []byte) (string, string, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	// A small PNG can expand into gigabytes. Bound the decoder's pixel allocation.
	if int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
		return "", "", errors.New("PNG exceeds 64 megapixels for thumbnail decoding")
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	name := fmt.Sprintf("%x.png", sha256.Sum256(data))
	path, thumb := "blobs/"+name, "blobs/thumbs/"+name
	const edge = 232
	scale := min(1.0, float64(edge)/float64(max(cfg.Width, cfg.Height)))
	dst := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err = png.Encode(&buf, dst); err != nil {
		return "", "", err
	}
	if err = platform.CacheFile(filepath.Join(dir, path), data); err != nil {
		return "", "", err
	}
	if err = platform.CacheFile(filepath.Join(dir, thumb), buf.Bytes()); err != nil {
		return "", "", err
	}
	meta, err := json.Marshal(struct {
		Thumbnail string `json:"thumbnail"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	}{thumb, cfg.Width, cfg.Height})
	return path, string(meta), err
}

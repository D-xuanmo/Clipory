package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"path/filepath"

	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func saveSVG(dir string, data []byte) (string, error) {
	if _, err := ui.ParseSVG(data); err != nil {
		return "", err
	}
	path := fmt.Sprintf("blobs/%x.svg", sha256.Sum256(data))
	return path, platform.CacheFile(filepath.Join(dir, path), data)
}

func saveImage(dir string, data []byte) (string, string, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	name := fmt.Sprintf("%x.png", sha256.Sum256(data))
	path, thumb := "blobs/"+name, "blobs/thumbs/"+name
	const edge = 232
	scale := min(1.0, float64(edge)/float64(max(cfg.Width, cfg.Height)))
	width, height := max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))
	var preview []byte
	if int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
		preview, err = largeThumbnail(data, width, height)
	} else {
		preview, err = smallThumbnail(data, width, height)
	}
	if err != nil {
		return "", "", err
	}
	if err = platform.CacheFile(filepath.Join(dir, path), data); err != nil {
		return "", "", err
	}
	if err = platform.CacheFile(filepath.Join(dir, thumb), preview); err != nil {
		return "", "", err
	}
	meta, err := json.Marshal(struct {
		Thumbnail string `json:"thumbnail"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	}{thumb, cfg.Width, cfg.Height})
	return path, string(meta), err
}

func smallThumbnail(data []byte, width, height int) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err = png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

package clipboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func (m *Monitor) WriteText(text string) error {
	return m.WriteClip("", core.Clip{Kind: "text", Content: text})
}

func (m *Monitor) WriteClip(dir string, c core.Clip) error {
	data, err := writebackData(dir, c)
	if err != nil {
		return err
	}
	m.writing = true
	defer func() { m.writing = false }()
	if err := mygo.Clipboard.Write(data); err != nil {
		return err
	}
	if err := mygo.Clipboard.Flush(); err != nil {
		return err
	}
	seq, err := sequence()
	if err != nil {
		return err
	}
	m.own, m.hasOwn = seq, true
	return nil
}

func writebackData(dir string, c core.Clip) (transfer.Data, error) {
	mark := transfer.Bytes(writebackFormat, []byte{1})
	switch c.Kind {
	case "files":
		return fileWritebackData(dir, c, mark)
	case "image":
		if !filepath.IsLocal(c.Content) {
			return transfer.Data{}, errors.New("invalid image path")
		}
		path := filepath.Join(dir, c.Content)
		raw, err := os.ReadFile(path)
		if err != nil {
			return transfer.Data{}, err
		}
		if !core.IsSVGFilename(c.Content) {
			return transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw), mark)), nil
		}
		reps := []transfer.Representation{transfer.Bytes(svgFormat, raw)}
		pixels, err := savedPNG(dir, c)
		if len(pixels) == 0 || err != nil {
			pixels, err = rasterizeSVG(path, raw)
		}
		if err == nil {
			reps = append(reps, transfer.Bytes(transfer.PNG, pixels))
		} else {
			log.Printf("clip %d: cannot provide PNG alongside SVG: %v", c.ID, err)
		}
		return transfer.New(transfer.NewItem(append(reps, mark)...)), nil
	default:
		return transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(c.Content)), mark)), nil
	}
}

func savedPNG(dir string, c core.Clip) ([]byte, error) {
	if cached := store.FilePreview(c.Meta); cached != "" {
		return os.ReadFile(filepath.Join(dir, cached))
	}
	return nil, nil
}

func fileWritebackData(dir string, c core.Clip, mark transfer.Representation) (transfer.Data, error) {
	var files []string
	if err := json.Unmarshal([]byte(c.Content), &files); err != nil {
		return transfer.Data{}, err
	}
	data, err := transfer.FileData(files...)
	if err != nil {
		return transfer.Data{}, err
	}
	items := data.Items()
	if len(items) == 0 {
		return transfer.Data{}, errors.New("empty clipboard file list")
	}
	var reps []transfer.Representation
	if len(files) == 1 && core.IsImageFilename(files[0]) {
		pixels, keepFile, err := imageFilePixels(dir, c, files[0])
		if err != nil {
			return transfer.Data{}, err
		}
		if len(pixels) > 0 {
			reps = append(reps, transfer.Bytes(transfer.PNG, pixels))
		}
		if !keepFile {
			return transfer.New(transfer.NewItem(append(reps, mark)...)), nil
		}
	}
	// Keep all file URLs in order, with alternate formats on the same item.
	for _, format := range items[0].Formats() {
		b, err := items[0].Read(format)
		if err != nil {
			return transfer.Data{}, err
		}
		reps = append(reps, transfer.Bytes(format, b))
	}
	items[0] = transfer.NewItem(append(reps, mark)...)
	return transfer.New(items...), nil
}

// A receiver may choose a dead file URL over valid pixels. Only offer the
// saved image when its original is gone or inaccessible.
func imageFilePixels(dir string, c core.Clip, path string) (pixels []byte, keepFile bool, err error) {
	pixels, cacheErr := savedPNG(dir, c)
	if strings.HasPrefix(filepath.ToSlash(path), "//") {
		// Copy the original network reference without opening a remote share.
		return pixels, true, cacheErr
	}
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		return pixels, len(pixels) == 0, cacheErr
	}
	if err == nil && len(pixels) > 0 {
		// Sandboxed files may allow stat but deny open.
		var f *os.File
		if f, err = os.Open(path); err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		if len(pixels) > 0 {
			return pixels, false, nil
		}
		return nil, false, fmt.Errorf("无法读取原图：%w", errors.Join(err, cacheErr))
	}
	if len(pixels) == 0 {
		pixels, err = imageFilePNG(path, info.Size())
		if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
			return nil, false, fmt.Errorf("无法读取原图：%w", errors.Join(err, cacheErr))
		}
		if err != nil {
			// The file is still usable by applications that accept files.
			log.Printf("clip %d: cannot provide pixels alongside the original file: %v", c.ID, errors.Join(err, cacheErr))
		}
	}
	return pixels, true, nil
}

const maxBitmapEdge = 4096
const maxBitmapPixels = maxBitmapEdge * maxBitmapEdge

func imageFilePNG(path string, size int64) ([]byte, error) {
	const maxBytes = 64 << 20
	isSVG := core.IsSVGFilename(path)
	if !isSVG && (!strings.EqualFold(filepath.Ext(path), ".png") || size > maxBytes) {
		return fileBitmapPNG(path)
	}
	if size > maxBytes {
		return nil, errors.New("image exceeds clipboard size limit")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBytes {
		return nil, errors.New("image exceeds clipboard size limit")
	}
	if isSVG {
		return rasterizeSVG(path, raw)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width > maxBitmapPixels/cfg.Height {
		return fileBitmapPNG(path)
	}
	return raw, nil
}

func rasterizeSVG(path string, raw []byte) ([]byte, error) {
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		return nil, err
	}
	if len(svg.Unsupported()) > 0 {
		// Use the platform decoder for features the panel renderer omits.
		return fileBitmapPNG(path)
	}
	w, h := svg.Size()
	if !(w > 0 && h > 0) || math.IsInf(float64(max(w, h)), 0) {
		return nil, errors.New("无效的 SVG 尺寸")
	}
	// Bound the optional bitmap allocation independently of the vector's dimensions.
	scale := min(1.0, maxBitmapEdge/float64(max(w, h)))
	width := max(1, int(math.Round(float64(w)*scale)))
	height := max(1, int(math.Round(float64(h)*scale)))
	var out bytes.Buffer
	err = png.Encode(&out, svg.Image(width, height, nil))
	return out.Bytes(), err
}

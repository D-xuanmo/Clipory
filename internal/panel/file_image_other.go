//go:build !darwin

package panel

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/tiff"
)

func loadFileBitmap(path string, side int) (*ui.Bitmap, error) {
	const maxBytes = 64 << 20
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("image file exceeds preview size limit")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return nil, errors.New("image exceeds preview pixel limit")
	}
	return ui.DecodeBitmapScaled(data, side)
}

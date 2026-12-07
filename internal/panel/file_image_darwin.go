package panel

import (
	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/egoist/mygo/ui"
)

func loadFileBitmap(path string, side int) (*ui.Bitmap, error) {
	png, err := platform.FileThumbnailPNG(path, side)
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(png, side)
}

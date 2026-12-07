package clipboard

import "github.com/D-xuanmo/Clipory/internal/platform"

func fileBitmapPNG(path string) ([]byte, error) {
	return platform.FileThumbnailPNG(path, maxBitmapEdge)
}

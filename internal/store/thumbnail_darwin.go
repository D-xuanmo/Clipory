package store

import "github.com/D-xuanmo/Clipory/internal/platform"

func largeThumbnail(data []byte, width, height int) ([]byte, error) {
	return platform.ThumbnailPNG(data, max(width, height))
}

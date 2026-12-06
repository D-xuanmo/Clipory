package iconcache

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/egoist/mygo"
	"os"
	"path/filepath"
)

// ForApp gets the native file-manager icon for the owning application.
func ForApp(dir, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	key := fmt.Sprintf("%x.png", sha256.Sum256([]byte(path)))
	file := filepath.Join(dir, "icons", key)
	if _, err := os.Stat(file); err == nil {
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	data, err := mygo.Shell.FileIcon(path, 32)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("system returned an empty application icon")
	}
	if err = platform.CacheFile(file, data); err != nil {
		return "", err
	}
	return key, nil
}

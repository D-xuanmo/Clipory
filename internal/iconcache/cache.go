package iconcache

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
)

// ForApp only asks the sampled application for its icon on a cache miss.
func ForApp(dir string, src core.Source, runningIcon func() ([]byte, error)) (string, error) {
	identity := src.Path
	if src.BundleID != "" {
		identity = "bundle:" + src.BundleID
	}
	hash := sha256.Sum256([]byte(identity))
	key := fmt.Sprintf("%x-%d.png", hash, ui.SourceIconPixels)
	if identity != "" {
		candidates := []string{key}
		if runningIcon == nil && src.Path == "" {
			// An uninstalled app may only have an icon cached by an earlier build.
			candidates = append(candidates, fmt.Sprintf("%x-80.png", hash), fmt.Sprintf("%x-40.png", hash), fmt.Sprintf("%x.png", hash))
		}
		for _, candidate := range candidates {
			if _, err := os.Stat(filepath.Join(dir, "icons", candidate)); err == nil {
				return candidate, nil
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	if runningIcon == nil && src.Path == "" {
		return "", nil
	}
	var data []byte
	var err error
	if runningIcon != nil {
		data, err = runningIcon()
	}
	if err == nil && len(data) == 0 && src.Path != "" {
		data, err = mygo.Shell.FileIcon(src.Path, ui.SourceIconPixels)
	}
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("system returned an empty application icon")
	}
	if identity == "" {
		key = fmt.Sprintf("%x.png", sha256.Sum256(data))
	}
	if err = platform.CacheFile(filepath.Join(dir, "icons", key), data); err != nil {
		return "", err
	}
	return key, nil
}

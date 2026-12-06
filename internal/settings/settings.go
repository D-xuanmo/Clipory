// Package settings owns the initial values of the SQLite settings KV.
package settings

import (
	"runtime"
	"strconv"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/ui"
)

func Defaults() map[string]string {
	shortcut := ui.MacShortcut
	if runtime.GOOS == "windows" {
		shortcut = ui.WindowsShortcut
	}
	return map[string]string{
		"appearance.theme":        ui.DefaultTheme,
		"appearance.panel_height": strconv.Itoa(ui.PanelHeight),
		"general.hide_on_blur":    "true",
		"hotkey.toggle":           shortcut,
		"ignore.passwords":        "true",
		"ignore.max_bytes":        strconv.Itoa(core.MaxBytes),
	}
}

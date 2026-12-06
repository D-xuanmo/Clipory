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
		"appearance.card_width":   strconv.Itoa(ui.CardWidth),
		"appearance.show_source":  "true",
		"appearance.vibrancy":     "true",
		"general.enter_action":    "paste",
		"general.position":        "bottom",
		"hotkey.toggle":           shortcut,
		"ignore.passwords":        "true",
		"ignore.max_bytes":        strconv.Itoa(core.MaxBytes),
		"history.limit":           "10000",
		"history.days":            "30",
		"history.attachments":     "true",
		"history.cleared_at":      "0",
		"privacy.paused":          "false",
		"privacy.ignored_apps":    "",
		"onboarding.seen":         "false",
	}
}

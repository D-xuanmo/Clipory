package preferences

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/settings"
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const ignoredAppsKey = "privacy.ignored_apps"
const ignoredAppIconSize = 24

type ignoredAppDisplay struct {
	name string
	icon *ui.Bitmap
}

func loadIgnoredAppDisplay(entry string) ignoredAppDisplay {
	name, path := resolveIgnoredApp(entry)
	app := ignoredAppDisplay{name: name}
	if path == "" {
		return app
	}
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			log.Printf("Clipory settings: locate icon for %q: %v", name, err)
		}
		return app
	}
	const pixels = ignoredAppIconSize * design.BitmapOversample
	data, err := mygo.Shell.FileIcon(path, pixels)
	if err == nil {
		app.icon, err = ui.DecodeBitmapScaled(data, pixels)
	}
	if err != nil {
		log.Printf("Clipory settings: load icon for %q: %v", name, err)
	}
	return app
}

func (w *Window) ignoredApplications(c *ui.Context) {
	settingRow(c.Key("ignoredApps")).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "应用过滤").Role(ui.RoleHeading).Level(2).FontSize(15).FontWeight(600)
			ui.Text(c, "添加后，来自该应用或来源不明的复制内容都会被忽略。").FontSize(13).TextColor(ui.Hex(palette(c).Text2))
		})
		if ui.Button(c, "添加应用…").Clicked() {
			w.chooseIgnoredApps()
		}
	})
	entries := settings.ParseIgnoredApps(w.values[ignoredAppsKey])
	for i, entry := range entries {
		app, ok := w.ignoredAppDetails[entry]
		if !ok {
			app = loadIgnoredAppDisplay(entry)
			w.ignoredAppDetails[entry] = app
		}
		remove := false
		settingRow(c.Key(i)).Children(func() {
			if app.icon != nil {
				ui.Image(c, app.icon).Size(ignoredAppIconSize, ignoredAppIconSize).Shrink(0).Label(app.name + "图标")
			} else {
				ui.Box(c).Size(ignoredAppIconSize, ignoredAppIconSize).Shrink(0).AccessHidden(true)
			}
			ui.Text(c, app.name).FontSize(14).Grow(1).MinWidth(0).Tooltip(entry)
			remove = ui.Button(c, "移除").Label("移除 " + app.name).Clicked()
		})
		if remove {
			w.save(ignoredAppsKey, strings.Join(slices.Delete(entries, i, i+1), "\n"))
			delete(w.ignoredAppDetails, entry)
			break
		}
	}
}

func (w *Window) addIgnoredApps(paths []string) {
	entries := settings.ParseIgnoredApps(w.values[ignoredAppsKey])
	previous := len(entries)
	for _, path := range paths {
		id := ignoredAppID(path)
		source := core.Source{BundleID: id, Path: path, App: appFileName(path)}
		if source.MatchesIgnoredApps(entries) {
			continue
		}
		entry := id
		if entry == "" {
			entry = path
		}
		if strings.ContainsAny(entry, "\r\n") || strings.TrimSpace(entry) != entry {
			w.fail(fmt.Errorf("无法保存应用 %q，应用标识包含不支持的空白字符", source.App))
			return
		}
		entries = append(entries, entry)
		if id != "" {
			// The selected bundle can live outside Launch Services' known paths.
			w.ignoredAppDetails[entry] = loadIgnoredAppDisplay(path)
		}
	}
	if len(entries) > previous {
		w.save(ignoredAppsKey, strings.Join(entries, "\n"))
	}
}

func appFileName(path string) string {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, ".app") || strings.EqualFold(ext, ".exe") {
		return strings.TrimSuffix(name, ext)
	}
	return name
}

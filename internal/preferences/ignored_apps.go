package preferences

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/i18n"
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

func (w *Window) ignoredApplications(c *ui.Context, pal prefsPalette) {
	entries := settings.ParseIgnoredApps(w.values[ignoredAppsKey])
	settingRow(c, pal, i18n.T("已过滤应用", "Filtered Apps"), "", func() {
		if len(entries) > 0 {
			pillBadge(c, i18n.Tf("%d 个", "%d", len(entries)), pal.subtle, pal.text2)
		}
		if actionButton(c, pal, "addIgnoredApp", i18n.T("添加应用…", "Add Apps…"), btnSecondary).Clicked() {
			w.chooseIgnoredApps()
		}
	})
	for i, entry := range entries {
		app, ok := w.ignoredAppDetails[entry]
		if !ok {
			app = loadIgnoredAppDisplay(entry)
			w.ignoredAppDetails[entry] = app
		}
		rowDivider(c, pal)
		remove := false
		ui.Row(c.Key(i)).FillWidth().MinHeight(42).Padding(7, 0).AlignItems(ui.Center).Gap(10).Children(func() {
			if app.icon != nil {
				ui.Image(c, app.icon).Size(ignoredAppIconSize, ignoredAppIconSize).Radius(5).Clip().Shrink(0).Label(i18n.Tf("%s图标", "%s icon", app.name))
			} else {
				ui.Box(c).Size(ignoredAppIconSize, ignoredAppIconSize).Radius(5).Background(pal.subtle).Shrink(0).AccessHidden(true)
			}
			ui.Text(c, app.name).FontSize(13).FontWeight(500).TextColor(pal.text).Grow(1).MinWidth(0).Tooltip(entry)
			remove = actionButton(c, pal, "removeApp", i18n.T("移除", "Remove"), btnDestructive).Label(i18n.Tf("移除 %s", "Remove %s", app.name)).Clicked()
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
			w.fail(fmt.Errorf(i18n.T("无法保存应用 %q，应用标识包含不支持的空白字符", "Cannot save app %q: identifier contains unsupported whitespace"), source.App))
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

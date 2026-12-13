//go:build !darwin

package preferences

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/egoist/mygo"
)

func (w *Window) chooseIgnoredApps() {
	opts := mygo.OpenDialogOptions{Parent: w.native, Title: i18n.T("选择要忽略的应用", "Select Apps to Ignore"), ButtonLabel: i18n.T("添加", "Add"), Multiple: true}
	if runtime.GOOS == "windows" {
		opts.DefaultPath = os.Getenv("ProgramFiles")
		opts.Filters = []mygo.FileFilter{{Name: i18n.T("应用程序", "Applications"), Extensions: []string{"exe"}}}
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		w.fail(err)
		return
	}
	w.addIgnoredApps(paths)
}

func ignoredAppID(string) string { return "" }

func resolveIgnoredApp(entry string) (name, appPath string) {
	if filepath.IsAbs(entry) {
		return appFileName(entry), entry
	}
	return appFileName(entry), ""
}

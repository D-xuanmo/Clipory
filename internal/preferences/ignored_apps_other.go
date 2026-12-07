//go:build !darwin

package preferences

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

func (w *Window) chooseIgnoredApps() {
	opts := mygo.OpenDialogOptions{Parent: w.native, Title: "选择要忽略的应用", ButtonLabel: "添加", Multiple: true}
	if runtime.GOOS == "windows" {
		opts.DefaultPath = os.Getenv("ProgramFiles")
		opts.Filters = []mygo.FileFilter{{Name: "应用程序", Extensions: []string{"exe"}}}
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

package preferences

import (
	"errors"
	"path/filepath"

	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// Looking up the "app" extension can resolve to com.apple.application-file,
// which excludes the application bundles installed in /Applications.
func applicationBundleType() objc.ID {
	return objc.ID(objc.GetClass("UTType")).Send(objc.RegisterName("typeWithIdentifier:"), appString("com.apple.application-bundle"))
}

func (w *Window) chooseIgnoredApps() {
	sel := objc.RegisterName
	bundleType := applicationBundleType()
	panel := objc.ID(objc.GetClass("NSOpenPanel")).Send(sel("openPanel"))
	if panel == 0 || bundleType == 0 {
		w.fail(errors.New(i18n.T("无法打开系统应用选择器", "Unable to open the system app picker")))
		return
	}
	panel.Send(sel("setAllowedContentTypes:"), objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), bundleType))
	panel.Send(sel("setCanChooseFiles:"), true)
	panel.Send(sel("setCanChooseDirectories:"), false)
	panel.Send(sel("setTreatsFilePackagesAsDirectories:"), false)
	panel.Send(sel("setAllowsMultipleSelection:"), true)
	panel.Send(sel("setTitle:"), appString(i18n.T("选择要忽略的应用", "Select Apps to Ignore")))
	panel.Send(sel("setPrompt:"), appString(i18n.T("添加", "Add")))
	panel.Send(sel("setDirectoryURL:"), objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), appString("/Applications")))

	panel.Send(sel("retain"))
	done := objc.NewBlock(func(_ objc.Block, response int) {
		defer panel.Send(sel("release"))
		const modalResponseOK = 1
		if response != modalResponseOK {
			return
		}
		urls := panel.Send(sel("URLs"))
		var paths []string
		for i := range int(urls.Send(sel("count"))) {
			path := urls.Send(sel("objectAtIndex:"), i).Send(sel("path"))
			paths = append(paths, objc.Send[string](path, sel("UTF8String")))
		}
		w.addIgnoredApps(paths)
		w.native.Invalidate()
	})
	defer done.Release()
	panel.Send(sel("beginSheetModalForWindow:completionHandler:"), w.native.NativeHandle(), uintptr(done))
}

func appString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

func ignoredAppID(path string) string {
	sel := objc.RegisterName
	bundle := objc.ID(objc.GetClass("NSBundle")).Send(sel("bundleWithPath:"), appString(path))
	if id := bundle.Send(sel("bundleIdentifier")); id != 0 {
		return objc.Send[string](id, sel("UTF8String"))
	}
	return ""
}

func resolveIgnoredApp(entry string) (name, appPath string) {
	sel := objc.RegisterName
	path := appString(entry)
	if !filepath.IsAbs(entry) {
		ws := objc.ID(objc.GetClass("NSWorkspace")).Send(sel("sharedWorkspace"))
		path = ws.Send(sel("URLForApplicationWithBundleIdentifier:"), path).Send(sel("path"))
		if path == 0 {
			// Older lists also allowed an application name without a bundle ID.
			path = ws.Send(sel("fullPathForApplication:"), appString(entry))
		}
	}
	if path != 0 {
		appPath = objc.Send[string](path, sel("UTF8String"))
		fm := objc.ID(objc.GetClass("NSFileManager")).Send(sel("defaultManager"))
		if name := fm.Send(sel("displayNameAtPath:"), path); name != 0 {
			return appFileName(objc.Send[string](name, sel("UTF8String"))), appPath
		}
		return appFileName(appPath), appPath
	}
	return entry, ""
}

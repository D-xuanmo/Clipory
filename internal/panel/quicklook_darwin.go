package panel

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	d "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	_ "github.com/egoist/mygo/native" // Registers the macOS host for ui.NativeView.
)

// MyGo hosts this NSView for the lifetime of the picker. Only the item and
// keyboard monitor belong to an individual preview.
type quickLook struct {
	view, monitor, responder objc.ID
	active                   bool
}

var loadQuickLook = sync.OnceValues(func() (objc.ID, error) {
	_, err := purego.Dlopen("/System/Library/Frameworks/QuickLookUI.framework/QuickLookUI", purego.RTLD_NOW)
	if err != nil {
		return 0, err
	}
	class := objc.ID(objc.GetClass("QLPreviewView"))
	if class == 0 {
		return 0, errors.New("QLPreviewView unavailable")
	}
	return class, nil
})

func quickLookPath(dir string, record core.Clip) (string, error) {
	switch record.Kind {
	case "image":
		if !filepath.IsLocal(record.Content) {
			return "", errors.New("无效的图片存储路径")
		}
		return filepath.Abs(filepath.Join(dir, record.Content))
	case "files", "text":
		original := localImagePath(record.Kind, record.Content)
		for _, path := range imagePaths(dir, original, store.FilePreview(record.Meta), false) {
			if path == "" {
				continue
			}
			// Stat alone can succeed for unreadable files in another app's
			// container. The card body handles missing or unreadable originals.
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			f, err := os.Open(path)
			if err == nil {
				f.Close()
				return path, nil
			}
		}
	}
	return "", nil
}

func (q *quickLook) NativeView() uintptr {
	if q.active {
		return uintptr(q.view)
	}
	return 0
}

func (q *quickLook) show(p *Panel, record core.Clip) error {
	q.clear()
	path, err := quickLookPath(p.dir, record)
	if err != nil || path == "" {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return nil
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("此路径不是图片文件")
	}
	sel := objc.RegisterName
	if q.view == 0 {
		class, err := loadQuickLook()
		if err != nil {
			return err
		}
		type rect struct{ x, y, width, height float64 }
		var initWithFrame func(objc.ID, objc.SEL, rect) objc.ID
		purego.RegisterLibFunc(&initWithFrame, purego.RTLD_DEFAULT, "objc_msgSend")
		q.view = initWithFrame(class.Send(sel("alloc")), sel("initWithFrame:"), rect{width: d.PreviewWidth, height: d.PreviewBodyHeight})
		if q.view == 0 {
			return errors.New("无法创建系统预览视图")
		}
		q.view.Send(sel("setShouldCloseWithWindow:"), false)
	}
	str := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), path)
	url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), str)
	win := objc.ID(p.previewWindow.NativeHandle())
	// Once clicked, Quick Look gets key events before the MyGo surface.
	// Handle the picker's keys for its own window even with native focus.
	handler := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		const modifiers = 1<<17 | 1<<18 | 1<<19 | 1<<20 // Shift, Control, Option, Command
		if !p.previewOpen || p.confirmOpen || event.Send(sel("window")) != win || event.Send(sel("modifierFlags"))&modifiers != 0 {
			return event
		}
		switch event.Send(sel("keyCode")) {
		case 49, 53: // Space, Escape
			if event.Send(sel("isARepeat")) == 0 {
				p.closePreview()
			}
		case 36, 76: // Return, keypad Enter
			if event.Send(sel("isARepeat")) == 0 {
				p.write(p.preview.ID, true)
				p.previewWindow.Invalidate()
			}
		default:
			return event
		}
		return 0
	})
	defer handler.Release()
	events := objc.ID(objc.GetClass("NSEvent"))
	q.monitor = events.Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), uintptr(1<<10), uintptr(handler)).Send(sel("retain"))
	if q.monitor == 0 {
		return errors.New("无法接收预览快捷键")
	}
	q.responder = win.Send(sel("firstResponder")).Send(sel("retain"))
	q.view.Send(sel("setPreviewItem:"), url)
	q.active = true
	return nil
}

func (q *quickLook) clear() {
	if !q.active {
		return
	}
	sel := objc.RegisterName
	q.active = false
	objc.ID(objc.GetClass("NSEvent")).Send(sel("removeMonitor:"), q.monitor)
	q.monitor.Send(sel("release"))
	q.monitor = 0
	q.view.Send(sel("window")).Send(sel("makeFirstResponder:"), q.responder)
	q.responder.Send(sel("release"))
	q.responder = 0
	q.view.Send(sel("setPreviewItem:"), objc.ID(0))
}

func (q *quickLook) close() {
	q.clear()
	if q.view != 0 {
		q.view.Send(objc.RegisterName("close"))
		q.view.Send(objc.RegisterName("release"))
		q.view = 0
	}
}

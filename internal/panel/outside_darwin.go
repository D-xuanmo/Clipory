package panel

import (
	"log"

	"github.com/ebitengine/purego/objc"
)

// A nonactivating NSPanel can stay key when another app, the Dock or the
// menu bar receives a click. Observe button presses only while it is shown.
func watchOutsideClicks(p *Panel, dismiss func()) {
	w := p.Window
	sel := objc.RegisterName
	events := objc.ID(objc.GetClass("NSEvent"))
	const mask = 1<<1 | 1<<3 | 1<<25 // left, right and other mouse down
	var global, local objc.ID
	stop := func() {
		for _, monitor := range []objc.ID{global, local} {
			if monitor != 0 {
				events.Send(sel("removeMonitor:"), monitor)
				monitor.Send(sel("release"))
			}
		}
		global, local = 0, 0
	}
	w.OnShow(func() {
		panel := objc.ID(w.NativeHandle())
		outsideApp := objc.NewBlock(func(_ objc.Block, _ objc.ID) { dismiss() })
		defer outsideApp.Release()
		insideApp := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
			for win := event.Send(sel("window")); win != 0; win = win.Send(sel("parentWindow")) {
				if win == panel || (p.previewOpen && p.previewWindow != nil && win == objc.ID(p.previewWindow.NativeHandle())) {
					return event
				}
			}
			dismiss()
			return event
		})
		defer insideApp.Release()
		global = events.Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), uintptr(mask), uintptr(outsideApp)).Send(sel("retain"))
		local = events.Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), uintptr(mask), uintptr(insideApp)).Send(sel("retain"))
		if global == 0 || local == 0 {
			log.Print("未能监听面板外点击")
		}
	})
	w.OnHide(stop)
	w.OnClosed(stop)
}

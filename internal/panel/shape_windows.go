package panel

import (
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"log"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var gdi = windows.NewLazySystemDLL("gdi32.dll")

// Clip the acrylic to the same corners as the panel content.
func shape(w *mygo.Window) {
	hwnd := w.NativeHandle()
	var r windows.Rect
	if v, _, e := user32.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&r))); v == 0 {
		log.Print(e)
		return
	}
	dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(hwnd)
	radius := max(1, design.RadiusL*dpi/96)
	width, height := uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top)
	rounded, _, _ := gdi.NewProc("CreateRoundRectRgn").Call(0, 0, width+1, height+1, radius*2, radius*2)
	if rounded != 0 {
		if ok, _, _ := user32.NewProc("SetWindowRgn").Call(hwnd, rounded, 1); ok != 0 {
			return // The system now owns the region.
		}
		gdi.NewProc("DeleteObject").Call(rounded)
	}
	log.Print("could not apply panel corner region")
}

func foregroundWindow() uintptr { h, _, _ := user32.NewProc("GetForegroundWindow").Call(); return h }
func restoreTargetWindow(panel *mygo.Window, target uintptr) {
	// Only hand focus back while our panel still owns it; never activate a
	// stale target if the user switched windows during the close animation.
	if target != 0 && foregroundWindow() == panel.NativeHandle() {
		user32.NewProc("SetForegroundWindow").Call(target)
	}
}

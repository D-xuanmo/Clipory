package panel

import (
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// Mask the material as well as the native UI at the two upper corners.
func shape(w *mygo.Window) {
	sel := objc.RegisterName
	view := objc.ID(w.NativeHandle()).Send(sel("contentView"))
	view.Send(sel("setWantsLayer:"), true)
	layer := view.Send(sel("layer"))
	layer.Send(sel("setCornerRadius:"), float64(design.PanelTopRadius))
	mask := 12 // kCALayerMinXMaxYCorner | kCALayerMaxXMaxYCorner
	if layer.Send(sel("isGeometryFlipped")) != 0 {
		mask = 3
	}
	layer.Send(sel("setMaskedCorners:"), mask)
	layer.Send(sel("setMasksToBounds:"), true)
}

func foregroundWindow() uintptr                 { return 0 }
func restoreTargetWindow(*mygo.Window, uintptr) {}

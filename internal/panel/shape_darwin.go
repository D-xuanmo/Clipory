package panel

import (
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// Clip the native material to the same corners as the panel content.
func shape(w *mygo.Window) {
	sel := objc.RegisterName
	view := objc.ID(w.NativeHandle()).Send(sel("contentView"))
	view.Send(sel("setWantsLayer:"), true)
	layer := view.Send(sel("layer"))
	layer.Send(sel("setCornerRadius:"), float64(design.RadiusL))
	layer.Send(sel("setMasksToBounds:"), true)
}

func foregroundWindow() uintptr                 { return 0 }
func restoreTargetWindow(*mygo.Window, uintptr) {}

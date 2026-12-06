package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

func frontPID() int {
	sel := objc.RegisterName
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(sel("sharedWorkspace"))
	return int(ws.Send(sel("frontmostApplication")).Send(sel("processIdentifier")))
}
func visibleOnDesktop(w *mygo.Window) bool {
	win := objc.ID(w.NativeHandle())
	sel := objc.RegisterName
	return w.IsVisible() && win.Send(sel("isOnActiveSpace")) != 0 && win.Send(sel("occlusionState"))&(1<<1) != 0
}

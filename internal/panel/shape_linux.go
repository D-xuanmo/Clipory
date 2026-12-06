package panel

import "github.com/egoist/mygo"

func shape(*mygo.Window) {}

func foregroundWindow() uintptr                 { return 0 }
func restoreTargetWindow(*mygo.Window, uintptr) {}

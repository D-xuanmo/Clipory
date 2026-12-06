package main

import (
	"github.com/egoist/mygo"
	"syscall"
	"unsafe"
)

func frontPID() int {
	user := syscall.NewLazyDLL("user32.dll")
	win, _, _ := user.NewProc("GetForegroundWindow").Call()
	var pid uint32
	user.NewProc("GetWindowThreadProcessId").Call(win, uintptr(unsafe.Pointer(&pid)))
	return int(pid)
}
func visibleOnDesktop(w *mygo.Window) bool { return w.IsVisible() }

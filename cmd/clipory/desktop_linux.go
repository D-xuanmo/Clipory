package main

import "github.com/egoist/mygo"

func frontPID() int                        { return 0 }
func visibleOnDesktop(w *mygo.Window) bool { return w.IsVisible() }

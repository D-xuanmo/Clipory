//go:build !darwin

package panel

import "github.com/D-xuanmo/Clipory/internal/core"

type quickLook struct{}

func (*quickLook) NativeView() uintptr          { return 0 }
func (*quickLook) show(*Panel, core.Clip) error { return nil }
func (*quickLook) clear()                       {}
func (*quickLook) close()                       {}

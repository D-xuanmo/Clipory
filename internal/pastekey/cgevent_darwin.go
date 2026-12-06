package pastekey

import (
	"errors"
	"github.com/ebitengine/purego"
)

// CheckAccess queries the current process's grant without prompting.
func CheckAccess() error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY)
	if err != nil {
		return err
	}
	defer purego.Dlclose(lib)
	var trusted, allowed func() bool
	purego.RegisterLibFunc(&trusted, lib, "AXIsProcessTrusted")
	purego.RegisterLibFunc(&allowed, lib, "CGPreflightPostEventAccess")
	if !trusted() || !allowed() {
		return errors.New("Accessibility permission missing; open System Settings > Privacy & Security > Accessibility")
	}
	return nil
}

func Post() error {
	if err := CheckAccess(); err != nil {
		return err
	}
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY)
	if err != nil {
		return err
	}
	defer purego.Dlclose(lib)
	var create func(uintptr, uint16, bool) uintptr
	var release func(uintptr)
	var flags func(uintptr, uint64)
	var post func(uint32, uintptr)
	purego.RegisterLibFunc(&create, lib, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&release, lib, "CFRelease")
	purego.RegisterLibFunc(&flags, lib, "CGEventSetFlags")
	purego.RegisterLibFunc(&post, lib, "CGEventPost")
	const v = 9 // kVK_ANSI_V
	down, up := create(0, v, true), create(0, v, false)
	if down != 0 {
		defer release(down)
	}
	if up != 0 {
		defer release(up)
	}
	if down == 0 || up == 0 {
		return errors.New("CGEventCreateKeyboardEvent returned NULL")
	}
	for _, event := range []uintptr{down, up} {
		flags(event, 1<<20) // kCGEventFlagMaskCommand
		post(0, event)      // kCGHIDEventTap
	}
	return nil
}

package pastekey

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var sendInput = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")

// Windows x64 INPUT has a 32-byte union aligned on an eight-byte boundary.
// KEYBDINPUT occupies the first 24 bytes of that union.
type keyInput struct {
	Type        uint32
	_           uint32
	Key, Scan   uint16
	Flags, Time uint32
	_           uint32
	Extra       uintptr
	_           [8]byte
}

func CheckAccess() error { return sendInput.Find() }

func Post() error {
	if err := CheckAccess(); err != nil {
		return err
	}
	const ctrl, v, up = 0x11, 0x56, 2
	events := []keyInput{{Type: 1, Key: ctrl}, {Type: 1, Key: v}, {Type: 1, Key: v, Flags: up}, {Type: 1, Key: ctrl, Flags: up}}
	send := func(events []keyInput) (uintptr, error) {
		n, _, err := sendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
		runtime.KeepAlive(events)
		return n, err
	}
	n, err := send(events)
	if n == uintptr(len(events)) {
		return nil
	}
	// Release only keys pressed by the accepted prefix.
	switch n {
	case 1, 3:
		send(events[3:])
	case 2:
		send(events[2:])
	}
	return fmt.Errorf("SendInput accepted %d of %d keyboard events (%v)", n, len(events), err)
}

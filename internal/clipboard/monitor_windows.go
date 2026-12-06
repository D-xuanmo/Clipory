package clipboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/transfer"
)

const winExclude = "ExcludeClipboardContentFromMonitorProcessing"
const winHistory = "CanIncludeInClipboardHistory"

func probeCases() []probeCase {
	withHistory := func(allow byte) transfer.Data {
		return transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(marker)), transfer.Bytes(winHistory, []byte{allow, 0, 0, 0})))
	}
	return []probeCase{
		{"ordinary text", transfer.TextData(marker), false, false},
		{winExclude, transfer.TextData(marker), true, true},
		{"history=0", withHistory(0), false, true},
		{"history=1", withHistory(1), false, false},
	}
}

// Query the native marks: MyGo's portable format list may hide them for
// app-owned clipboard data. Treat an unreadable history flag as an error.
func excluded() (bool, error) {
	user := syscall.NewLazyDLL("user32.dll")
	kernel := syscall.NewLazyDLL("kernel32.dll")
	reg := user.NewProc("RegisterClipboardFormatW")
	id := func(name string) (uintptr, error) {
		s, err := syscall.UTF16PtrFromString(name)
		if err != nil {
			return 0, err
		}
		v, _, err := reg.Call(uintptr(unsafe.Pointer(s)))
		if v == 0 {
			return 0, fmt.Errorf("RegisterClipboardFormatW: %w", err)
		}
		return v, nil
	}
	no, err := id(winExclude)
	if err != nil {
		return false, err
	}
	history, err := id(winHistory)
	if err != nil {
		return false, err
	}
	ok, _, err := user.NewProc("OpenClipboard").Call(0)
	if ok == 0 {
		return false, fmt.Errorf("OpenClipboard: %w", err)
	}
	defer user.NewProc("CloseClipboard").Call()
	available := user.NewProc("IsClipboardFormatAvailable")
	if v, _, _ := available.Call(no); v != 0 {
		return true, nil
	}
	if v, _, _ := available.Call(history); v == 0 {
		return false, nil
	}
	h, _, err := user.NewProc("GetClipboardData").Call(history)
	if h == 0 {
		return false, fmt.Errorf("GetClipboardData: %w", err)
	}
	if size, _, _ := kernel.NewProc("GlobalSize").Call(h); size < 4 {
		return false, errors.New("clipboard history flag is shorter than DWORD")
	}
	// Copy through RtlMoveMemory so Go never retains a pointer into an unlocked HGLOBAL.
	ptr, _, err := kernel.NewProc("GlobalLock").Call(h)
	if ptr == 0 {
		return false, fmt.Errorf("GlobalLock: %w", err)
	}
	defer kernel.NewProc("GlobalUnlock").Call(h)
	var data [4]byte
	kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&data[0])), ptr, 4)
	return binary.LittleEndian.Uint32(data[:]) == 0, nil
}

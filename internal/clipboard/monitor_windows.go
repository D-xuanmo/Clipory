package clipboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/D-xuanmo/Clipory/internal/core"
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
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

var user32 = syscall.NewLazyDLL("user32.dll")

func sequence() (uint64, error) {
	n, _, _ := user32.NewProc("GetClipboardSequenceNumber").Call()
	return uint64(n), nil
}
func source() (core.Source, iconLoader) {
	h, _, _ := user32.NewProc("GetClipboardOwner").Call()
	if h == 0 {
		return core.Source{}, nil
	}
	var pid uint32
	_, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
	if err != nil || pid == 0 {
		return core.Source{}, nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return core.Source{}, nil
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &n) != nil {
		return core.Source{}, nil
	}
	path := windows.UTF16ToString(buf[:n])
	return core.Source{App: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Path: path}, nil
}

// The message-only window runs on MyGo's UI thread. Register the listener
// explicitly so a registration failure reaches the caller.
func watchChanges(fn func() error, report func(error)) (func(), error) {
	class, _ := syscall.UTF16PtrFromString("STATIC")
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if h == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	destroy := user32.NewProc("DestroyWindow")
	setProc := user32.NewProc("SetWindowLongPtrW")
	callProc := user32.NewProc("CallWindowProcW")
	var original uintptr
	const update, timerMessage, timerID = 0x031d, 0x0113, 1
	last, _ := sequence()
	timer := user32.NewProc("SetTimer")
	killTimer := user32.NewProc("KillTimer")
	retries := 0
	reading := false
	deferRead := func() {
		// Return from WM_CLIPBOARDUPDATE first: OLE writers may still be
		// flushing delayed formats. Never hold the clipboard in that notification.
		if ok, _, e := timer.Call(h, timerID, 30, 0); ok == 0 {
			report(fmt.Errorf("SetTimer: %w", e))
		}
	}
	callback := syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch {
		case msg == update:
			retries = 0
			deferRead()
			return 0
		case msg == timerMessage && wp == timerID:
			killTimer.Call(h, timerID)
			current, _ := sequence()
			if reading || current == last {
				return 0
			}
			reading = true
			err := fn()
			reading = false
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) && retries < 8 {
				retries++
				deferRead()
			} else {
				last = current
				if err != nil {
					report(err)
				}
				if next, _ := sequence(); next != last {
					deferRead()
				}
			}
			return 0
		}
		r, _, _ := callProc.Call(original, hwnd, msg, wp, lp)
		return r
	})
	const wndProc = ^uintptr(3) // GWLP_WNDPROC (-4)
	original, _, err = setProc.Call(h, wndProc, callback)
	if original == 0 {
		destroy.Call(h)
		return nil, fmt.Errorf("SetWindowLongPtrW: %w", err)
	}
	stop := func() { killTimer.Call(h, timerID); setProc.Call(h, wndProc, original); destroy.Call(h) }
	ok, _, err := user32.NewProc("AddClipboardFormatListener").Call(h)
	if ok == 0 {
		stop()
		return nil, fmt.Errorf("AddClipboardFormatListener: %w", err)
	}
	return func() { user32.NewProc("RemoveClipboardFormatListener").Call(h); stop() }, nil
}

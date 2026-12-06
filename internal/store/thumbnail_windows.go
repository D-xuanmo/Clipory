package store

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GDI+ owns the large decode, and returns a bitmap at thumbnail size.
func largeThumbnail(data []byte, width, height int) ([]byte, error) {
	dir, err := os.MkdirTemp("", "clipory-thumb-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, "input.png"), filepath.Join(dir, "thumb.png")
	if err = os.WriteFile(src, data, 0600); err != nil {
		return nil, err
	}
	srcName, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return nil, err
	}
	dstName, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return nil, err
	}
	config := struct {
		Version              uint32
		Callback             uintptr
		NoThread, NoExternal int32
	}{Version: 1}
	var token, img, thumb uintptr
	if err = callGDIPlus("GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&config)), 0); err != nil {
		return nil, err
	}
	defer gdiplus.NewProc("GdiplusShutdown").Call(token)
	if err = callGDIPlus("GdipLoadImageFromFile", uintptr(unsafe.Pointer(srcName)), uintptr(unsafe.Pointer(&img))); err != nil {
		return nil, err
	}
	defer gdiplus.NewProc("GdipDisposeImage").Call(img)
	if err = callGDIPlus("GdipGetImageThumbnail", img, uintptr(width), uintptr(height), uintptr(unsafe.Pointer(&thumb)), 0, 0); err != nil {
		return nil, err
	}
	defer gdiplus.NewProc("GdipDisposeImage").Call(thumb)
	encoder := windows.GUID{Data1: 0x557cf406, Data2: 0x1a04, Data3: 0x11d3, Data4: [8]byte{0x9a, 0x73, 0, 0, 0xf8, 0x1e, 0xf3, 0x2e}}
	if err = callGDIPlus("GdipSaveImageToFile", thumb, uintptr(unsafe.Pointer(dstName)), uintptr(unsafe.Pointer(&encoder)), 0); err != nil {
		return nil, err
	}
	return os.ReadFile(dst)
}

var gdiplus = windows.NewLazySystemDLL("gdiplus.dll")

// Keep pointer arguments stable across the native call, including stack growth
// while a delay-loaded system procedure is resolved.
//
//go:uintptrescapes
func callGDIPlus(name string, args ...uintptr) error {
	status, _, _ := gdiplus.NewProc(name).Call(args...)
	if status != 0 {
		return fmt.Errorf("%s: GDI+ status %d", name, status)
	}
	return nil
}

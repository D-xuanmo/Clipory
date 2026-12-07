package platform

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// ThumbnailPNG uses ImageIO to downsample encoded image data during decode.
func ThumbnailPNG(data []byte, maxEdge int) ([]byte, error) {
	return thumbnailPNG(data, "", maxEdge)
}

// FileThumbnailPNG lets ImageIO read a file directly, including large photos.
func FileThumbnailPNG(path string, maxEdge int) ([]byte, error) {
	// ImageIO can defer opening the file until it decodes the thumbnail.
	// Check access here so the caller gets the OS permission error.
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return thumbnailPNG(nil, path, maxEdge)
}

func thumbnailPNG(data []byte, path string, maxEdge int) ([]byte, error) {
	if (len(data) == 0 && path == "") || maxEdge < 1 {
		return nil, errors.New("invalid thumbnail input")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/ImageIO.framework/ImageIO", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	defer purego.Dlclose(lib)
	var source func(objc.ID, uintptr) uintptr
	var thumb func(uintptr, uintptr, objc.ID) uintptr
	var dest func(objc.ID, objc.ID, uintptr, uintptr) uintptr
	var add func(uintptr, uintptr, uintptr)
	var finish func(uintptr) bool
	var release func(uintptr)
	purego.RegisterLibFunc(&thumb, lib, "CGImageSourceCreateThumbnailAtIndex")
	purego.RegisterLibFunc(&dest, lib, "CGImageDestinationCreateWithData")
	purego.RegisterLibFunc(&add, lib, "CGImageDestinationAddImage")
	purego.RegisterLibFunc(&finish, lib, "CGImageDestinationFinalize")
	purego.RegisterLibFunc(&release, lib, "CFRelease")
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	str := func(value string) objc.ID { return class("NSString").Send(sel("stringWithUTF8String:"), value) }
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	var input objc.ID
	if path != "" {
		purego.RegisterLibFunc(&source, lib, "CGImageSourceCreateWithURL")
		input = class("NSURL").Send(sel("fileURLWithPath:"), str(path))
	} else {
		purego.RegisterLibFunc(&source, lib, "CGImageSourceCreateWithData")
		input = class("NSData").Send(sel("dataWithBytes:length:"), &data[0], uintptr(len(data)))
	}
	src := source(input, 0)
	if src == 0 {
		return nil, errors.New("ImageIO could not read image data")
	}
	defer release(src)
	opts := class("NSMutableDictionary").Send(sel("dictionary"))
	opts.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithBool:"), true), str("kCGImageSourceCreateThumbnailFromImageAlways"))
	opts.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithBool:"), true), str("kCGImageSourceCreateThumbnailWithTransform"))
	opts.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithInt:"), int32(maxEdge)), str("kCGImageSourceThumbnailMaxPixelSize"))
	img := thumb(src, 0, opts)
	if img == 0 {
		return nil, errors.New("ImageIO could not downsample image")
	}
	defer release(img)
	out := class("NSMutableData").Send(sel("data"))
	dst := dest(out, str("public.png"), 1, 0)
	if dst == 0 {
		return nil, errors.New("ImageIO could not create thumbnail encoder")
	}
	defer release(dst)
	add(dst, img, 0)
	if !finish(dst) {
		return nil, errors.New("ImageIO thumbnail encoding failed")
	}
	p := objc.Send[*byte](out, sel("bytes"))
	return bytes.Clone(unsafe.Slice(p, int(out.Send(sel("length"))))), nil
}

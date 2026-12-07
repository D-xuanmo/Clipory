package iconcache

import (
	"errors"
	"unsafe"

	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/ebitengine/purego/objc"
)

// RunningAppPNG reads the icon of the NSRunningApplication sampled for this copy.
func RunningAppPNG(app objc.ID) ([]byte, error) {
	sel := objc.RegisterName
	icon := app.Send(sel("icon"))
	if icon == 0 {
		return nil, nil
	}
	tiff := icon.Send(sel("TIFFRepresentation"))
	data := objc.Send[*byte](tiff, sel("bytes"))
	length := int(tiff.Send(sel("length")))
	if data == nil || length == 0 {
		return nil, errors.New("cannot read the running application's icon")
	}
	return platform.ThumbnailPNG(unsafe.Slice(data, length), ui.SourceIconPixels)
}

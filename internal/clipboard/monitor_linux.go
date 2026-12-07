package clipboard

import (
	"errors"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"slices"
)

func probeCases() []probeCase {
	return []probeCase{
		{"ordinary text", transfer.TextData(marker), false, false},
		{"KDE password hint", transfer.TextData(marker), true, true},
	}
}
func excluded() (bool, error) {
	const hint = "x-kde-passwordManagerHint"
	if !slices.Contains(mygo.Clipboard.AvailableFormats(), hint) {
		return false, nil
	}
	value, err := mygo.Clipboard.ReadFormat(hint)
	return string(value) == "secret", err
}

// Linux has a desktop probe only in M1.
func source() (core.Source, iconLoader) { return core.Source{}, nil }
func sequence() (uint64, error) {
	return 0, errors.New("continuous collection is supported on macOS and Windows")
}
func watchChanges(func() error, func(error)) (func(), error) {
	return nil, errors.New("Linux continuous collection is unavailable")
}

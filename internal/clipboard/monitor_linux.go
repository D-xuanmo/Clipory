package clipboard

import (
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

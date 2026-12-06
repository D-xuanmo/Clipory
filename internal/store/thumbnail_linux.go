package store

import "errors"

// Linux only supports the clipboard probe.
func largeThumbnail([]byte, int, int) ([]byte, error) {
	return nil, errors.New("large PNG thumbnailing requires macOS or Windows")
}

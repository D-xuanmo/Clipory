//go:build !windows

package store

import (
	"errors"
	"os"
)

func replaceFile(from, to string) error { return os.Rename(from, to) }

func syncDirectory(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

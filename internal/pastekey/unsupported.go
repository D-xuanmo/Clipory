//go:build !windows && !darwin

package pastekey

import "errors"

func CheckAccess() error { return errors.New("paste injection is supported on macOS and Windows") }
func Post() error        { return CheckAccess() }

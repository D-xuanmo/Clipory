//go:build !darwin

package panel

import "github.com/egoist/mygo"

// On these platforms the panel takes focus and dismisses on blur.
func watchOutsideClicks(*mygo.Window, func()) {}

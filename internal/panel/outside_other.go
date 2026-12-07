//go:build !darwin

package panel

// On these platforms the panel takes focus and dismisses on blur.
func watchOutsideClicks(*Panel, func()) {}

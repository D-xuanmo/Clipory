// Package i18n provides lightweight runtime switching between Simplified Chinese and English.
package i18n

import (
	"fmt"
	"sync/atomic"
)

const (
	ModeAuto = "auto"
	ModeZH   = "zh"
	ModeEN   = "en"
)

const (
	langZH uint32 = iota
	langEN
	langAuto
)

// Default to Simplified Chinese until the app applies the stored preference so
// unit tests stay deterministic regardless of the host OS locale.
var current atomic.Uint32

// Set updates the active language mode ("auto", "zh", or "en").
func Set(mode string) {
	switch mode {
	case ModeEN:
		current.Store(langEN)
	case ModeAuto:
		current.Store(langAuto)
	default:
		current.Store(langZH)
	}
}

// Mode returns the configured language mode.
func Mode() string {
	switch current.Load() {
	case langEN:
		return ModeEN
	case langAuto:
		return ModeAuto
	default:
		return ModeZH
	}
}

// IsEnglish reports whether the active UI language is English.
func IsEnglish() bool {
	switch current.Load() {
	case langEN:
		return true
	case langAuto:
		return systemIsEnglish()
	default:
		return false
	}
}

// T returns the English string when English is active, otherwise Simplified Chinese.
func T(zh, en string) string {
	if IsEnglish() {
		return en
	}
	return zh
}

// Tf formats a localized string using T.
func Tf(zh, en string, args ...any) string {
	return fmt.Sprintf(T(zh, en), args...)
}

// TabName localizes the built-in Clipboard (1) and Favorites (2) tab names while
// preserving user-created custom tab names.
func TabName(id int64, stored string) string {
	switch id {
	case 1:
		return T("剪切板", "Clipboard")
	case 2:
		return T("收藏", "Favorites")
	default:
		return stored
	}
}

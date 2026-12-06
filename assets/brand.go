// Package assets contains the artwork shared by Clipory's native interfaces.
package assets

import _ "embed"

//go:embed Clipory-Logo.png
var AppIcon []byte

//go:embed Clipory-Menu.png
var MenuTemplate []byte

//go:embed Clipory-Wordmark.svg
var Wordmark []byte

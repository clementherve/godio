// Package assets holds the files compiled into the godio binary.
package assets

import _ "embed"

// AppIcon is godio's own icon, as a PNG.
//
//go:embed icons/app.png
var AppIcon []byte

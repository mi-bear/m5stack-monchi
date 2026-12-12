// Package assets embeds the converted sprites into the firmware.
//
// The files are embedded as strings, not []byte: TinyGo keeps constant
// strings in flash, while a []byte would be copied into the 416 KB of RAM.
package assets

import (
	_ "embed"
	"unsafe"
)

//go:embed sprites.bin
var sprites string

// Sprites returns the compressed sprite frames (see sprite.DecodeFrame).
// The slice points into flash and must not be modified.
func Sprites() []byte { return readOnlyBytes(sprites) }

func readOnlyBytes(s string) []byte {
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

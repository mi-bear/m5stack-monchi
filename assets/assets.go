// Package assets embeds the converted sprites and the enrolled voice
// templates into the firmware.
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

//go:embed templates.bin
var templates string

// Sprites returns the compressed sprite frames (see sprite.DecodeFrame).
// The slice points into flash and must not be modified.
func Sprites() []byte { return readOnlyBytes(sprites) }

// Templates returns the encoded voice templates (see voice.ParseTemplateSet).
// The slice points into flash and must not be modified.
func Templates() []byte { return readOnlyBytes(templates) }

func readOnlyBytes(s string) []byte {
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

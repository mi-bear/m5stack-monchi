//go:build tinygo

package main

import (
	"github.com/mi-bear/m5stack-monchi/internal/bubble"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// responseBytes holds a whole API response, header included. On the device,
// a Responses API response was about 4.1 KB (4,120 to 4,138 bytes,
// 2026-12-06).
const responseBytes = 16 << 10

// buffers holds the large sound, pixel and network buffers, about 188 KB.
// They hold no pointers, so they can live in PSRAM, which the GC does not
// scan.
type buffers struct {
	canvas      bubble.Canvas
	framePixels [sprite.FrameBytes]byte
	recording   [maxRecordSamples]int16
	response    [responseBytes]byte
}

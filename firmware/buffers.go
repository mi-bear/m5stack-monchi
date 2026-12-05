//go:build tinygo

package main

import (
	"github.com/mi-bear/m5stack-monchi/internal/bubble"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// buffers holds the large sound and pixel buffers, about 172 KB. They hold
// no pointers, so they can live in PSRAM, which the GC does not scan.
type buffers struct {
	canvas      bubble.Canvas
	framePixels [sprite.FrameBytes]byte
	recording   [maxRecordSamples]int16
}

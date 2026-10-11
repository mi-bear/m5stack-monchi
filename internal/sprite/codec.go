package sprite

import (
	"encoding/binary"
	"errors"
)

// The converted asset is compressed because the ESP32-S3 ROM refuses to
// boot an image whose read-only data segment is larger than 1 MiB, and raw
// RGB565 frames take 1.8 MB. The layout is:
//
//	palette  PaletteSize x uint16 (RGB565, big-endian)
//	offsets  (TotalFrames()+1) x uint32 (little-endian, from the data start)
//	data     one PackBits stream of palette indices per frame
//
// A PackBits header byte h below 0x80 means h+1 literal indices follow.
// Otherwise the single index that follows repeats h-0x7E times.
const (
	PaletteSize  = 256
	paletteBytes = PaletteSize * 2
	offsetBytes  = 4

	// MaxLiteral and MaxRun are the longest literal block and run that one
	// PackBits header can describe.
	MaxLiteral = 128
	MaxRun     = 129
	runFlag    = 0x80
	runBias    = runFlag - 2 // header runFlag encodes a run of 2
)

// ErrCorrupt reports a sprite asset that does not follow the layout above.
var ErrCorrupt = errors.New("sprite: corrupt asset")

// LiteralHeader and RunHeader build PackBits header bytes.
func LiteralHeader(n int) byte { return byte(n - 1) }
func RunHeader(n int) byte     { return byte(n + runBias) }

func dataStart() int { return paletteBytes + (TotalFrames()+1)*offsetBytes }

// DecodeFrame writes frame i of asset into dst as big-endian RGB565.
// dst must hold FrameBytes bytes.
func DecodeFrame(asset []byte, i int, dst []byte) error {
	start := dataStart()
	if i < 0 || i >= TotalFrames() || len(asset) < start || len(dst) < FrameBytes {
		return ErrCorrupt
	}
	offsets := asset[paletteBytes:start]
	lo := start + int(binary.LittleEndian.Uint32(offsets[i*offsetBytes:]))
	hi := start + int(binary.LittleEndian.Uint32(offsets[(i+1)*offsetBytes:]))
	if lo > hi || hi > len(asset) {
		return ErrCorrupt
	}
	return unpack(asset[:paletteBytes], asset[lo:hi], dst[:FrameBytes])
}

func unpack(palette, src, dst []byte) error {
	put := func(index byte) {
		copy(dst, palette[int(index)*2:int(index)*2+2])
		dst = dst[BytesPerPixel:]
	}
	for len(src) > 0 {
		h := src[0]
		if h < runFlag {
			n := int(h) + 1
			if len(src) < 1+n || len(dst) < n*BytesPerPixel {
				return ErrCorrupt
			}
			for _, index := range src[1 : 1+n] {
				put(index)
			}
			src = src[1+n:]
			continue
		}
		n := int(h) - runBias
		if len(src) < 2 || len(dst) < n*BytesPerPixel {
			return ErrCorrupt
		}
		for range n {
			put(src[1])
		}
		src = src[2:]
	}
	if len(dst) != 0 {
		return ErrCorrupt
	}
	return nil
}

package test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"os"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/spriteconv"
)

// The ESP32-S3 ROM does not boot an image whose read-only data exceeds
// 1 MiB. The sprites must leave room for code constants, the font and the
// voice templates.
const spriteBudgetBytes = 640 * 1024

func rawFrames(pixel func(frame, i int) uint16) []byte {
	framePixels := sprite.Width * sprite.Height
	out := make([]byte, 0, sprite.TotalFrames()*sprite.FrameBytes)
	for f := range sprite.TotalFrames() {
		for i := range framePixels {
			out = binary.BigEndian.AppendUint16(out, pixel(f, i))
		}
	}
	return out
}

func decodeAll(t *testing.T, asset []byte) []byte {
	t.Helper()
	out := make([]byte, sprite.TotalFrames()*sprite.FrameBytes)
	for f := range sprite.TotalFrames() {
		if err := sprite.DecodeFrame(asset, f, out[f*sprite.FrameBytes:]); err != nil {
			t.Fatalf("DecodeFrame(%d): %v", f, err)
		}
	}
	return out
}

func TestEncodeRoundTripIsLosslessForFewColors(t *testing.T) {
	cases := map[string]func(frame, i int) uint16{
		// Long runs cross the 129-pixel run limit.
		"runs": func(frame, i int) uint16 { return uint16((frame*7 + i/500) % 200) },
		// No two neighbors match, so literal blocks hit the 128 limit.
		"literals": func(frame, i int) uint16 { return uint16((i + frame) % 200 * 3) },
		"single":   func(int, int) uint16 { return 0xFFFF },
		"mixed": func(frame, i int) uint16 {
			if i%300 < 150 {
				return 0x1234
			}
			return uint16(i % 97)
		},
	}
	for name, pixel := range cases {
		t.Run(name, func(t *testing.T) {
			frames := rawFrames(pixel)
			asset, err := spriteconv.Encode(frames)
			if err != nil {
				t.Fatal(err)
			}
			if got := decodeAll(t, asset); !bytes.Equal(got, frames) {
				t.Fatal("decoded frames differ from input")
			}
		})
	}
}

func TestEncodeQuantizesManyColorsClosely(t *testing.T) {
	// A two-color gradient with about 2000 colors, like the shading of
	// the pet's body.
	frames := rawFrames(func(_, i int) uint16 {
		x, y := i%sprite.Width, i/sprite.Width
		return sprite.RGB565(color.RGBA{R: uint8(x * 255 / sprite.Width), G: uint8(y * 255 / sprite.Height), B: 0x80, A: 0xFF})
	})
	asset, err := spriteconv.Encode(frames)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeAll(t, asset)
	const maxChannelError = 16 // in 8-bit units
	for i := 0; i < len(got); i += 2 {
		want, have := binary.BigEndian.Uint16(frames[i:]), binary.BigEndian.Uint16(got[i:])
		if d := channelError(want, have); d > maxChannelError {
			t.Fatalf("pixel %d: %#04x became %#04x (error %d)", i/2, want, have, d)
		}
	}
}

func channelError(a, b uint16) int {
	parts := func(c uint16) [3]int { return [3]int{int(c>>11) << 3, int(c>>5&0x3F) << 2, int(c&0x1F) << 3} }
	pa, pb := parts(a), parts(b)
	worst := 0
	for k := range pa {
		worst = max(worst, pa[k]-pb[k], pb[k]-pa[k])
	}
	return worst
}

func TestEncodeRejectsWrongLength(t *testing.T) {
	for _, n := range []int{0, sprite.FrameBytes} {
		if _, err := spriteconv.Encode(make([]byte, n)); err == nil {
			t.Errorf("no error for %d bytes", n)
		}
	}
}

func TestDecodeFrameRejectsCorruptAsset(t *testing.T) {
	asset, err := spriteconv.Encode(rawFrames(func(frame, i int) uint16 { return uint16(i % 5) }))
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]byte, sprite.FrameBytes)
	cases := map[string]struct {
		asset []byte
		frame int
		dst   []byte
	}{
		"empty":         {nil, 0, dst},
		"truncated":     {asset[:len(asset)-1], sprite.TotalFrames() - 1, dst},
		"negative":      {asset, -1, dst},
		"past end":      {asset, sprite.TotalFrames(), dst},
		"small dst":     {asset, 0, dst[:len(dst)-1]},
		"short stream":  {withFrameData(asset, []byte{sprite.RunHeader(2), 0}), 0, dst},
		"long stream":   {withFrameData(asset, bytes.Repeat([]byte{sprite.RunHeader(sprite.MaxRun), 0}, 200)), 0, dst},
		"cut literal":   {withFrameData(asset, []byte{sprite.LiteralHeader(4), 0}), 0, dst},
		"cut run":       {withFrameData(asset, []byte{sprite.RunHeader(3)}), 0, dst},
		"reversed span": {withOffsets(asset, 10, 5), 0, dst},
	}
	for name, c := range cases {
		if err := sprite.DecodeFrame(c.asset, c.frame, c.dst); !errors.Is(err, sprite.ErrCorrupt) {
			t.Errorf("%s: err = %v, want ErrCorrupt", name, err)
		}
	}
}

// withFrameData returns an asset whose frame 0 is replaced by data.
func withFrameData(asset, data []byte) []byte {
	header := sprite.PaletteSize*2 + (sprite.TotalFrames()+1)*4
	out := append([]byte{}, asset[:header]...)
	out = append(out, data...)
	return withOffsets(out, 0, uint32(len(data)))
}

func withOffsets(asset []byte, lo, hi uint32) []byte {
	out := append([]byte{}, asset...)
	binary.LittleEndian.PutUint32(out[sprite.PaletteSize*2:], lo)
	binary.LittleEndian.PutUint32(out[sprite.PaletteSize*2+4:], hi)
	return out
}

func TestSpriteAssetFitsBudgetAndDecodes(t *testing.T) {
	asset, err := os.ReadFile("../assets/sprites.bin")
	if err != nil {
		t.Fatal(err)
	}
	if len(asset) > spriteBudgetBytes {
		t.Fatalf("assets/sprites.bin is %d bytes, budget is %d", len(asset), spriteBudgetBytes)
	}
	decodeAll(t, asset)
}

package spriteconv

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// Encode compresses raw frames from Convert into the asset layout that
// sprite.DecodeFrame reads.
func Encode(frames []byte) ([]byte, error) {
	if len(frames) != sprite.TotalFrames()*sprite.FrameBytes {
		return nil, fmt.Errorf("spriteconv: got %d bytes of frames, want %d",
			len(frames), sprite.TotalFrames()*sprite.FrameBytes)
	}
	pixels := make([]uint16, len(frames)/sprite.BytesPerPixel)
	for i := range pixels {
		pixels[i] = binary.BigEndian.Uint16(frames[i*sprite.BytesPerPixel:])
	}
	palette, indexOf := quantize(pixels)

	out := make([]byte, 0, len(frames)/2)
	for _, c := range palette {
		out = binary.BigEndian.AppendUint16(out, c)
	}
	offsetsAt := len(out)
	out = append(out, make([]byte, (sprite.TotalFrames()+1)*4)...)
	dataAt := len(out)
	framePixels := sprite.Width * sprite.Height
	indices := make([]byte, framePixels)
	for f := range sprite.TotalFrames() {
		binary.LittleEndian.PutUint32(out[offsetsAt+f*4:], uint32(len(out)-dataAt))
		for i, c := range pixels[f*framePixels : (f+1)*framePixels] {
			indices[i] = indexOf[c]
		}
		out = pack(out, indices)
	}
	binary.LittleEndian.PutUint32(out[offsetsAt+sprite.TotalFrames()*4:], uint32(len(out)-dataAt))
	return out, nil
}

// pack appends src as PackBits, preferring runs of 2 or more.
func pack(out, src []byte) []byte {
	for len(src) > 0 {
		if run := runLength(src); run >= 2 {
			out = append(out, sprite.RunHeader(run), src[0])
			src = src[run:]
			continue
		}
		n := 1
		for n < len(src) && n < sprite.MaxLiteral && runLength(src[n:]) < 2 {
			n++
		}
		out = append(out, sprite.LiteralHeader(n))
		out = append(out, src[:n]...)
		src = src[n:]
	}
	return out
}

func runLength(src []byte) int {
	n := 1
	for n < len(src) && n < sprite.MaxRun && src[n] == src[0] {
		n++
	}
	return n
}

type rgb [3]int

func expand(c uint16) rgb { return rgb{int(c>>11) << 3, int(c>>5&0x3F) << 2, int(c&0x1F) << 3} }

func (c rgb) pack() uint16 {
	return uint16(c[0]>>3)<<11 | uint16(c[1]>>2)<<5 | uint16(c[2]>>3)
}

func (c rgb) distance(o rgb) int {
	d := 0
	for k := range c {
		d += (c[k] - o[k]) * (c[k] - o[k])
	}
	return d
}

type colorCount struct {
	color rgb
	count int
}

// quantize picks up to sprite.PaletteSize colors by median cut and maps
// every color in pixels to its nearest palette entry. It splits the box
// with the widest channel range first, so that small but distinct areas
// such as the eyes keep their own colors.
func quantize(pixels []uint16) ([]uint16, map[uint16]byte) {
	counts := map[uint16]int{}
	for _, c := range pixels {
		counts[c]++
	}
	var all []colorCount
	for c, n := range counts {
		all = append(all, colorCount{expand(c), n})
	}
	slices.SortFunc(all, func(a, b colorCount) int { return int(a.color.pack()) - int(b.color.pack()) })

	boxes := [][]colorCount{all}
	for len(boxes) < sprite.PaletteSize {
		i, channel, spread := widestBox(boxes)
		if spread == 0 {
			break // every box holds a single color
		}
		left, right := splitAtMedian(boxes[i], channel)
		boxes[i] = left
		boxes = append(boxes, right)
	}

	palette := make([]uint16, sprite.PaletteSize)
	entries := make([]rgb, len(boxes))
	for i, box := range boxes {
		entries[i] = mean(box)
		palette[i] = entries[i].pack()
	}
	indexOf := make(map[uint16]byte, len(counts))
	for c := range counts {
		indexOf[c] = nearest(entries, expand(c))
	}
	return palette, indexOf
}

func widestBox(boxes [][]colorCount) (index, channel, spread int) {
	for i, box := range boxes {
		for k := range 3 {
			lo, hi := box[0].color[k], box[0].color[k]
			for _, c := range box {
				lo, hi = min(lo, c.color[k]), max(hi, c.color[k])
			}
			if hi-lo > spread {
				index, channel, spread = i, k, hi-lo
			}
		}
	}
	return index, channel, spread
}

// splitAtMedian splits box where half of its pixels fall on each side.
// Both halves are non-empty because the box spans more than one value.
func splitAtMedian(box []colorCount, channel int) ([]colorCount, []colorCount) {
	slices.SortStableFunc(box, func(a, b colorCount) int { return a.color[channel] - b.color[channel] })
	total := 0
	for _, c := range box {
		total += c.count
	}
	seen, cut := 0, 1
	for i, c := range box[:len(box)-1] {
		seen += c.count
		cut = i + 1
		if seen*2 >= total {
			break
		}
	}
	// Keep equal channel values together so the halves do not overlap.
	for cut < len(box)-1 && box[cut].color[channel] == box[cut-1].color[channel] {
		cut++
	}
	return box[:cut:cut], box[cut:]
}

func mean(box []colorCount) rgb {
	var sum rgb
	total := 0
	for _, c := range box {
		for k := range sum {
			sum[k] += c.color[k] * c.count
		}
		total += c.count
	}
	for k := range sum {
		sum[k] = (sum[k] + total/2) / total
	}
	return sum
}

func nearest(entries []rgb, c rgb) byte {
	best, bestDistance := 0, c.distance(entries[0])
	for i, e := range entries[1:] {
		if d := c.distance(e); d < bestDistance {
			best, bestDistance = i+1, d
		}
	}
	return byte(best)
}

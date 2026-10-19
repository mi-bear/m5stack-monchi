// Package spriteconv converts the source sprite sheets into the raw RGB565 frames
// that the firmware sends to the LCD. It runs on the host only.
package spriteconv

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

const maxChannel = 0xFFFF

// Convert scales every frame listed in package sprite and returns them
// concatenated as big-endian RGB565, in sprite.FrameIndex order. sheets
// holds the source images, indexed by sprite.Sheet.
func Convert(sheets [sprite.NumSheets]image.Image) ([]byte, error) {
	for s, img := range sheets {
		if err := checkSize(sprite.Sheet(s), img); err != nil {
			return nil, err
		}
	}
	xWeights := boxWeights(sprite.CellWidth, sprite.Width)
	yWeights := boxWeights(sprite.CellHeight, sprite.Height)
	out := make([]byte, 0, sprite.TotalFrames()*sprite.FrameBytes)
	for a := range sprite.Anim(sprite.NumAnims) {
		spec := a.Spec()
		sheet := sheets[spec.Sheet]
		for frame := range spec.Frames {
			origin := sheet.Bounds().Min.Add(image.Pt(frame*sprite.CellWidth, spec.Row*sprite.CellHeight))
			out = appendCell(out, sheet, origin, xWeights, yWeights)
		}
	}
	return out, nil
}

func checkSize(s sprite.Sheet, img image.Image) error {
	if img == nil {
		return fmt.Errorf("spriteconv: sheet %s is missing", s.File())
	}
	b := img.Bounds()
	if b.Dx() != sprite.SheetWidth || b.Dy() != s.Height() {
		return fmt.Errorf("spriteconv: sheet %s is %dx%d, want %dx%d",
			s.File(), b.Dx(), b.Dy(), sprite.SheetWidth, s.Height())
	}
	return nil
}

type contribution struct {
	src    int
	weight float64
}

// boxWeights returns, for each destination pixel, the source pixels it
// covers and how much of each, so that downscaling averages areas.
func boxWeights(srcLen, dstLen int) [][]contribution {
	scale := float64(srcLen) / float64(dstLen)
	weights := make([][]contribution, dstLen)
	for d := range dstLen {
		lo, hi := float64(d)*scale, float64(d+1)*scale
		for s := int(lo); s < srcLen && float64(s) < hi; s++ {
			overlap := min(hi, float64(s+1)) - max(lo, float64(s))
			if overlap > 0 {
				weights[d] = append(weights[d], contribution{src: s, weight: overlap / scale})
			}
		}
	}
	return weights
}

func appendCell(out []byte, sheet image.Image, origin image.Point, xWeights, yWeights [][]contribution) []byte {
	for _, ys := range yWeights {
		for _, xs := range xWeights {
			c := averageOver(sheet, origin, xs, ys)
			out = binary.BigEndian.AppendUint16(out, sprite.RGB565(c))
		}
	}
	return out
}

// averageOver averages premultiplied colors over the covered area and
// blends the result onto sprite.Background.
func averageOver(sheet image.Image, origin image.Point, xs, ys []contribution) color.RGBA {
	var r, g, b, a float64
	for _, y := range ys {
		for _, x := range xs {
			w := x.weight * y.weight
			pr, pg, pb, pa := sheet.At(origin.X+x.src, origin.Y+y.src).RGBA()
			r += w * float64(pr)
			g += w * float64(pg)
			b += w * float64(pb)
			a += w * float64(pa)
		}
	}
	bg := sprite.Background
	transparency := 1 - a/maxChannel
	blend := func(premultiplied float64, background uint8) uint8 {
		v := premultiplied/maxChannel*0xFF + float64(background)*transparency
		return uint8(min(max(v+0.5, 0), 0xFF))
	}
	return color.RGBA{R: blend(r, bg.R), G: blend(g, bg.G), B: blend(b, bg.B), A: 0xFF}
}

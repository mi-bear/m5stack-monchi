// Package bubble renders Monchi's speech bubble into an RGB565 buffer that
// the firmware copies to the LCD in one transfer.
package bubble

import (
	"image/color"
	"strings"

	"tinygo.org/x/tinyfont"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

const (
	Width  = 304
	Height = 76

	cornerRadius = 10
	borderWidth  = 2
)

var (
	// The generated 2-bit fonts assume a white background.
	fillColor   = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	borderColor = color.RGBA{R: 0xB8, G: 0x9C, B: 0xD9, A: 0xFF} // lavender
	textColor   = color.RGBA{R: 0x4A, G: 0x3B, B: 0x5C, A: 0xFF}
)

// Canvas is a Width x Height big-endian RGB565 image. It implements the
// tinygo.org/x/drivers Displayer interface so tinyfont can draw on it.
type Canvas struct {
	pix [Width * Height * 2]byte
}

func (c *Canvas) Size() (int16, int16) { return Width, Height }

func (c *Canvas) SetPixel(x, y int16, col color.RGBA) {
	if x < 0 || y < 0 || x >= Width || y >= Height {
		return
	}
	v := sprite.RGB565(col)
	off := (int(y)*Width + int(x)) * 2
	c.pix[off], c.pix[off+1] = byte(v>>8), byte(v)
}

func (c *Canvas) Display() error { return nil }

// Pixels returns the RGB565 data, row by row.
func (c *Canvas) Pixels() []byte { return c.pix[:] }

// Render draws a rounded bubble with text centered inside. Lines are split
// at "\n".
func Render(c *Canvas, font tinyfont.Fonter, text string) {
	for y := range int16(Height) {
		for x := range int16(Width) {
			c.SetPixel(x, y, shapeColor(x, y))
		}
	}
	lines := strings.Split(text, "\n")
	lineHeight := int16(font.GetYAdvance())
	top := (Height - lineHeight*int16(len(lines))) / 2
	for i, line := range lines {
		_, width := tinyfont.LineWidth(font, line)
		x := (Width - int16(width)) / 2
		// tinyfont draws from the baseline; a line's baseline sits about
		// four fifths of the line height below its top.
		baseline := top + lineHeight*int16(i) + lineHeight*4/5
		tinyfont.WriteLine(c, font, x, baseline, line, textColor)
	}
}

// shapeColor returns the background, border, or fill color at (x, y).
func shapeColor(x, y int16) color.RGBA {
	d := distanceOutside(x, y, 0)
	switch {
	case d > 0:
		return sprite.Background
	case distanceOutside(x, y, borderWidth) > 0:
		return borderColor
	default:
		return fillColor
	}
}

// distanceOutside reports how far (x, y) lies outside the rounded
// rectangle inset by inset pixels; zero or less means inside.
func distanceOutside(x, y, inset int16) int32 {
	r := int32(cornerRadius - inset)
	left, top := int32(inset), int32(inset)
	right, bottom := int32(Width-1-inset), int32(Height-1-inset)
	px, py := int32(x), int32(y)
	if px < left || px > right || py < top || py > bottom {
		return 1
	}
	cx := min(max(px, left+r), right-r)
	cy := min(max(py, top+r), bottom-r)
	dx, dy := px-cx, py-cy
	return dx*dx + dy*dy - r*r
}

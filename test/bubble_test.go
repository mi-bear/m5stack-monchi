package test

import (
	"encoding/binary"
	"image/color"
	"testing"

	"tinygo.org/x/tinyfont/proggy"

	"github.com/mi-bear/m5stack-monchi/internal/bubble"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

func canvasPixel(c *bubble.Canvas, x, y int) uint16 {
	return binary.BigEndian.Uint16(c.Pixels()[(y*bubble.Width+x)*2:])
}

func TestCanvasSetPixelIgnoresOutOfBounds(t *testing.T) {
	var c bubble.Canvas
	red := color.RGBA{R: 0xFF, A: 0xFF}
	for _, p := range [][2]int16{{-1, 0}, {0, -1}, {bubble.Width, 0}, {0, bubble.Height}} {
		c.SetPixel(p[0], p[1], red) // must not panic
	}
	c.SetPixel(3, 2, red)
	if got := canvasPixel(&c, 3, 2); got != 0xF800 {
		t.Fatalf("pixel = %#04x, want 0xF800", got)
	}
	if w, h := c.Size(); w != bubble.Width || h != bubble.Height {
		t.Fatalf("Size() = %d, %d", w, h)
	}
}

func TestRenderShape(t *testing.T) {
	var c bubble.Canvas
	bubble.Render(&c, &proggy.TinySZ8pt7b, "")
	bg := sprite.RGB565(sprite.Background)
	white := sprite.RGB565(color.RGBA{0xFF, 0xFF, 0xFF, 0xFF})
	if got := canvasPixel(&c, 0, 0); got != bg {
		t.Errorf("corner = %#04x, want background %#04x", got, bg)
	}
	if got := canvasPixel(&c, bubble.Width/2, bubble.Height/2); got != white {
		t.Errorf("center = %#04x, want white", got)
	}
	if got := canvasPixel(&c, bubble.Width/2, 0); got == bg || got == white {
		t.Errorf("top edge = %#04x, want border color", got)
	}
}

func TestRenderDrawsText(t *testing.T) {
	var empty, text bubble.Canvas
	bubble.Render(&empty, &proggy.TinySZ8pt7b, "")
	bubble.Render(&text, &proggy.TinySZ8pt7b, "HELLO\nMON")
	changed := 0
	for i := 0; i < len(text.Pixels()); i += 2 {
		if text.Pixels()[i] != empty.Pixels()[i] || text.Pixels()[i+1] != empty.Pixels()[i+1] {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("Render drew no text pixels")
	}
}

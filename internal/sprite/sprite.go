// Package sprite describes which lavender Monchi animations the firmware
// uses and how they are laid out in the converted sprite asset.
//
// Most rows come from the Codex v2 pet atlas (8 columns x 11 rows of
// 192x208 cells). The atlas state names do not match what this pet's art
// shows, so the animations here are named after the art. The beer
// animations come from separate one-row sheets with the same cell size.
package sprite

import (
	"image/color"
	"time"
)

const (
	CellWidth  = 192
	CellHeight = 208
	SheetWidth = CellWidth * 8

	// Width and Height are the on-screen size: 0.75x of a cell, which
	// leaves room for the speech bubble below on the 320x240 panel.
	Width         = 144
	Height        = 156
	BytesPerPixel = 2
	FrameBytes    = Width * Height * BytesPerPixel
)

// Background is the screen color that transparent pixels are blended onto.
var Background = color.RGBA{R: 0xFF, G: 0xF5, B: 0xE6, A: 0xFF}

// RGB565 converts c to the 16-bit color format of the LCD.
func RGB565(c color.RGBA) uint16 {
	return uint16(c.R>>3)<<11 | uint16(c.G>>2)<<5 | uint16(c.B>>3)
}

// Sheet identifies one source image in assets/source.
type Sheet uint8

const (
	Atlas      Sheet = iota // the Codex v2 pet atlas
	BeerCheers              // raising a beer mug
	BeerDrink               // gulping beer
	NumSheets  = iota
)

var sheets = [NumSheets]struct {
	file string
	rows int
}{
	Atlas:      {"spritesheet.png", 11},
	BeerCheers: {"beer-cheers-v2.png", 1},
	BeerDrink:  {"beer-drink-v2.png", 1},
}

// File returns the file name of s in assets/source.
func (s Sheet) File() string { return sheets[s].file }

// Height returns the height of s in pixels. Every sheet is SheetWidth wide.
func (s Sheet) Height() int { return sheets[s].rows * CellHeight }

// Anim identifies one animation.
type Anim uint8

const (
	Idle     Anim = iota // standing (atlas: idle)
	HandsUp              // both hands up (atlas: waving)
	Sleep                // sleeping on a pillow (atlas: jumping)
	Jump                 // jumping with joy (atlas: failed)
	Laptop               // typing on a laptop (atlas: waiting)
	Wave                 // raising one hand (atlas: running)
	Sit                  // sitting (atlas: review)
	Walk                 // walking to the left (atlas: row 1)
	Cheers               // raising a beer mug for a toast
	Drink                // gulping beer
	NumAnims = iota
)

// Spec says where an animation lives in the source sheets and how fast it
// plays.
type Spec struct {
	Sheet         Sheet
	Row           int
	Frames        int
	FrameDuration time.Duration
}

var specs = [NumAnims]Spec{
	Idle:    {Row: 0, Frames: 7, FrameDuration: 180 * time.Millisecond},
	HandsUp: {Row: 3, Frames: 4, FrameDuration: 200 * time.Millisecond},
	Sleep:   {Row: 4, Frames: 5, FrameDuration: 400 * time.Millisecond},
	Jump:    {Row: 5, Frames: 8, FrameDuration: 120 * time.Millisecond},
	Laptop:  {Row: 6, Frames: 6, FrameDuration: 150 * time.Millisecond},
	Wave:    {Row: 7, Frames: 6, FrameDuration: 160 * time.Millisecond},
	Sit:     {Row: 8, Frames: 6, FrameDuration: 250 * time.Millisecond},
	Walk:    {Row: 1, Frames: 8, FrameDuration: 120 * time.Millisecond},
	Cheers:  {Sheet: BeerCheers, Row: 0, Frames: 8, FrameDuration: 150 * time.Millisecond},
	Drink:   {Sheet: BeerDrink, Row: 0, Frames: 8, FrameDuration: 180 * time.Millisecond},
}

// Spec returns the layout and timing of a.
func (a Anim) Spec() Spec { return specs[a] }

// FrameIndex returns the position of frame within the converted asset,
// where animations are stored in Anim order.
func FrameIndex(a Anim, frame int) int {
	offset := 0
	for _, s := range specs[:a] {
		offset += s.Frames
	}
	return offset + frame
}

// TotalFrames returns the number of frames in the converted asset.
func TotalFrames() int { return FrameIndex(NumAnims-1, specs[NumAnims-1].Frames) }

// Mirror flips RGB565 pixels left to right, row by row. The atlas only
// has Monchi walking to the left, so walking right is drawn mirrored.
func Mirror(pixels []byte, width int) {
	rowBytes := width * BytesPerPixel
	for row := 0; row+rowBytes <= len(pixels); row += rowBytes {
		for l, r := row, row+rowBytes-BytesPerPixel; l < r; l, r = l+BytesPerPixel, r-BytesPerPixel {
			pixels[l], pixels[l+1], pixels[r], pixels[r+1] = pixels[r], pixels[r+1], pixels[l], pixels[l+1]
		}
	}
}

// Player tracks which frame of the current animation to show.
type Player struct {
	anim    Anim
	started time.Time
}

// Play switches to a and restarts it from its first frame.
func (p *Player) Play(a Anim, now time.Time) {
	p.anim, p.started = a, now
}

// Anim returns the animation being played.
func (p *Player) Anim() Anim { return p.anim }

// Frame returns the asset frame index to show at now. Animations loop.
func (p *Player) Frame(now time.Time) int {
	s := specs[p.anim]
	step := int(max(now.Sub(p.started), 0) / s.FrameDuration)
	return FrameIndex(p.anim, step%s.Frames)
}

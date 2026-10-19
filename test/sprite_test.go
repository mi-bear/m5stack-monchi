package test

import (
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/spriteconv"
)

func TestRGB565(t *testing.T) {
	cases := []struct {
		in   color.RGBA
		want uint16
	}{
		{color.RGBA{0, 0, 0, 0xFF}, 0x0000},
		{color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}, 0xFFFF},
		{color.RGBA{0xFF, 0, 0, 0xFF}, 0xF800},
		{color.RGBA{0, 0xFF, 0, 0xFF}, 0x07E0},
		{color.RGBA{0, 0, 0xFF, 0xFF}, 0x001F},
	}
	for _, c := range cases {
		if got := sprite.RGB565(c.in); got != c.want {
			t.Errorf("RGB565(%v) = %#04x, want %#04x", c.in, got, c.want)
		}
	}
}

func TestFrameIndexIsContiguous(t *testing.T) {
	next := 0
	for a := range sprite.Anim(sprite.NumAnims) {
		for f := range a.Spec().Frames {
			if got := sprite.FrameIndex(a, f); got != next {
				t.Fatalf("FrameIndex(%d, %d) = %d, want %d", a, f, got, next)
			}
			next++
		}
	}
	if sprite.TotalFrames() != next {
		t.Fatalf("TotalFrames() = %d, want %d", sprite.TotalFrames(), next)
	}
}

func TestSpecsFitSheets(t *testing.T) {
	for a := range sprite.Anim(sprite.NumAnims) {
		s := a.Spec()
		if s.Sheet >= sprite.NumSheets || s.Row < 0 || s.Row >= s.Sheet.Height()/sprite.CellHeight ||
			s.Frames < 1 || s.Frames > 8 || s.FrameDuration <= 0 {
			t.Errorf("anim %d has invalid spec %+v", a, s)
		}
	}
}

func TestPlayerLoops(t *testing.T) {
	start := time.Unix(0, 0)
	var p sprite.Player
	p.Play(sprite.Wave, start)
	s := sprite.Wave.Spec()
	cases := []struct {
		elapsed time.Duration
		frame   int
	}{
		{0, 0},
		{s.FrameDuration - 1, 0},
		{s.FrameDuration, 1},
		{time.Duration(s.Frames) * s.FrameDuration, 0},
		{-time.Second, 0}, // clock went backwards
	}
	for _, c := range cases {
		want := sprite.FrameIndex(sprite.Wave, c.frame)
		if got := p.Frame(start.Add(c.elapsed)); got != want {
			t.Errorf("elapsed %v: frame %d, want %d", c.elapsed, got, want)
		}
	}
	if p.Anim() != sprite.Wave {
		t.Fatalf("Anim() = %d", p.Anim())
	}
}

// blankSheets returns transparent sheets of the right size.
func blankSheets() [sprite.NumSheets]image.Image {
	var sheets [sprite.NumSheets]image.Image
	for s := range sprite.Sheet(sprite.NumSheets) {
		sheets[s] = image.NewNRGBA(image.Rect(0, 0, sprite.SheetWidth, s.Height()))
	}
	return sheets
}

// paintCell fills one cell of sheet with c.
func paintCell(sheet image.Image, row, col int, c color.NRGBA) {
	img := sheet.(*image.NRGBA)
	for y := range sprite.CellHeight {
		for x := range sprite.CellWidth {
			img.SetNRGBA(col*sprite.CellWidth+x, row*sprite.CellHeight+y, c)
		}
	}
}

func TestConvertRejectsWrongSize(t *testing.T) {
	sheets := blankSheets()
	sheets[sprite.BeerDrink] = image.NewNRGBA(image.Rect(0, 0, 10, 10))
	if _, err := spriteconv.Convert(sheets); err == nil || !strings.Contains(err.Error(), sprite.BeerDrink.File()) {
		t.Fatalf("err = %v, want one naming %s", err, sprite.BeerDrink.File())
	}
}

func TestConvertRejectsMissingSheet(t *testing.T) {
	sheets := blankSheets()
	sheets[sprite.BeerCheers] = nil
	if _, err := spriteconv.Convert(sheets); err == nil || !strings.Contains(err.Error(), sprite.BeerCheers.File()) {
		t.Fatalf("err = %v, want one naming %s", err, sprite.BeerCheers.File())
	}
}

func TestSheetFilesAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for s := range sprite.Sheet(sprite.NumSheets) {
		if s.File() == "" || seen[s.File()] {
			t.Errorf("sheet %d has file %q", s, s.File())
		}
		seen[s.File()] = true
	}
}

func pixelAt(data []byte, frame, x, y int) uint16 {
	off := frame*sprite.FrameBytes + (y*sprite.Width+x)*sprite.BytesPerPixel
	return binary.BigEndian.Uint16(data[off:])
}

func TestConvertBlendsOntoBackground(t *testing.T) {
	sheets := blankSheets()
	// Paint the first idle cell opaque red; leave everything else transparent.
	paintCell(sheets[sprite.Atlas], 0, 0, color.NRGBA{R: 0xFF, A: 0xFF})
	data, err := spriteconv.Convert(sheets)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != sprite.TotalFrames()*sprite.FrameBytes {
		t.Fatalf("got %d bytes", len(data))
	}
	if got := pixelAt(data, 0, sprite.Width/2, sprite.Height/2); got != 0xF800 {
		t.Errorf("opaque red pixel = %#04x, want 0xF800", got)
	}
	bg := sprite.RGB565(sprite.Background)
	if got := pixelAt(data, 1, 0, 0); got != bg {
		t.Errorf("transparent pixel = %#04x, want background %#04x", got, bg)
	}
}

func TestConvertAveragesHalfTransparent(t *testing.T) {
	sheets := blankSheets()
	paintCell(sheets[sprite.Atlas], 0, 0, color.NRGBA{A: 0x80}) // half-transparent black
	data, _ := spriteconv.Convert(sheets)
	got := pixelAt(data, 0, 10, 10)
	bg := sprite.RGB565(sprite.Background)
	if got == bg || got == 0 {
		t.Fatalf("half-transparent pixel = %#04x, want a blend of black and background", got)
	}
}

func TestConvertReadsEachAnimFromItsSheet(t *testing.T) {
	sheets := blankSheets()
	paintCell(sheets[sprite.BeerCheers], 0, 1, color.NRGBA{G: 0xFF, A: 0xFF})
	paintCell(sheets[sprite.BeerDrink], 0, 7, color.NRGBA{B: 0xFF, A: 0xFF})
	data, err := spriteconv.Convert(sheets)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		frame int
		want  uint16
	}{
		{sprite.FrameIndex(sprite.Cheers, 1), 0x07E0},
		{sprite.FrameIndex(sprite.Drink, 7), 0x001F},
		{sprite.FrameIndex(sprite.Cheers, 0), sprite.RGB565(sprite.Background)},
		{sprite.FrameIndex(sprite.Idle, 1), sprite.RGB565(sprite.Background)},
	}
	for _, c := range cases {
		if got := pixelAt(data, c.frame, sprite.Width/2, sprite.Height/2); got != c.want {
			t.Errorf("frame %d: pixel = %#04x, want %#04x", c.frame, got, c.want)
		}
	}
}

func TestMirrorFlipsEachRow(t *testing.T) {
	const width = 3
	// Row 0: 0x0102 0x0304 0x0506, row 1: 0x0708 0x090A 0x0B0C.
	pixels := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	sprite.Mirror(pixels, width)
	want := []byte{5, 6, 3, 4, 1, 2, 11, 12, 9, 10, 7, 8}
	if string(pixels) != string(want) {
		t.Fatalf("Mirror = %v, want %v", pixels, want)
	}
}

func TestMirrorOddWidthKeepsCenter(t *testing.T) {
	pixels := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10} // one row of 5 pixels
	sprite.Mirror(pixels, 5)
	want := []byte{9, 10, 7, 8, 5, 6, 3, 4, 1, 2}
	if string(pixels) != string(want) {
		t.Fatalf("Mirror = %v, want %v", pixels, want)
	}
}

func TestMirrorTwiceRestoresFrame(t *testing.T) {
	frame := make([]byte, sprite.FrameBytes)
	for i := range frame {
		frame[i] = byte(i * 7)
	}
	orig := append([]byte{}, frame...)
	sprite.Mirror(frame, sprite.Width)
	if string(frame) == string(orig) {
		t.Fatal("Mirror did not change an asymmetric frame")
	}
	sprite.Mirror(frame, sprite.Width)
	if string(frame) != string(orig) {
		t.Fatal("Mirror twice did not restore the frame")
	}
}

func TestMirrorEmpty(t *testing.T) {
	sprite.Mirror(nil, sprite.Width) // must not panic
}

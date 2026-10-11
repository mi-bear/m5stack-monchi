//go:build tinygo

package cores3

import (
	"fmt"
	"machine"
	"time"
)

const (
	LCDWidth  = 320
	LCDHeight = 240

	lcdSCK  = machine.GPIO36
	lcdMOSI = machine.GPIO37
	// GPIO35 is shared between MISO and D/C on the CoreS3. We never read
	// from the panel, so it is used as D/C only.
	lcdDC              = machine.GPIO35
	lcdCS              = machine.GPIO3
	lcdSPIFrequencyHz  = 40_000_000
	lcdLineBufferBytes = LCDWidth * 2

	cmdSoftwareReset = 0x01
	cmdSleepOut      = 0x11
	cmdInversionOn   = 0x21
	cmdDisplayOn     = 0x29
	cmdColumnAddress = 0x2A
	cmdRowAddress    = 0x2B
	cmdMemoryWrite   = 0x2C
	cmdMemoryAccess  = 0x36
	cmdPixelFormat   = 0x3A

	pixelFormatRGB565 = 0x55
	// madctlBGR keeps the native 320x240 landscape scan with BGR order.
	// Derived from M5GFX (rotation 1 + offset_rotation 3 = 0, rgb_order
	// false); not yet confirmed on hardware.
	madctlBGR = 0x08

	resetDelay   = 120 * time.Millisecond
	displayDelay = 20 * time.Millisecond
)

// LCD drives the ILI9342C panel over SPI. Pixel data is big-endian RGB565.
type LCD struct {
	spi  *machine.SPI
	line [lcdLineBufferBytes]byte
}

// NewLCD configures SPI and initializes the panel. Call NewBoard first so
// that the panel is powered and out of reset.
func NewLCD() (*LCD, error) {
	spi := machine.SPI0
	err := spi.Configure(machine.SPIConfig{
		Frequency: lcdSPIFrequencyHz,
		SCK:       lcdSCK,
		SDO:       lcdMOSI,
		SDI:       machine.NoPin,
		CS:        machine.NoPin,
		Mode:      0,
	})
	if err != nil {
		return nil, fmt.Errorf("configure LCD SPI: %w", err)
	}
	lcdDC.Configure(machine.PinConfig{Mode: machine.PinOutput})
	lcdCS.Configure(machine.PinConfig{Mode: machine.PinOutput})
	lcdCS.High()

	l := &LCD{spi: spi}
	steps := []struct {
		cmd   byte
		data  []byte
		delay time.Duration
	}{
		{cmdSoftwareReset, nil, resetDelay},
		{cmdSleepOut, nil, resetDelay},
		{cmdPixelFormat, []byte{pixelFormatRGB565}, 0},
		{cmdMemoryAccess, []byte{madctlBGR}, 0},
		{cmdInversionOn, nil, 0},
		{cmdDisplayOn, nil, displayDelay},
	}
	for _, s := range steps {
		if err := l.command(s.cmd, s.data); err != nil {
			return nil, fmt.Errorf("LCD command %#02x: %w", s.cmd, err)
		}
		time.Sleep(s.delay)
	}
	return l, nil
}

func (l *LCD) command(cmd byte, data []byte) error {
	lcdCS.Low()
	defer lcdCS.High()
	lcdDC.Low()
	if err := l.spi.Tx([]byte{cmd}, nil); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	lcdDC.High()
	return l.spi.Tx(data, nil)
}

func (l *LCD) setWindow(x, y, w, h int16) error {
	x1, y1 := x+w-1, y+h-1
	if err := l.command(cmdColumnAddress, []byte{byte(x >> 8), byte(x), byte(x1 >> 8), byte(x1)}); err != nil {
		return err
	}
	return l.command(cmdRowAddress, []byte{byte(y >> 8), byte(y), byte(y1 >> 8), byte(y1)})
}

// DrawRGB565 copies a w x h block of big-endian RGB565 pixels to (x, y).
func (l *LCD) DrawRGB565(x, y, w, h int16, pixels []byte) error {
	if len(pixels) != int(w)*int(h)*2 {
		return fmt.Errorf("DrawRGB565: got %d bytes for %dx%d", len(pixels), w, h)
	}
	if err := l.setWindow(x, y, w, h); err != nil {
		return err
	}
	if err := l.command(cmdMemoryWrite, nil); err != nil {
		return err
	}
	lcdCS.Low()
	defer lcdCS.High()
	lcdDC.High()
	return l.spi.Tx(pixels, nil)
}

// FillRect paints a w x h rectangle at (x, y) with one RGB565 color.
func (l *LCD) FillRect(x, y, w, h int16, color uint16) error {
	if w <= 0 || h <= 0 || w > LCDWidth {
		return fmt.Errorf("FillRect: invalid size %dx%d", w, h)
	}
	row := l.line[:int(w)*2]
	for i := 0; i < len(row); i += 2 {
		row[i], row[i+1] = byte(color>>8), byte(color)
	}
	if err := l.setWindow(x, y, w, h); err != nil {
		return err
	}
	if err := l.command(cmdMemoryWrite, nil); err != nil {
		return err
	}
	lcdCS.Low()
	defer lcdCS.High()
	lcdDC.High()
	for range h {
		if err := l.spi.Tx(row, nil); err != nil {
			return err
		}
	}
	return nil
}

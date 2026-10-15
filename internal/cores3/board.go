//go:build tinygo

// Package cores3 brings up the M5Stack CoreS3 / CoreS3-Lite peripherals:
// power (AXP2101), IO expander (AW9523), LCD (ILI9342C), touch (FT6336U),
// microphone (ES7210) and accelerometer (BMI270).
//
// TinyGo has no board definition for the CoreS3, so pins and register
// values are ported from M5GFX (src/M5GFX.cpp, CoreS3 autodetect) and
// M5Unified (src/utility/Power_Class.inl, src/M5Unified.inl).
package cores3

import (
	"fmt"
	"machine"
	"time"
)

const (
	axp2101Addr = 0x34
	aw9523Addr  = 0x58

	i2cFrequencyHz = 400_000
	internalSDA    = machine.GPIO12
	internalSCL    = machine.GPIO11

	aw9523ChipIDReg = 0x10
	aw9523ChipID    = 0x23

	// AW9523 port 0 bit that powers the ES7210 microphone path (M5Unified
	// _microphone_enabled_cb_cores3).
	aw9523MicEnableBit = 1 << 2

	axp2101LDOEnableReg = 0x90
	axp2101DLDO1Enable  = 1 << 7 // LCD backlight
	axp2101DLDO1Voltage = 0x99
	// M5GFX Light_M5StackCoreS3 maps brightness 0-255 to DLDO1 steps.
	backlightOffset = 641
	backlightShift  = 5

	powerSettle = 50 * time.Millisecond
)

type regValue struct{ reg, value uint8 }

// AW9523 setup from M5GFX autodetect: LCD reset released, boost enabled,
// pins in push-pull GPIO mode.
var aw9523Init = []regValue{
	{0x04, 0b0001_1000}, // CONFIG_P0 direction
	{0x05, 0b0000_1100}, // CONFIG_P1 direction
	{0x11, 0b0001_0000}, // GCR: port 0 push-pull
	{0x12, 0xFF},        // LEDMODE_P0: GPIO mode
	{0x13, 0xFF},        // LEDMODE_P1: GPIO mode
}

// AXP2101 LDO setup from M5Unified Power_Class::begin. Voltages are
// 0.5 V + 0.1 V per step, so 28 means 3.3 V.
var axp2101Init = []regValue{
	{0x90, 0xBF}, // enable ALDO1-4, BLDO1-2, DLDO1
	{0x93, 28},   // ALDO2 3.3 V: ES7210 microphone ADC
	{0x94, 28},   // ALDO3 3.3 V: camera
	{0x95, 28},   // ALDO4 3.3 V: TF card
}

// Board owns the internal I2C bus shared by the CoreS3 chips.
type Board struct {
	i2c *machine.I2C
}

// NewBoard configures the internal I2C bus and powers up the LCD and
// microphone rails.
func NewBoard() (*Board, error) {
	bus := machine.I2C0
	err := bus.Configure(machine.I2CConfig{Frequency: i2cFrequencyHz, SDA: internalSDA, SCL: internalSCL})
	if err != nil {
		return nil, fmt.Errorf("configure internal I2C: %w", err)
	}
	b := &Board{i2c: bus}
	if err := b.powerUp(); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Board) powerUp() error {
	id, err := b.readReg(aw9523Addr, aw9523ChipIDReg)
	if err != nil {
		return fmt.Errorf("read AW9523 chip ID: %w", err)
	}
	if id != aw9523ChipID {
		return fmt.Errorf("AW9523 chip ID is %#02x, want %#02x", id, aw9523ChipID)
	}
	// Output port 0: touch reset, bus power, speaker amp reset released.
	if err := b.setBits(aw9523Addr, 0x02, 0b0000_0111); err != nil {
		return fmt.Errorf("set AW9523 port 0: %w", err)
	}
	// Output port 1: boost enable, LCD reset and camera reset released.
	if err := b.setBits(aw9523Addr, 0x03, 0b1000_0011); err != nil {
		return fmt.Errorf("set AW9523 port 1: %w", err)
	}
	if err := b.writeAll(aw9523Addr, aw9523Init); err != nil {
		return fmt.Errorf("init AW9523: %w", err)
	}
	// Keep DCDC under-voltage from cutting power while rails come up.
	if err := b.clearBits(axp2101Addr, 0x23, 0x1F); err != nil {
		return fmt.Errorf("disable AXP2101 DCDC UVP: %w", err)
	}
	if err := b.writeAll(axp2101Addr, axp2101Init); err != nil {
		return fmt.Errorf("init AXP2101: %w", err)
	}
	time.Sleep(powerSettle)
	return nil
}

// SetBacklight sets the LCD backlight; 0 turns it off.
func (b *Board) SetBacklight(brightness uint8) error {
	if brightness == 0 {
		return b.clearBits(axp2101Addr, axp2101LDOEnableReg, axp2101DLDO1Enable)
	}
	level := uint8((uint16(brightness) + backlightOffset) >> backlightShift)
	if err := b.writeReg(axp2101Addr, axp2101DLDO1Voltage, level); err != nil {
		return fmt.Errorf("set backlight level: %w", err)
	}
	return b.setBits(axp2101Addr, axp2101LDOEnableReg, axp2101DLDO1Enable)
}

func (b *Board) writeReg(addr, reg, value uint8) error {
	return b.i2c.WriteRegister(addr, reg, []byte{value})
}

func (b *Board) readReg(addr, reg uint8) (uint8, error) {
	var buf [1]byte
	err := b.i2c.ReadRegister(addr, reg, buf[:])
	return buf[0], err
}

func (b *Board) writeAll(addr uint8, values []regValue) error {
	for _, v := range values {
		if err := b.writeReg(addr, v.reg, v.value); err != nil {
			return fmt.Errorf("write reg %#02x: %w", v.reg, err)
		}
	}
	return nil
}

func (b *Board) setBits(addr, reg, mask uint8) error {
	v, err := b.readReg(addr, reg)
	if err != nil {
		return err
	}
	return b.writeReg(addr, reg, v|mask)
}

func (b *Board) clearBits(addr, reg, mask uint8) error {
	v, err := b.readReg(addr, reg)
	if err != nil {
		return err
	}
	return b.writeReg(addr, reg, v&^mask)
}

//go:build tinygo

package cores3

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/mi-bear/m5stack-monchi/internal/tilt"
)

// BMI270 registers. The init sequence follows M5Unified
// (src/utility/imu/BMI270_Class.inl, BMI270_Class::begin).
const (
	bmi270Addr = 0x69

	bmi270ChipIDReg         = 0x00
	bmi270ChipID            = 0x24
	bmi270AccXLSBReg        = 0x0C
	bmi270InternalStatusReg = 0x21
	bmi270AccConfReg        = 0x40
	bmi270InitCtrlReg       = 0x59
	bmi270InitAddr0Reg      = 0x5B
	bmi270InitDataReg       = 0x5E
	bmi270PwrConfReg        = 0x7C
	bmi270PwrCtrlReg        = 0x7D
	bmi270CmdReg            = 0x7E

	bmi270SoftReset = 0xB6
	// bmi270InitOK is the message field of INTERNAL_STATUS after the config
	// file has been loaded.
	bmi270InitOK       = 0x01
	bmi270MessageMask  = 0x0F
	bmi270AccEnable    = 0x04
	bmi270AccConf100Hz = 0xA8 // ODR 100 Hz, normal filter, performance mode

	// The config file is written in chunks, so that the I2C driver does not
	// allocate a buffer for all of it at once.
	bmi270ChunkBytes = 128
	// INIT_ADDR counts 16-bit words; the low 4 bits go to INIT_ADDR_0 and
	// the rest to INIT_ADDR_1.
	bmi270InitAddrLowBits = 4

	bmi270ResetDelay   = 2 * time.Millisecond
	bmi270PowerDelay   = 1 * time.Millisecond
	bmi270InitPoll     = 5 * time.Millisecond
	bmi270InitAttempts = 30
)

// bmi270Config is the feature engine firmware from Bosch BMI270_SensorAPI
// v2.86.1 (bmi270.c, bmi270_config_file), under the BSD-3-Clause license in
// LICENSE.bmi270. A string keeps it in flash.
//
//go:embed bmi270_config.bin
var bmi270Config string

// IMU reads the BMI270 accelerometer.
type IMU struct {
	board *Board
}

// NewIMU loads the BMI270 config file and turns on the accelerometer.
func (b *Board) NewIMU() (*IMU, error) {
	id, err := b.readReg(bmi270Addr, bmi270ChipIDReg)
	if err != nil {
		return nil, fmt.Errorf("read BMI270 chip ID: %w", err)
	}
	if id != bmi270ChipID {
		return nil, fmt.Errorf("BMI270 chip ID is %#02x, want %#02x", id, bmi270ChipID)
	}
	if err := b.writeReg(bmi270Addr, bmi270CmdReg, bmi270SoftReset); err != nil {
		return nil, fmt.Errorf("reset BMI270: %w", err)
	}
	time.Sleep(bmi270ResetDelay)
	// Advanced power save must be off while the config file is written.
	if err := b.writeReg(bmi270Addr, bmi270PwrConfReg, 0x00); err != nil {
		return nil, fmt.Errorf("disable BMI270 power save: %w", err)
	}
	time.Sleep(bmi270PowerDelay)
	if err := b.loadBMI270Config(); err != nil {
		return nil, err
	}
	if err := b.writeAll(bmi270Addr, []regValue{
		{bmi270AccConfReg, bmi270AccConf100Hz},
		{bmi270PwrCtrlReg, bmi270AccEnable},
	}); err != nil {
		return nil, fmt.Errorf("enable BMI270 accelerometer: %w", err)
	}
	return &IMU{board: b}, nil
}

func (b *Board) loadBMI270Config() error {
	if err := b.writeReg(bmi270Addr, bmi270InitCtrlReg, 0x00); err != nil {
		return fmt.Errorf("start BMI270 config load: %w", err)
	}
	var buf [1 + bmi270ChunkBytes]byte
	buf[0] = bmi270InitDataReg
	for offset := 0; offset < len(bmi270Config); offset += bmi270ChunkBytes {
		words := offset / 2
		addr := []byte{byte(words & (1<<bmi270InitAddrLowBits - 1)), byte(words >> bmi270InitAddrLowBits)}
		if err := b.i2c.WriteRegister(bmi270Addr, bmi270InitAddr0Reg, addr); err != nil {
			return fmt.Errorf("set BMI270 config address %d: %w", offset, err)
		}
		n := copy(buf[1:], bmi270Config[offset:])
		if err := b.i2c.Tx(bmi270Addr, buf[:1+n], nil); err != nil {
			return fmt.Errorf("write BMI270 config at %d: %w", offset, err)
		}
	}
	if err := b.writeReg(bmi270Addr, bmi270InitCtrlReg, 0x01); err != nil {
		return fmt.Errorf("finish BMI270 config load: %w", err)
	}
	return b.waitBMI270Init()
}

func (b *Board) waitBMI270Init() error {
	var status uint8
	for range bmi270InitAttempts {
		time.Sleep(bmi270InitPoll)
		var err error
		status, err = b.readReg(bmi270Addr, bmi270InternalStatusReg)
		if err != nil {
			return fmt.Errorf("read BMI270 internal status: %w", err)
		}
		if status&bmi270MessageMask == bmi270InitOK {
			return nil
		}
	}
	return fmt.Errorf("BMI270 did not accept its config file (internal status %#02x)", status)
}

// Accel reads the accelerometer in raw counts (4096 per g at the default
// range of ±8 g).
func (m *IMU) Accel() (tilt.Accel, error) {
	var buf [6]byte
	if err := m.board.i2c.ReadRegister(bmi270Addr, bmi270AccXLSBReg, buf[:]); err != nil {
		return tilt.Accel{}, fmt.Errorf("read BMI270 accel: %w", err)
	}
	return tilt.Accel{
		X: int16(binary.LittleEndian.Uint16(buf[0:])),
		Y: int16(binary.LittleEndian.Uint16(buf[2:])),
		Z: int16(binary.LittleEndian.Uint16(buf[4:])),
	}, nil
}

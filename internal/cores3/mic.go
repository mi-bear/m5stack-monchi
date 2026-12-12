//go:build tinygo

package cores3

import (
	"device/esp"
	"fmt"
	"machine"
	"runtime/volatile"
	"time"
	"unsafe"
)

const (
	es7210Addr = 0x40

	micMCLK = machine.GPIO0
	micBCK  = machine.GPIO34
	micWS   = machine.GPIO33
	micDIN  = machine.GPIO14

	// i2s0MCLKOutSignal is I2S0_MCLK_OUT_IDX in the ESP32-S3 GPIO matrix
	// (IDF soc/esp32s3/include/soc/gpio_sig_map.h). TinyGo's I2S does not
	// output MCLK, but the ES7210 needs it, so the signal is routed here.
	i2s0MCLKOutSignal = 23

	// GPIO_FUNC0_OUT_SEL_CFG_REG selects the signal that GPIO0 outputs. It is
	// addressed by offset because its name in device/esp differs between
	// TinyGo 0.45.0 (FUNC0_OUT_SEL_CFG) and later (FUNC_OUT_SEL_CFG[0]).
	gpioFunc0OutSelOffset = 0x554
	gpioFuncOutSelMask    = 0x1ff

	es7210ResetDelay = 10 * time.Millisecond
	// stereoBlockFrames matches one 10 ms voice frame shift at 16 kHz.
	stereoBlockFrames = 160
)

// ES7210 setup from M5Unified _microphone_enabled_cb_cores3: 16-bit I2S,
// MIC1 and MIC2 enabled with the M5Unified gain.
var es7210Init = []regValue{
	{0x00, 0xFF}, // reset
	{0x00, 0x41}, // RESET_CTL
	{0x01, 0x1F}, // CLK_ON_OFF
	{0x06, 0x00}, // DIGITAL_PDN
	{0x07, 0x20}, // ADC_OSR
	{0x08, 0x10}, // MODE_CFG
	{0x09, 0x30}, // TCT0_CHPINI
	{0x0A, 0x30}, // TCT1_CHPINI
	{0x20, 0x0A}, // ADC34_HPF2
	{0x21, 0x2A}, // ADC34_HPF1
	{0x22, 0x0A}, // ADC12_HPF2
	{0x23, 0x2A}, // ADC12_HPF1
	{0x02, 0xC1}, // MAINCLK
	{0x04, 0x01}, // LRCK_DIVH
	{0x05, 0x00}, // LRCK_DIVL
	{0x11, 0x60}, // SDP_INTERFACE1: 16-bit I2S
	{0x40, 0x42}, // ANALOG_SYS
	{0x41, 0x70}, // MICBIAS12
	{0x42, 0x70}, // MICBIAS34
	{0x43, 0x1B}, // MIC1_GAIN
	{0x44, 0x1B}, // MIC2_GAIN
	{0x45, 0x00}, // MIC3_GAIN
	{0x46, 0x00}, // MIC4_GAIN
	{0x47, 0x00}, // MIC1_LP
	{0x48, 0x00}, // MIC2_LP
	{0x49, 0x00}, // MIC3_LP
	{0x4A, 0x00}, // MIC4_LP
	{0x4B, 0x00}, // MIC12_PDN
	{0x4C, 0xFF}, // MIC34_PDN: MIC3 and MIC4 off
	{0x01, 0x14}, // CLK_ON_OFF
}

// Mic reads 16 kHz mono audio from the ES7210.
type Mic struct {
	i2s    *machine.I2S
	stereo [stereoBlockFrames]uint32
}

// NewMic starts I2S with MCLK on GPIO0 and configures the ES7210.
func (b *Board) NewMic(sampleRateHz uint32) (*Mic, error) {
	if err := b.setBits(aw9523Addr, 0x02, aw9523MicEnableBit); err != nil {
		return nil, fmt.Errorf("enable microphone power: %w", err)
	}
	i2s := &machine.I2S0
	err := i2s.Configure(machine.I2SConfig{
		SCK:            micBCK,
		WS:             micWS,
		SDO:            machine.NoPin,
		SDI:            micDIN,
		Mode:           machine.I2SModeReceiver,
		Standard:       machine.I2StandardPhilips,
		DataFormat:     machine.I2SDataFormat16bit,
		AudioFrequency: sampleRateHz,
		Stereo:         true,
	})
	if err != nil {
		return nil, fmt.Errorf("configure I2S: %w", err)
	}
	micMCLK.Configure(machine.PinConfig{Mode: machine.PinOutput})
	outSel := (*volatile.Register32)(unsafe.Add(unsafe.Pointer(esp.GPIO), gpioFunc0OutSelOffset))
	outSel.ReplaceBits(i2s0MCLKOutSignal, gpioFuncOutSelMask, 0)

	if err := b.writeReg(es7210Addr, es7210Init[0].reg, es7210Init[0].value); err != nil {
		return nil, fmt.Errorf("reset ES7210: %w", err)
	}
	time.Sleep(es7210ResetDelay)
	if err := b.writeAll(es7210Addr, es7210Init[1:]); err != nil {
		return nil, fmt.Errorf("init ES7210: %w", err)
	}
	return &Mic{i2s: i2s}, nil
}

// Discard drops the samples that arrived while nobody was reading, so that
// the next Read starts with sound from now. When its buffers are full,
// TinyGo keeps the oldest 32 ms and drops newer samples, so without this a
// recording would begin with sound from before the screen was touched.
func (m *Mic) Discard() {
	m.i2s.Enable(false)
	m.i2s.Enable(true)
}

// Read fills dst with mono samples, averaging the two microphones.
// len(dst) must be a multiple of stereoBlockFrames.
func (m *Mic) Read(dst []int16) error {
	if len(dst)%stereoBlockFrames != 0 {
		return fmt.Errorf("mic read of %d samples is not a multiple of %d", len(dst), stereoBlockFrames)
	}
	for off := 0; off < len(dst); off += stereoBlockFrames {
		if _, err := m.i2s.ReadStereo(m.stereo[:]); err != nil {
			return fmt.Errorf("read I2S: %w", err)
		}
		for i, frame := range m.stereo {
			left, right := int32(int16(frame>>16)), int32(int16(frame))
			dst[off+i] = int16((left + right) / 2)
		}
	}
	return nil
}

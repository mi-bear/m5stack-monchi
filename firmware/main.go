//go:build tinygo

// Command firmware runs lavender Monchi on the M5Stack CoreS3-Lite.
//
// Tap the screen and say one of the enrolled phrases; Monchi answers with
// an animation and a speech bubble. When some phrases in phrases.json have
// no templates yet, the firmware starts in enrollment mode for just those
// phrases and prints the recordings over USB serial (see tools/enroll).
//
// Holding the screen during boot cannot trigger anything: the touch
// controller takes a finger that is already there as its baseline and does
// not report it.
package main

import (
	"time"

	"github.com/mi-bear/m5stack-monchi/assets"
	"github.com/mi-bear/m5stack-monchi/assets/font"
	"github.com/mi-bear/m5stack-monchi/internal/bubble"
	"github.com/mi-bear/m5stack-monchi/internal/cores3"
	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

const (
	spriteX = (cores3.LCDWidth - sprite.Width) / 2
	spriteY = 2
	bubbleX = (cores3.LCDWidth - bubble.Width) / 2
	bubbleY = cores3.LCDHeight - bubble.Height - 2

	backlightBrightness = 200
	// maxRecordSamples keeps every recording within voice.MaxFrames.
	maxRecordSamples = (voice.MaxFrames - 2) * voice.FrameShift
	replyDuration    = 4 * time.Second
	noticeDuration   = 2 * time.Second
	touchPollPeriod  = 20 * time.Millisecond
	fatalRetryPeriod = 2 * time.Second
)

type app struct {
	board        *cores3.Board
	lcd          *cores3.LCD
	mic          *cores3.Mic
	canvas       bubble.Canvas
	player       sprite.Player
	shownFrame   int
	framePixels  [sprite.FrameBytes]byte
	extractor    *voice.Extractor
	recording    []int16
	features     voice.Features
	scratch      voice.Features
	templates    voice.TemplateSet
	conversation dialogue.Conversation
}

func main() {
	a, err := newApp()
	if err != nil {
		halt(err)
	}
	if missing := dialogue.Missing(a.templates.Keys()); len(missing) > 0 {
		a.enroll(missing)
	}
	a.converse()
}

// halt reports a startup error over serial forever, because the LCD may
// not be usable yet.
func halt(err error) {
	for {
		println("fatal:", err.Error())
		time.Sleep(fatalRetryPeriod)
	}
}

func newApp() (*app, error) {
	board, err := cores3.NewBoard()
	if err != nil {
		return nil, err
	}
	if err := board.SetBacklight(backlightBrightness); err != nil {
		return nil, err
	}
	lcd, err := cores3.NewLCD()
	if err != nil {
		return nil, err
	}
	if err := lcd.FillRect(0, 0, cores3.LCDWidth, cores3.LCDHeight, sprite.RGB565(sprite.Background)); err != nil {
		return nil, err
	}
	mic, err := board.NewMic(voice.SampleRateHz)
	if err != nil {
		return nil, err
	}
	templates, err := voice.ParseTemplateSet(assets.Templates())
	if err != nil {
		return nil, err
	}
	return &app{
		board:      board,
		lcd:        lcd,
		mic:        mic,
		shownFrame: -1,
		extractor:  voice.NewExtractor(),
		recording:  make([]int16, maxRecordSamples),
		features:   make(voice.Features, 0, voice.MaxFrames),
		scratch:    make(voice.Features, voice.MaxFrames),
		templates:  templates,
	}, nil
}

func (a *app) converse() {
	for {
		a.show(dialogue.PromptText, sprite.Idle)
		a.waitForTap()
		features := a.listen()
		var reply dialogue.Reply
		if features == nil {
			reply = a.conversation.Respond("", false)
		} else {
			result := voice.Best(features, a.templates, a.scratch)
			println("match:", result.Key, "distance:", result.Distance, "accepted:", result.Accepted)
			reply = a.conversation.Respond(result.Key, result.Accepted)
		}
		a.show(reply.Text, reply.Anim)
		a.animateFor(replyDuration)
	}
}

// listen records one utterance and returns its features, or nil when no
// speech was heard.
func (a *app) listen() voice.Features {
	a.show(dialogue.ListeningText, sprite.Wave)
	speech, err := a.record()
	if err != nil {
		println("record:", err.Error())
		return nil
	}
	if speech == nil {
		return nil
	}
	a.show(dialogue.ThinkingText, sprite.Laptop)
	return a.extractor.MFCC(speech, a.features)
}

// record reads the microphone until the speaker stops or the buffer is
// full. The sprite is not animated meanwhile: an LCD update takes longer
// than the I2S buffers last, and samples would be dropped.
func (a *app) record() ([]int16, error) {
	a.mic.Discard()
	samples, err := voice.Capture(a.recording, a.mic.Read)
	if err != nil {
		return nil, err
	}
	printLevels(samples)
	return voice.TrimSilence(samples), nil
}

// printLevels reports how loud a recording was, for tuning
// voice.MinSpeechRMS on the device.
func printLevels(samples []int16) {
	var peakRMS float32
	low, high := int16(0), int16(0)
	for i := 0; i+voice.FrameShift <= len(samples); i += voice.FrameShift {
		block := samples[i : i+voice.FrameShift]
		peakRMS = max(peakRMS, voice.RMS(block))
		for _, s := range block {
			low, high = min(low, s), max(high, s)
		}
	}
	println("record: samples", len(samples), "peak rms", int(peakRMS), "min", low, "max", high, "threshold", voice.MinSpeechRMS)
}

// show replaces the bubble text and starts anim.
func (a *app) show(text string, anim sprite.Anim) {
	bubble.Render(&a.canvas, &font.Rounded18, text)
	if err := a.lcd.DrawRGB565(bubbleX, bubbleY, bubble.Width, bubble.Height, a.canvas.Pixels()); err != nil {
		println("draw bubble:", err.Error())
	}
	a.player.Play(anim, time.Now())
	a.shownFrame = -1
	a.drawFrame()
}

func (a *app) drawFrame() {
	frame := a.player.Frame(time.Now())
	if frame == a.shownFrame {
		return
	}
	a.shownFrame = frame
	if err := sprite.DecodeFrame(assets.Sprites(), frame, a.framePixels[:]); err != nil {
		println("decode sprite:", err.Error())
		return
	}
	if err := a.lcd.DrawRGB565(spriteX, spriteY, sprite.Width, sprite.Height, a.framePixels[:]); err != nil {
		println("draw sprite:", err.Error())
	}
}

func (a *app) animateFor(d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); {
		a.drawFrame()
		time.Sleep(touchPollPeriod)
	}
}

// waitForTap animates until the screen is released and then touched.
func (a *app) waitForTap() {
	for _, want := range []bool{false, true} {
		for {
			touched, err := a.board.Touched()
			if err != nil {
				println("touch:", err.Error())
			}
			if err == nil && touched == want {
				break
			}
			a.drawFrame()
			time.Sleep(touchPollPeriod)
		}
	}
}

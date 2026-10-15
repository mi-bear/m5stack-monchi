//go:build tinygo

// Command firmware runs lavender Monchi on the M5Stack CoreS3-Lite.
//
// Tap the screen and say one of the enrolled phrases; Monchi answers with
// an animation and a speech bubble. Lay the device down and Monchi
// sleeps; roll it to the left or right and Monchi walks that way. Monchi
// only talks while the device stands upright and level.
//
// When some phrases in phrases.json have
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
	"github.com/mi-bear/m5stack-monchi/internal/tilt"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

const (
	centerSpriteX = (cores3.LCDWidth - sprite.Width) / 2
	maxSpriteX    = cores3.LCDWidth - sprite.Width
	spriteY       = 2
	bubbleX       = (cores3.LCDWidth - bubble.Width) / 2
	bubbleY       = cores3.LCDHeight - bubble.Height - 2
	// walkStepPx is how far Monchi moves per walk frame: 6 px every
	// 120 ms is 50 px/s, so crossing the screen takes about 3.5 s.
	walkStepPx = 6

	backlightBrightness = 200
	// maxRecordSamples keeps every recording within voice.MaxFrames.
	maxRecordSamples = (voice.MaxFrames - 2) * voice.FrameShift
	replyDuration    = 4 * time.Second
	noticeDuration   = 2 * time.Second
	touchPollPeriod  = 20 * time.Millisecond
	fatalRetryPeriod = 2 * time.Second
)

type app struct {
	board *cores3.Board
	lcd   *cores3.LCD
	mic   *cores3.Mic
	// imu is nil when the BMI270 failed to start; Monchi then stays
	// upright and can still talk.
	imu          *cores3.IMU
	detector     tilt.Detector
	wasTouched   bool
	canvas       bubble.Canvas
	player       sprite.Player
	shownFrame   int
	spriteX      int16
	facingRight  bool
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
	a.run()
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
	imu, err := board.NewIMU()
	if err != nil {
		println("imu:", err.Error())
	}
	return &app{
		board:      board,
		lcd:        lcd,
		mic:        mic,
		imu:        imu,
		shownFrame: -1,
		spriteX:    centerSpriteX,
		extractor:  voice.NewExtractor(),
		recording:  make([]int16, maxRecordSamples),
		features:   make(voice.Features, 0, voice.MaxFrames),
		scratch:    make(voice.Features, voice.MaxFrames),
		templates:  templates,
	}, nil
}

// run follows how the device is held, and talks when it stands upright
// and the screen is tapped.
func (a *app) run() {
	pose := tilt.Upright
	a.enterPose(pose)
	for {
		if next := a.readPose(); next != pose {
			pose = next
			a.enterPose(pose)
		}
		// Touch is read in every pose, so that a finger put down while
		// Monchi sleeps or walks does not count as a tap later.
		if a.tapped() && pose == tilt.Upright {
			a.talk()
			a.enterPose(pose)
		}
		switch pose {
		case tilt.Left:
			a.walk(-walkStepPx)
		case tilt.Right:
			a.walk(walkStepPx)
		default:
			a.drawFrame()
		}
		time.Sleep(touchPollPeriod)
	}
}

func (a *app) readPose() tilt.Pose {
	if a.imu == nil {
		return tilt.Upright
	}
	accel, err := a.imu.Accel()
	if err != nil {
		println("imu:", err.Error())
		return a.detector.Pose()
	}
	before := a.detector.Pose()
	pose := a.detector.Update(accel, time.Now())
	if pose != before {
		// The accel values tell which way the axes point on the device.
		println("pose:", pose, "accel:", accel.X, accel.Y, accel.Z)
	}
	return pose
}

func (a *app) enterPose(pose tilt.Pose) {
	a.facingRight = pose == tilt.Right
	switch pose {
	case tilt.Flat:
		a.show(dialogue.SleepText, sprite.Sleep)
	case tilt.Left, tilt.Right:
		a.show(dialogue.WalkText, sprite.Walk)
	default:
		a.show(dialogue.PromptText, sprite.Idle)
	}
}

// tapped reports a new touch. A finger that stays on the screen counts
// once.
func (a *app) tapped() bool {
	touched, err := a.board.Touched()
	if err != nil {
		println("touch:", err.Error())
		return false
	}
	tap := touched && !a.wasTouched
	a.wasTouched = touched
	return tap
}

// talk listens to one utterance and shows Monchi's reply.
func (a *app) talk() {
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

// walk moves Monchi by stepPx each time the walk animation advances. At
// a screen edge Monchi stays put and keeps walking in place.
func (a *app) walk(stepPx int16) {
	if a.player.Frame(time.Now()) == a.shownFrame {
		return
	}
	oldX := a.spriteX
	a.spriteX = min(max(oldX+stepPx, 0), maxSpriteX)
	a.drawFrame()
	a.clearTrail(oldX)
}

// clearTrail paints the strip that the sprite left when it moved from
// oldX to a.spriteX.
func (a *app) clearTrail(oldX int16) {
	trailX, trailWidth := oldX, a.spriteX-oldX
	if trailWidth < 0 {
		trailX, trailWidth = a.spriteX+sprite.Width, -trailWidth
	}
	if trailWidth == 0 {
		return
	}
	if err := a.lcd.FillRect(trailX, spriteY, trailWidth, sprite.Height, sprite.RGB565(sprite.Background)); err != nil {
		println("clear trail:", err.Error())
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
	if a.facingRight {
		sprite.Mirror(a.framePixels[:], sprite.Width)
	}
	if err := a.lcd.DrawRGB565(a.spriteX, spriteY, sprite.Width, sprite.Height, a.framePixels[:]); err != nil {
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

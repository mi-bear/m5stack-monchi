// Package voice finds where speech starts and ends in a recording.
//
// The code runs both on the CoreS3 (TinyGo) and on the host.
package voice

import (
	"math"
	"slices"
)

const (
	SampleRateHz = 16000
	FrameShift   = 160 // 10 ms at 16 kHz

	// MinSpeechRMS is the int16 RMS level that counts as speech. It depends
	// on the microphone gain and must be tuned on the device.
	MinSpeechRMS = 400
	// speechPeakRatio marks frames louder than this share of the loudest
	// frame as speech, so quiet word endings are kept.
	speechPeakRatio = 0.1
	paddingFrames   = 3
	// trailingSilenceMs ends a recording once the speaker has stopped.
	trailingSilenceMs = 600
	samplesPerMs      = SampleRateHz / 1000
	// minSpeechMs is how long a sound must stay loud to count as speech.
	// Touching the screen makes a knock of about 20 ms that the microphone
	// picks up; without this, it starts the recording and the 600 ms of
	// silence before the speaker talks ends it.
	minSpeechMs     = 100
	minSpeechBlocks = minSpeechMs * samplesPerMs / FrameShift
)

// RMS returns the root mean square of samples.
func RMS(samples []int16) float32 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		sum += float64(s) * float64(s)
	}
	return float32(math.Sqrt(sum / float64(len(samples))))
}

// TrimSilence returns the part of samples between the first and last speech
// block, with a little padding. Speech is a run of at least minSpeechMs of
// loud blocks. It returns nil when there is no speech.
func TrimSilence(samples []int16) []int16 {
	levels := make([]float32, len(samples)/FrameShift)
	for i := range levels {
		levels[i] = RMS(samples[i*FrameShift : (i+1)*FrameShift])
	}
	first, last, ok := speechSpan(levels, MinSpeechRMS)
	if !ok {
		return nil
	}
	// Raise the threshold with the speaker's loudness so that background
	// noise around the words is trimmed too.
	peak := slices.Max(levels[first : last+1])
	if f, l, ok := speechSpan(levels, max(MinSpeechRMS, peak*speechPeakRatio)); ok {
		first, last = f, l
	}
	first = max(first-paddingFrames, 0)
	last = min(last+paddingFrames, len(levels)-1)
	return samples[first*FrameShift : (last+1)*FrameShift]
}

// speechSpan returns the first and last block of the runs of at least
// minSpeechBlocks blocks at or above threshold.
func speechSpan(levels []float32, threshold float32) (first, last int, ok bool) {
	first, run := -1, 0
	for i, level := range levels {
		if level < threshold {
			run = 0
			continue
		}
		run++
		if run >= minSpeechBlocks {
			if first < 0 {
				first = i - run + 1
			}
			last = i
		}
	}
	return first, last, first >= 0
}

// Endpointer decides when to stop recording: after speech has started and
// then stayed quiet for trailingSilenceMs.
type Endpointer struct {
	speaking      bool
	loudBlocks    int
	silentSamples int
}

// Push feeds the next block of samples and reports whether the utterance
// has finished.
func (e *Endpointer) Push(block []int16) bool {
	if RMS(block) >= MinSpeechRMS {
		e.loudBlocks++
		e.speaking = e.speaking || e.loudBlocks >= minSpeechBlocks
		e.silentSamples = 0
		return false
	}
	e.loudBlocks = 0
	if !e.speaking {
		return false
	}
	e.silentSamples += len(block)
	return e.silentSamples >= trailingSilenceMs*samplesPerMs
}

// Speaking reports whether speech has been heard since the last Reset.
func (e *Endpointer) Speaking() bool { return e.speaking }

// Reset prepares the Endpointer for a new recording.
func (e *Endpointer) Reset() { *e = Endpointer{} }

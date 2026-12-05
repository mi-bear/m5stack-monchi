package test

import (
	"errors"
	"math"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

const testAmplitude = 8000

// chirp returns a tone that sweeps from startHz to endHz over durationMs.
func chirp(startHz, endHz float64, durationMs int) []int16 {
	n := durationMs * voice.SampleRateHz / 1000
	out := make([]int16, n)
	var phase float64
	for i := range n {
		hz := startHz + (endHz-startHz)*float64(i)/float64(n)
		phase += 2 * math.Pi * hz / voice.SampleRateHz
		out[i] = int16(testAmplitude * math.Sin(phase))
	}
	return out
}

func silence(durationMs int) []int16 {
	return make([]int16, durationMs*voice.SampleRateHz/1000)
}

func concat(parts ...[]int16) []int16 {
	var out []int16
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// DTW should tolerate speaking speed: a stretched copy of a sweep must be
// closer than a sweep in the opposite direction.
func TestRMS(t *testing.T) {
	if got := voice.RMS(nil); got != 0 {
		t.Errorf("RMS(nil) = %v", got)
	}
	if got := voice.RMS([]int16{3, -3, 3, -3}); got != 3 {
		t.Errorf("RMS = %v, want 3", got)
	}
}

func TestTrimSilence(t *testing.T) {
	speech := chirp(300, 1200, 400)
	samples := concat(silence(500), speech, silence(500))
	got := voice.TrimSilence(samples)
	if got == nil {
		t.Fatal("TrimSilence returned nil for speech")
	}
	// Speech plus at most 3 padding frames on each side.
	maxLen := len(speech) + 2*3*voice.FrameShift + voice.FrameShift
	if len(got) < len(speech)-voice.FrameShift || len(got) > maxLen {
		t.Fatalf("trimmed length %d, speech length %d", len(got), len(speech))
	}
}

// tapClick stands in for the knock of touching the screen, which the
// microphone picks up right before the speaker starts talking.
func tapClick() []int16 { return chirp(2000, 2000, 30) }

func TestTrimSilenceSkipsTapClick(t *testing.T) {
	speech := chirp(300, 1200, 400)
	got := voice.TrimSilence(concat(silence(100), tapClick(), silence(500), speech, silence(500)))
	maxLen := len(speech) + 2*3*voice.FrameShift + voice.FrameShift
	if len(got) < len(speech)-voice.FrameShift || len(got) > maxLen {
		t.Fatalf("trimmed length %d, speech length %d", len(got), len(speech))
	}
}

func TestTrimSilenceWithoutSpeech(t *testing.T) {
	quiet := make([]int16, 8000)
	for i := range quiet {
		quiet[i] = int16(i%7) - 3
	}
	samplesByName := map[string][]int16{
		"empty":     nil,
		"silence":   silence(500),
		"quiet":     quiet,
		"tap only":  concat(silence(100), tapClick(), silence(500)),
		"too short": chirp(300, 900, 80),
	}
	for name, samples := range samplesByName {
		if got := voice.TrimSilence(samples); got != nil {
			t.Errorf("%s: got %d samples, want nil", name, len(got))
		}
	}
}

func pushAll(e *voice.Endpointer, samples []int16) bool {
	for i := 0; i+voice.FrameShift <= len(samples); i += voice.FrameShift {
		if e.Push(samples[i : i+voice.FrameShift]) {
			return true
		}
	}
	return false
}

func TestEndpointer(t *testing.T) {
	cases := []struct {
		name    string
		samples []int16
		want    bool
	}{
		{"silence only", silence(2000), false},
		{"speech then long silence", concat(chirp(300, 900, 300), silence(700)), true},
		{"speech then short silence", concat(chirp(300, 900, 300), silence(400)), false},
		{"speech continues", chirp(300, 900, 1500), false},
		{"tap then silence", concat(tapClick(), silence(1000)), false},
		{"tap, pause, speech, silence", concat(tapClick(), silence(400), chirp(300, 900, 300), silence(700)), true},
	}
	for _, c := range cases {
		var e voice.Endpointer
		if got := pushAll(&e, c.samples); got != c.want {
			t.Errorf("%s: finished = %v, want %v", c.name, got, c.want)
		}
	}
}

// streamReader returns a Capture reader that plays samples and then
// silence, and counts how many samples were read.
func streamReader(samples []int16, read *int) func([]int16) error {
	return func(block []int16) error {
		for i := range block {
			block[i] = 0
			if *read < len(samples) {
				block[i] = samples[*read]
			}
			*read++
		}
		return nil
	}
}

func TestCaptureDropsSilenceBeforeLateSpeech(t *testing.T) {
	speech := chirp(300, 1200, 1500)
	// 2 s of waiting would leave only 0.5 s for speech without dropping.
	stream := concat(tapClick(), silence(2000), speech, silence(1000))
	buf := make([]int16, 2500*voice.SampleRateHz/1000)
	read := 0
	got, err := voice.Capture(buf, streamReader(stream, &read))
	if err != nil {
		t.Fatal(err)
	}
	trimmed := voice.TrimSilence(got)
	if len(trimmed) < len(speech)-voice.FrameShift {
		t.Fatalf("kept %d samples of speech, want about %d", len(trimmed), len(speech))
	}
	if read >= len(stream) {
		t.Fatalf("read %d samples, want to stop after the trailing silence", read)
	}
}

func TestCaptureGivesUpWithoutSpeech(t *testing.T) {
	buf := make([]int16, 2500*voice.SampleRateHz/1000)
	read := 0
	got, err := voice.Capture(buf, streamReader(tapClick(), &read))
	if err != nil {
		t.Fatal(err)
	}
	if wantRead := voice.MaxWaitMs * voice.SampleRateHz / 1000; read != wantRead {
		t.Errorf("read %d samples, want %d", read, wantRead)
	}
	if voice.TrimSilence(got) != nil {
		t.Error("found speech in silence")
	}
}

func TestCaptureStopsWhenBufferIsFull(t *testing.T) {
	buf := make([]int16, 1000*voice.SampleRateHz/1000)
	read := 0
	got, err := voice.Capture(buf, streamReader(chirp(300, 900, 3000), &read))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(buf) {
		t.Fatalf("got %d samples, want a full buffer of %d", len(got), len(buf))
	}
}

func TestCaptureReturnsReadError(t *testing.T) {
	failure := errors.New("i2s broke")
	_, err := voice.Capture(make([]int16, 16000), func([]int16) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want %v", err, failure)
	}
}

func TestEndpointerIgnoresTapClick(t *testing.T) {
	var e voice.Endpointer
	pushAll(&e, concat(tapClick(), silence(100)))
	if e.Speaking() {
		t.Fatal("Speaking() = true after only a tap click")
	}
}

func TestEndpointerReset(t *testing.T) {
	var e voice.Endpointer
	pushAll(&e, chirp(300, 900, 300))
	if !e.Speaking() {
		t.Fatal("Speaking() = false after speech")
	}
	e.Reset()
	if e.Speaking() || pushAll(&e, silence(1000)) {
		t.Fatal("Endpointer kept state after Reset")
	}
}

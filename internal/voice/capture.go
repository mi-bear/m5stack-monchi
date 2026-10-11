package voice

const (
	// preRollMs is how much sound before the start of speech is kept.
	// It covers the minSpeechMs that the Endpointer needs to notice
	// speech, plus the padding that TrimSilence adds.
	preRollMs      = 300
	preRollSamples = preRollMs * samplesPerMs
	// MaxWaitMs is how long Capture waits for the speaker to start.
	MaxWaitMs = 5000
)

// Capture fills buf with one utterance, reading FrameShift samples at a
// time with read. Silence before the speech is dropped, except for the
// last preRollMs, so that a speaker who starts late does not use up buf.
// It returns the recorded samples, which are only silence when nobody
// spoke within MaxWaitMs.
func Capture(buf []int16, read func(block []int16) error) ([]int16, error) {
	var endpoint Endpointer
	n, waitedSamples := 0, 0
	for n+FrameShift <= len(buf) {
		block := buf[n : n+FrameShift]
		if err := read(block); err != nil {
			return nil, err
		}
		n += FrameShift
		if endpoint.Push(block) {
			break
		}
		if endpoint.Speaking() {
			continue
		}
		waitedSamples += FrameShift
		if waitedSamples >= MaxWaitMs*samplesPerMs {
			break
		}
		if n >= preRollSamples+FrameShift {
			n = copy(buf, buf[n-preRollSamples:n])
		}
	}
	return buf[:n], nil
}

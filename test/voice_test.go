package test

import (
	"errors"
	"math"
	"slices"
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

func features(t *testing.T, samples []int16) voice.Features {
	t.Helper()
	return voice.NewExtractor().MFCC(samples, nil)
}

func TestNumFrames(t *testing.T) {
	cases := []struct{ samples, want int }{
		{0, 0}, {399, 0}, {400, 1}, {559, 1}, {560, 2}, {16000, 98},
	}
	for _, c := range cases {
		if got := voice.NumFrames(c.samples); got != c.want {
			t.Errorf("NumFrames(%d) = %d, want %d", c.samples, got, c.want)
		}
	}
}

func TestMFCCSilenceIsFinite(t *testing.T) {
	f := features(t, silence(300))
	if len(f) != voice.NumFrames(len(silence(300))) {
		t.Fatalf("got %d frames", len(f))
	}
	for i, frame := range f {
		for k, v := range frame {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("frame %d coeff %d = %v", i, k, v)
			}
		}
	}
}

func TestMFCCTooShortIsEmpty(t *testing.T) {
	if f := features(t, chirp(300, 300, 10)); len(f) != 0 {
		t.Fatalf("got %d frames, want 0", len(f))
	}
}

func TestMFCCReusesDestination(t *testing.T) {
	e := voice.NewExtractor()
	buf := make(voice.Features, 0, voice.MaxFrames)
	first := e.MFCC(chirp(300, 900, 500), buf)
	second := e.MFCC(chirp(300, 900, 200), first)
	if &second[0] != &buf[:1][0] {
		t.Fatal("MFCC did not reuse the destination buffer")
	}
	if len(second) != voice.NumFrames(len(chirp(300, 900, 200))) {
		t.Fatalf("got %d frames", len(second))
	}
}

func TestDistanceIdenticalIsZero(t *testing.T) {
	f := features(t, chirp(300, 1200, 500))
	if d := voice.Distance(f, f); d != 0 {
		t.Fatalf("Distance(f, f) = %v, want 0", d)
	}
}

func TestDistanceEmptyIsInf(t *testing.T) {
	f := features(t, chirp(300, 1200, 500))
	for _, pair := range [][2]voice.Features{{nil, f}, {f, nil}, {nil, nil}} {
		if d := voice.Distance(pair[0], pair[1]); !math.IsInf(float64(d), 1) {
			t.Errorf("Distance = %v, want +Inf", d)
		}
	}
}

// DTW should tolerate speaking speed: a stretched copy of a sweep must be
// closer than a sweep in the opposite direction.
func TestDistancePrefersSameShapeDifferentSpeed(t *testing.T) {
	up := features(t, chirp(300, 2000, 500))
	upSlow := features(t, chirp(300, 2000, 800))
	down := features(t, chirp(2000, 300, 500))
	same, other := voice.Distance(up, upSlow), voice.Distance(up, down)
	if same >= other {
		t.Fatalf("same-shape distance %v >= different-shape distance %v", same, other)
	}
}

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

func sampleTemplates(t *testing.T) []voice.Template {
	t.Helper()
	return []voice.Template{
		{Key: "up", Features: features(t, chirp(300, 2000, 500))},
		{Key: "up", Features: features(t, chirp(300, 2000, 600))},
		{Key: "down", Features: features(t, chirp(2000, 300, 500))},
		{Key: "down", Features: features(t, chirp(2000, 300, 600))},
	}
}

func TestTemplateSetRoundTrip(t *testing.T) {
	templates := sampleTemplates(t)
	data, err := voice.EncodeSet(templates, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	set, err := voice.ParseTemplateSet(data)
	if err != nil {
		t.Fatal(err)
	}
	if set.Len() != len(templates) || set.Threshold() != 1.5 {
		t.Fatalf("Len = %d, Threshold = %v", set.Len(), set.Threshold())
	}
	i := 0
	for key, f := range set.All(make(voice.Features, voice.MaxFrames)) {
		want := templates[i]
		if key != want.Key || voice.Distance(f, want.Features) != 0 {
			t.Fatalf("template %d: key %q, want %q", i, key, want.Key)
		}
		i++
	}
	if i != len(templates) {
		t.Fatalf("iterated %d templates", i)
	}
}

func TestTemplateSetKeysAndTemplates(t *testing.T) {
	templates := sampleTemplates(t)
	data, err := voice.EncodeSet(templates, 1)
	if err != nil {
		t.Fatal(err)
	}
	set, err := voice.ParseTemplateSet(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Collect(set.Keys()); !slices.Equal(got, []string{"up", "up", "down", "down"}) {
		t.Fatalf("Keys = %v", got)
	}
	decoded := set.Templates()
	if len(decoded) != len(templates) {
		t.Fatalf("Templates returned %d", len(decoded))
	}
	for i, d := range decoded {
		if d.Key != templates[i].Key || voice.Distance(d.Features, templates[i].Features) != 0 {
			t.Fatalf("template %d differs", i)
		}
	}
	// Templates must not share the scratch buffer between results.
	if &decoded[0].Features[0] == &decoded[1].Features[0] {
		t.Fatal("templates share feature memory")
	}
}

func TestMerge(t *testing.T) {
	f := features(t, chirp(300, 900, 300))
	tpl := func(key string, n int) voice.Template { return voice.Template{Key: key, Features: f[:n]} }
	base := []voice.Template{tpl("a", 1), tpl("a", 2), tpl("b", 3), tpl("gone", 4)}
	added := []voice.Template{tpl("b", 5), tpl("c", 6), tpl("unknown", 7)}
	keep := func(key string) bool { return key != "gone" && key != "unknown" }
	got := voice.Merge(base, added, keep)
	type keyLen struct {
		key string
		n   int
	}
	var summary []keyLen
	for _, t := range got {
		summary = append(summary, keyLen{t.Key, len(t.Features)})
	}
	want := []keyLen{{"a", 1}, {"a", 2}, {"b", 5}, {"c", 6}}
	if !slices.Equal(summary, want) {
		t.Fatalf("got %v, want %v", summary, want)
	}
	if got := voice.Merge(nil, nil, keep); len(got) != 0 {
		t.Fatalf("merging nothing gave %d templates", len(got))
	}
}

func TestTemplateSetStopsEarly(t *testing.T) {
	data, _ := voice.EncodeSet(sampleTemplates(t), 1)
	set, _ := voice.ParseTemplateSet(data)
	n := 0
	for range set.All(make(voice.Features, voice.MaxFrames)) {
		n++
		break
	}
	if n != 1 {
		t.Fatalf("iterated %d times after break", n)
	}
}

func TestEmptyTemplateSet(t *testing.T) {
	data, err := voice.EncodeSet(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	set, err := voice.ParseTemplateSet(data)
	if err != nil || set.Len() != 0 {
		t.Fatalf("Len = %d, err = %v", set.Len(), err)
	}
}

func TestParseTemplateSetRejectsMalformed(t *testing.T) {
	valid, _ := voice.EncodeSet(sampleTemplates(t)[:1], 1)
	cases := map[string][]byte{
		"empty":     nil,
		"bad magic": append([]byte("XXXX"), valid[4:]...),
		"truncated": valid[:len(valid)-1],
		"trailing":  append(append([]byte{}, valid...), 0),
		"count too large": func() []byte {
			b := append([]byte{}, valid...)
			b[4] = 2
			return b
		}(),
	}
	for name, data := range cases {
		if _, err := voice.ParseTemplateSet(data); !errors.Is(err, voice.ErrMalformed) {
			t.Errorf("%s: err = %v, want ErrMalformed", name, err)
		}
	}
}

func TestAppendRecordRejectsInvalid(t *testing.T) {
	f := features(t, chirp(300, 900, 300))
	long := make(voice.Features, voice.MaxFrames+1)
	cases := map[string]voice.Template{
		"empty key":      {Key: "", Features: f},
		"no frames":      {Key: "a", Features: nil},
		"too many frame": {Key: "a", Features: long},
	}
	for name, tmpl := range cases {
		if _, err := voice.AppendRecord(nil, tmpl); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseRecordRoundTrip(t *testing.T) {
	want := sampleTemplates(t)[0]
	data, err := voice.AppendRecord(nil, want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := voice.ParseRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Key != want.Key || voice.Distance(got.Features, want.Features) != 0 {
		t.Fatalf("got key %q with %d frames", got.Key, len(got.Features))
	}
	if _, err := voice.ParseRecord(append(data, 1)); !errors.Is(err, voice.ErrMalformed) {
		t.Fatalf("trailing byte: err = %v", err)
	}
}

func TestSuggestThreshold(t *testing.T) {
	templates := sampleTemplates(t)
	got := voice.SuggestThreshold(templates)
	upPair := voice.Distance(templates[0].Features, templates[1].Features)
	downPair := voice.Distance(templates[2].Features, templates[3].Features)
	want := max(upPair, downPair) * 1.2
	if math.Abs(float64(got-want)) > 1e-5 {
		t.Fatalf("SuggestThreshold = %v, want %v", got, want)
	}
	if got := voice.SuggestThreshold(templates[:1]); got != 0 {
		t.Fatalf("single template: got %v, want 0", got)
	}
}

func TestBest(t *testing.T) {
	templates := sampleTemplates(t)
	data, _ := voice.EncodeSet(templates, voice.SuggestThreshold(templates))
	set, _ := voice.ParseTemplateSet(data)
	scratch := make(voice.Features, voice.MaxFrames)

	got := voice.Best(features(t, chirp(300, 2000, 550)), set, scratch)
	if got.Key != "up" || !got.Accepted {
		t.Fatalf("up sweep: %+v", got)
	}
	got = voice.Best(features(t, chirp(2000, 300, 550)), set, scratch)
	if got.Key != "down" || !got.Accepted {
		t.Fatalf("down sweep: %+v", got)
	}
}

func TestBestRejectsFarInput(t *testing.T) {
	templates := sampleTemplates(t)
	data, _ := voice.EncodeSet(templates, 0.001)
	set, _ := voice.ParseTemplateSet(data)
	got := voice.Best(features(t, chirp(500, 700, 500)), set, make(voice.Features, voice.MaxFrames))
	if got.Accepted {
		t.Fatalf("far input accepted: %+v", got)
	}
}

func TestBestEmptySet(t *testing.T) {
	data, _ := voice.EncodeSet(nil, 10)
	set, _ := voice.ParseTemplateSet(data)
	got := voice.Best(features(t, chirp(300, 900, 300)), set, make(voice.Features, voice.MaxFrames))
	if got.Accepted || got.Key != "" {
		t.Fatalf("empty set: %+v", got)
	}
}

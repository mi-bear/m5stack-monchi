package voice

import (
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
)

// Binary layout of a template set (little endian):
//
//	"MTPL" | count uint16 | threshold float32 | record...
//	record = keyLen uint8 | key | frames uint16 | frames*NumCoeffs float32
//
// The firmware reads the set straight from flash and decodes one record at
// a time, because the device has too little RAM to hold all templates.
const (
	templateMagic = "MTPL"
	headerSize    = len(templateMagic) + 2 + 4
	// MaxFrames limits a template to 2.56 s of speech.
	MaxFrames     = 256
	bytesPerCoeff = 4
	bytesPerFrame = NumCoeffs * bytesPerCoeff
	maxKeyLen     = math.MaxUint8
	// thresholdMargin widens the accepted distance beyond the worst
	// same-word distance seen during enrollment.
	thresholdMargin = 1.2
)

var ErrMalformed = errors.New("voice: malformed template data")

// Template is one enrolled recording of a phrase.
type Template struct {
	Key      string
	Features Features
}

// TemplateSet is a read-only view of encoded templates.
type TemplateSet struct {
	records   []byte
	count     int
	threshold float32
}

// AppendRecord encodes t as a single record and appends it to dst.
func AppendRecord(dst []byte, t Template) ([]byte, error) {
	if len(t.Key) == 0 || len(t.Key) > maxKeyLen {
		return dst, fmt.Errorf("voice: key length %d out of range", len(t.Key))
	}
	if len(t.Features) == 0 || len(t.Features) > MaxFrames {
		return dst, fmt.Errorf("voice: %d frames out of range for %q", len(t.Features), t.Key)
	}
	dst = append(dst, byte(len(t.Key)))
	dst = append(dst, t.Key...)
	dst = binary.LittleEndian.AppendUint16(dst, uint16(len(t.Features)))
	for _, frame := range t.Features {
		for _, v := range frame {
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(v))
		}
	}
	return dst, nil
}

// ParseRecord decodes a single record produced by AppendRecord.
func ParseRecord(data []byte) (Template, error) {
	key, frames, body, rest, err := splitRecord(data)
	if err != nil {
		return Template{}, err
	}
	if len(rest) != 0 {
		return Template{}, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(rest))
	}
	f := make(Features, frames)
	decodeFeatures(body, f)
	return Template{Key: key, Features: f}, nil
}

// EncodeSet encodes templates together with the match threshold.
func EncodeSet(templates []Template, threshold float32) ([]byte, error) {
	if len(templates) > math.MaxUint16 {
		return nil, fmt.Errorf("voice: too many templates: %d", len(templates))
	}
	dst := []byte(templateMagic)
	dst = binary.LittleEndian.AppendUint16(dst, uint16(len(templates)))
	dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(threshold))
	for _, t := range templates {
		var err error
		if dst, err = AppendRecord(dst, t); err != nil {
			return nil, err
		}
	}
	return dst, nil
}

// ParseTemplateSet validates data and returns a view over it without
// copying.
func ParseTemplateSet(data []byte) (TemplateSet, error) {
	if len(data) < headerSize || string(data[:len(templateMagic)]) != templateMagic {
		return TemplateSet{}, fmt.Errorf("%w: missing header", ErrMalformed)
	}
	count := int(binary.LittleEndian.Uint16(data[4:]))
	threshold := math.Float32frombits(binary.LittleEndian.Uint32(data[6:]))
	records := data[headerSize:]
	rest := records
	for i := range count {
		var err error
		if _, _, _, rest, err = splitRecord(rest); err != nil {
			return TemplateSet{}, fmt.Errorf("record %d: %w", i, err)
		}
	}
	if len(rest) != 0 {
		return TemplateSet{}, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(rest))
	}
	return TemplateSet{records: records, count: count, threshold: threshold}, nil
}

// Len returns the number of templates.
func (s TemplateSet) Len() int { return s.count }

// Threshold returns the largest DTW distance that counts as a match.
func (s TemplateSet) Threshold() float32 { return s.threshold }

// All yields every template. The features are decoded into scratch, which
// must have capacity for MaxFrames, and are only valid until the next step.
func (s TemplateSet) All(scratch Features) iter.Seq2[string, Features] {
	return func(yield func(string, Features) bool) {
		rest := s.records
		for range s.count {
			// ParseTemplateSet already validated every record.
			key, frames, body, next, _ := splitRecord(rest)
			f := scratch[:frames]
			decodeFeatures(body, f)
			if !yield(key, f) {
				return
			}
			rest = next
		}
	}
}

// Keys yields the key of every template without decoding features.
func (s TemplateSet) Keys() iter.Seq[string] {
	return func(yield func(string) bool) {
		rest := s.records
		for range s.count {
			key, _, _, next, _ := splitRecord(rest)
			if !yield(key) {
				return
			}
			rest = next
		}
	}
}

// Templates decodes every template into new memory. It is for host tools;
// the device has too little RAM for it.
func (s TemplateSet) Templates() []Template {
	out := make([]Template, 0, s.count)
	for key, f := range s.All(make(Features, MaxFrames)) {
		out = append(out, Template{Key: key, Features: slices.Clone(f)})
	}
	return out
}

// Merge returns base with the keys in added replaced by added, and only
// the templates whose key keep accepts.
func Merge(base, added []Template, keep func(key string) bool) []Template {
	replaced := map[string]bool{}
	for _, t := range added {
		replaced[t.Key] = true
	}
	var out []Template
	for _, t := range base {
		if !replaced[t.Key] && keep(t.Key) {
			out = append(out, t)
		}
	}
	for _, t := range added {
		if keep(t.Key) {
			out = append(out, t)
		}
	}
	return out
}

func splitRecord(data []byte) (key string, frames int, body, rest []byte, err error) {
	if len(data) < 1 {
		return "", 0, nil, nil, fmt.Errorf("%w: missing key length", ErrMalformed)
	}
	keyLen := int(data[0])
	if keyLen == 0 || len(data) < 1+keyLen+2 {
		return "", 0, nil, nil, fmt.Errorf("%w: truncated key", ErrMalformed)
	}
	key = string(data[1 : 1+keyLen])
	frames = int(binary.LittleEndian.Uint16(data[1+keyLen:]))
	if frames == 0 || frames > MaxFrames {
		return "", 0, nil, nil, fmt.Errorf("%w: %d frames for %q", ErrMalformed, frames, key)
	}
	start := 1 + keyLen + 2
	end := start + frames*bytesPerFrame
	if len(data) < end {
		return "", 0, nil, nil, fmt.Errorf("%w: truncated features for %q", ErrMalformed, key)
	}
	return key, frames, data[start:end], data[end:], nil
}

func decodeFeatures(body []byte, f Features) {
	for i := range f {
		for k := range NumCoeffs {
			off := (i*NumCoeffs + k) * bytesPerCoeff
			f[i][k] = math.Float32frombits(binary.LittleEndian.Uint32(body[off:]))
		}
	}
}

// SuggestThreshold returns a match threshold from enrollment data: the
// worst distance between a template and its nearest same-key template,
// plus a margin. It returns 0 when no key has two or more templates.
func SuggestThreshold(templates []Template) float32 {
	var worst float32
	for i, t := range templates {
		nearest := float32(math.Inf(1))
		for j, other := range templates {
			if i != j && other.Key == t.Key {
				nearest = min(nearest, Distance(t.Features, other.Features))
			}
		}
		if !math.IsInf(float64(nearest), 1) {
			worst = max(worst, nearest)
		}
	}
	return worst * thresholdMargin
}

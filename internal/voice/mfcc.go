// Package voice turns short utterances into MFCC features and matches them
// against enrolled templates with dynamic time warping (DTW).
//
// The code runs both on the CoreS3 (TinyGo) and on the host, so it avoids
// per-frame allocations and uses float32 math.
package voice

import "math"

const (
	SampleRateHz = 16000
	FrameShift   = 160 // 10 ms at 16 kHz
	NumCoeffs    = 13

	frameLen      = 400 // 25 ms at 16 kHz
	fftSize       = 512
	numMelFilters = 26
	melLowHz      = 60
	melHighHz     = 7600
	preEmphasis   = 0.97
	int16Scale    = 1.0 / 32768
	// minLogEnergy keeps log() finite for silent frames.
	minLogEnergy = 1e-10
)

// Features holds one MFCC vector per 10 ms frame.
type Features [][NumCoeffs]float32

type melFilter struct {
	startBin int
	weights  []float32
}

// Extractor computes MFCC features. It keeps lookup tables and FFT buffers
// so that repeated calls do not allocate.
type Extractor struct {
	window  [frameLen]float32
	cos     [fftSize / 2]float32
	sin     [fftSize / 2]float32
	filters [numMelFilters]melFilter
	dct     [NumCoeffs][numMelFilters]float32
	re, im  [fftSize]float32
	logMel  [numMelFilters]float32
}

// NewExtractor builds the window, twiddle, mel filter, and DCT tables.
func NewExtractor() *Extractor {
	e := &Extractor{}
	for i := range frameLen {
		e.window[i] = float32(0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/(frameLen-1)))
	}
	for k := range fftSize / 2 {
		angle := 2 * math.Pi * float64(k) / fftSize
		e.cos[k] = float32(math.Cos(angle))
		e.sin[k] = float32(math.Sin(angle))
	}
	e.buildMelFilters()
	scale := math.Sqrt(2.0 / numMelFilters)
	for k := range NumCoeffs {
		for m := range numMelFilters {
			e.dct[k][m] = float32(scale * math.Cos(math.Pi*float64(k)*(float64(m)+0.5)/numMelFilters))
		}
	}
	return e
}

func hzToMel(hz float64) float64  { return 2595 * math.Log10(1+hz/700) }
func melToHz(mel float64) float64 { return 700 * (math.Pow(10, mel/2595) - 1) }

func (e *Extractor) buildMelFilters() {
	lowMel, highMel := hzToMel(melLowHz), hzToMel(melHighHz)
	var bins [numMelFilters + 2]int
	for i := range bins {
		mel := lowMel + (highMel-lowMel)*float64(i)/(numMelFilters+1)
		bins[i] = int(math.Floor((fftSize + 1) * melToHz(mel) / SampleRateHz))
	}
	for m := range numMelFilters {
		left, center, right := bins[m], bins[m+1], bins[m+2]
		weights := make([]float32, right-left+1)
		for b := left; b <= right; b++ {
			switch {
			case b < center:
				weights[b-left] = float32(b-left) / float32(max(center-left, 1))
			default:
				weights[b-left] = float32(right-b) / float32(max(right-center, 1))
			}
		}
		e.filters[m] = melFilter{startBin: left, weights: weights}
	}
}

// NumFrames returns how many feature frames MFCC produces for n samples.
func NumFrames(n int) int {
	if n < frameLen {
		return 0
	}
	return 1 + (n-frameLen)/FrameShift
}

// MFCC computes features for samples and appends them to dst[:0].
// The result is mean-normalized per coefficient, which removes the constant
// coloring of the microphone and room.
func (e *Extractor) MFCC(samples []int16, dst Features) Features {
	dst = dst[:0]
	for f := range NumFrames(len(samples)) {
		var coeffs [NumCoeffs]float32
		e.frame(samples, f*FrameShift, &coeffs)
		dst = append(dst, coeffs)
	}
	normalizeMean(dst)
	return dst
}

func (e *Extractor) frame(samples []int16, start int, out *[NumCoeffs]float32) {
	for i := range frameLen {
		n := start + i
		x := float32(samples[n])
		if n > 0 {
			x -= preEmphasis * float32(samples[n-1])
		}
		e.re[i] = x * int16Scale * e.window[i]
		e.im[i] = 0
	}
	for i := frameLen; i < fftSize; i++ {
		e.re[i], e.im[i] = 0, 0
	}
	e.fft()

	for m, filter := range e.filters {
		var energy float32
		for i, w := range filter.weights {
			b := filter.startBin + i
			energy += w * (e.re[b]*e.re[b] + e.im[b]*e.im[b])
		}
		e.logMel[m] = float32(math.Log(float64(max(energy, minLogEnergy))))
	}
	for k := range NumCoeffs {
		var sum float32
		for m, v := range e.logMel {
			sum += e.dct[k][m] * v
		}
		out[k] = sum
	}
}

// fft runs an in-place iterative radix-2 FFT on e.re and e.im.
func (e *Extractor) fft() {
	re, im := e.re[:], e.im[:]
	for i, j := 1, 0; i < fftSize; i++ {
		bit := fftSize >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= fftSize; size <<= 1 {
		half, step := size/2, fftSize/size
		for start := 0; start < fftSize; start += size {
			for k := range half {
				c, s := e.cos[k*step], e.sin[k*step]
				a, b := start+k, start+k+half
				// Multiply by the twiddle factor exp(-2πik/size) = c - i·s.
				tr := re[b]*c + im[b]*s
				ti := im[b]*c - re[b]*s
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
			}
		}
	}
}

func normalizeMean(f Features) {
	if len(f) == 0 {
		return
	}
	var mean [NumCoeffs]float32
	for _, frame := range f {
		for k, v := range frame {
			mean[k] += v
		}
	}
	for k := range mean {
		mean[k] /= float32(len(f))
	}
	for i := range f {
		for k := range f[i] {
			f[i][k] -= mean[k]
		}
	}
}

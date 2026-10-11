package voice

import "math"

// Distance returns the DTW distance between a and b, divided by the sum of
// their lengths so that long and short utterances are comparable.
// It returns +Inf when either input is empty.
func Distance(a, b Features) float32 {
	if len(a) == 0 || len(b) == 0 {
		return float32(math.Inf(1))
	}
	inf := float32(math.Inf(1))
	prev := make([]float32, len(b)+1)
	curr := make([]float32, len(b)+1)
	for j := range prev {
		prev[j] = inf
	}
	prev[0] = 0
	for i := range a {
		curr[0] = inf
		for j := range b {
			best := min(prev[j], prev[j+1], curr[j])
			curr[j+1] = frameDistance(&a[i], &b[j]) + best
		}
		prev, curr = curr, prev
	}
	return prev[len(b)] / float32(len(a)+len(b))
}

func frameDistance(x, y *[NumCoeffs]float32) float32 {
	var sum float32
	for k := range x {
		d := x[k] - y[k]
		sum += d * d
	}
	return float32(math.Sqrt(float64(sum)))
}

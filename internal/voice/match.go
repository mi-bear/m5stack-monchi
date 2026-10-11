package voice

import "math"

// Result is the closest template found for an utterance.
type Result struct {
	Key      string
	Distance float32
	// Accepted is true when Distance is within the set's threshold.
	Accepted bool
}

// Best compares input with every template in set. scratch must have
// capacity for MaxFrames. With an empty set or input, Accepted is false.
func Best(input Features, set TemplateSet, scratch Features) Result {
	best := Result{Distance: float32(math.Inf(1))}
	for key, f := range set.All(scratch) {
		if d := Distance(input, f); d < best.Distance {
			best = Result{Key: key, Distance: d}
		}
	}
	best.Accepted = best.Key != "" && best.Distance <= set.Threshold()
	return best
}

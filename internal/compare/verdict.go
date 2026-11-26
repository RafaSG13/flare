package compare

// Verdict is the judgement of a change.
type Verdict int

const (
	// Noise: the change is within the threshold and not significant.
	Noise Verdict = iota
	// Improvement: head is better than base by more than the threshold.
	Improvement
	// Regression: head is worse than base by more than the threshold.
	Regression
	// OnlyInBase: a benchmark is only present in base and cannot compare with head
	OnlyInBase
	// OnlyInHead: a benchmark is only present in head and cannot compare with base
	OnlyInHead
)

// DefaultThreshold is the percentage used when Options.Threshold is not set.
// Run-to-run variation in Go benchmarks on a laptop is commonly a few
// percent, so a smaller threshold would flag noise as regressions.
const DefaultThreshold = 5.0

// threshold returns the configured threshold, or DefaultThreshold if it was
// left unset (zero) or invalid (negative).
func (o Options) threshold() float64 {
	if o.Threshold <= 0 {
		return DefaultThreshold
	}
	return o.Threshold
}

// Classify turns a percentage change (positive = worse) into a verdict. A
// change of exactly the threshold is still Noise: only strictly larger
// changes are significant.
func Classify(deltaPct, threshold float64) Verdict {
	switch {
	case deltaPct > threshold:
		return Regression
	case deltaPct < -threshold:
		return Improvement
	default:
		return Noise
	}
}

// String returns the lowercase name of the verdict.
func (v Verdict) String() string {
	switch v {
	case Noise:
		return "noise"
	case Improvement:
		return "improvement"
	case Regression:
		return "regression"
	case OnlyInBase:
		return "onlyInBase"
	default:
		return "onlyInHead"
	}
}

// MarshalText encodes the verdict as its String name, so JSON output carries
// "regression" instead of a number.
func (v Verdict) MarshalText() ([]byte, error) {
	return []byte(v.String()), nil
}

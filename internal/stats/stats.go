package stats

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
)

const (
	// Reps is the number of bootstrap resamples.
	Reps = 2000
	// DefaultMargin is the score difference below which two configurations
	// count as equivalent.
	DefaultMargin = 0.03
	// MaxMore caps the estimate of extra samples per case.
	MaxMore = 100
	// MinPerCase is the fewest samples per case that give an interval.
	MinPerCase = 2

	seed = 1
)

// Estimate is a value with its 95% confidence interval.
type Estimate struct {
	Value float64
	Lo    float64
	Hi    float64
}

// HalfWidth returns half the width of the interval.
func (e Estimate) HalfWidth() float64 { return (e.Hi - e.Lo) / 2 }

// Groups holds the sample scores of each case.
type Groups [][]float64

// Mean returns the mean over cases of the mean sample score. Empty groups are
// skipped.
func (g Groups) Mean() float64 {
	var sum float64
	n := 0
	for _, xs := range g {
		if len(xs) == 0 {
			continue
		}
		sum += mean(xs)
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// MinSamples returns the size of the smallest group, or 0 when there are none.
func (g Groups) MinSamples() int {
	if len(g) == 0 {
		return 0
	}
	m := len(g[0])
	for _, xs := range g[1:] {
		m = min(m, len(xs))
	}
	return m
}

// MeanCI estimates Groups.Mean with a bootstrap interval. Every case needs at
// least MinPerCase samples.
func MeanCI(g Groups) (Estimate, error) {
	if err := check(g); err != nil {
		return Estimate{}, err
	}
	rng := rand.New(rand.NewPCG(seed, seed))
	stats := make([]float64, Reps)
	for i := range stats {
		var sum float64
		for _, xs := range g {
			sum += resampleMean(rng, xs)
		}
		stats[i] = sum / float64(len(g))
	}
	return interval(g.Mean(), stats), nil
}

// DiffCI estimates Groups.Mean(a) - Groups.Mean(b) with a bootstrap interval.
// a and b must list the same cases in the same order, each with at least
// MinPerCase samples.
func DiffCI(a, b Groups) (Estimate, error) {
	if len(a) != len(b) {
		return Estimate{}, fmt.Errorf("stats: %d cases against %d", len(a), len(b))
	}
	if err := check(a); err != nil {
		return Estimate{}, err
	}
	if err := check(b); err != nil {
		return Estimate{}, err
	}
	rng := rand.New(rand.NewPCG(seed, seed))
	stats := make([]float64, Reps)
	for i := range stats {
		var sum float64
		for j := range a {
			sum += resampleMean(rng, a[j]) - resampleMean(rng, b[j])
		}
		stats[i] = sum / float64(len(a))
	}
	return interval(a.Mean()-b.Mean(), stats), nil
}

func check(g Groups) error {
	if len(g) == 0 {
		return errors.New("stats: no cases")
	}
	for i, xs := range g {
		if len(xs) < MinPerCase {
			return fmt.Errorf("stats: case %d has %d samples, need at least %d", i, len(xs), MinPerCase)
		}
	}
	return nil
}

func resampleMean(rng *rand.Rand, xs []float64) float64 {
	var sum float64
	for range xs {
		sum += xs[rng.IntN(len(xs))]
	}
	return sum / float64(len(xs))
}

func mean(xs []float64) float64 {
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// interval takes the 2.5th and 97.5th percentiles of the resampled statistics.
func interval(value float64, stats []float64) Estimate {
	sort.Float64s(stats)
	lo := stats[int(0.025*float64(len(stats)))]
	hi := stats[int(0.975*float64(len(stats)))-1]
	return Estimate{Value: value, Lo: min(lo, value), Hi: max(hi, value)}
}

// Verdict is what a difference between two configurations supports.
type Verdict string

// Verdicts of Judge.
const (
	Better       Verdict = "better"       // the interval is above 0
	Worse        Verdict = "worse"        // the interval is below 0
	Equivalent   Verdict = "equivalent"   // the interval lies inside (-margin, +margin)
	Inconclusive Verdict = "inconclusive" // the data cannot tell them apart yet
)

// Judge classifies the difference d. Equivalence is checked first: a
// difference that is real but smaller than margin does not matter.
func Judge(d Estimate, margin float64) Verdict {
	switch {
	case d.Lo > -margin && d.Hi < margin:
		return Equivalent
	case d.Lo > 0:
		return Better
	case d.Hi < 0:
		return Worse
	}
	return Inconclusive
}

// MoreSamples estimates how many extra samples per case would resolve an
// inconclusive difference d measured with perCase samples per case. The
// interval half-width shrinks as 1/sqrt(n), so the estimate scales n by
// (half-width / target)^2, where target is the difference itself (to separate
// the configurations) or what is left of margin (to show they are equivalent).
// It returns 0 when the verdict is already resolved and at most MaxMore.
func MoreSamples(d Estimate, margin float64, perCase int) int {
	if Judge(d, margin) != Inconclusive {
		return 0
	}
	target := math.Abs(d.Value)
	if target < margin {
		target = max(margin-target, margin/2)
	}
	factor := math.Pow(d.HalfWidth()/target, 2)
	more := int(math.Ceil(float64(perCase) * (factor - 1)))
	return min(max(more, 1), MaxMore)
}

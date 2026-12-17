package stats

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
)

const (
	// Reps is the number of bootstrap resamples. It is large because the
	// Bonferroni levels reach 99.8% and need the tail.
	Reps = 10000
	// DefaultMargin is the score difference below which two configurations
	// count as equivalent.
	DefaultMargin = 0.03
	// MaxMore caps the estimate of extra samples per case.
	MaxMore = 100
	// MinPerCase is the fewest samples per case that give an interval.
	MinPerCase = 3
	// InterimLevel is the confidence level of the intermediate stops of
	// `flare run -vs`: looking after every sample inflates the error rate of
	// a 95% interval, so those looks are judged more strictly.
	InterimLevel = 0.99

	seed = 1
)

// DefaultLevel is the confidence level used when Interval.Level is 0.
const DefaultLevel = 0.95

// Interval sets how a bootstrap interval is computed.
type Interval struct {
	// Level is the confidence level in (0, 1); 0 means DefaultLevel.
	Level float64
	// FixedCases resamples only the samples inside each case: the interval
	// covers the noise of these very cases. Otherwise the cases are resampled
	// too, so the interval covers new cases like these.
	FixedCases bool
}

func (iv Interval) level() (float64, error) {
	if iv.Level == 0 {
		return DefaultLevel, nil
	}
	if iv.Level < 0 || iv.Level >= 1 {
		return 0, fmt.Errorf("stats: level %v outside (0, 1)", iv.Level)
	}
	return iv.Level, nil
}

// Bonferroni returns the confidence level for the comparison number looks of a
// session: the 5% error budget is split evenly among the looks.
func Bonferroni(looks int) float64 { return 1 - (1-DefaultLevel)/float64(max(looks, 1)) }

// Estimate is a value with its confidence interval.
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
func MeanCI(g Groups, iv Interval) (Estimate, error) {
	level, err := iv.level()
	if err != nil {
		return Estimate{}, err
	}
	if err := check(g); err != nil {
		return Estimate{}, err
	}
	rng := rand.New(rand.NewPCG(seed, seed))
	stats := make([]float64, Reps)
	for i := range stats {
		var sum float64
		for j := range g {
			c := j
			if !iv.FixedCases {
				c = rng.IntN(len(g))
			}
			sum += resampleMean(rng, g[c])
		}
		stats[i] = sum / float64(len(g))
	}
	return interval(g.Mean(), stats, level), nil
}

// DiffCI estimates Groups.Mean(a) - Groups.Mean(b) with a bootstrap interval.
// a and b must list the same cases in the same order, each with at least
// MinPerCase samples. The resampling is paired: a drawn case is taken from
// both sides.
func DiffCI(a, b Groups, iv Interval) (Estimate, error) {
	level, err := iv.level()
	if err != nil {
		return Estimate{}, err
	}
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
			c := j
			if !iv.FixedCases {
				c = rng.IntN(len(a))
			}
			sum += resampleMean(rng, a[c]) - resampleMean(rng, b[c])
		}
		stats[i] = sum / float64(len(a))
	}
	return interval(a.Mean()-b.Mean(), stats, level), nil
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

// interval takes the percentiles of the resampled statistics that bound the
// confidence level.
func interval(value float64, stats []float64, level float64) Estimate {
	sort.Float64s(stats)
	n := float64(len(stats))
	alpha := 1 - level
	loIdx := min(max(int(math.Round(alpha/2*n)), 0), len(stats)-1)
	hiIdx := min(max(int(math.Round((1-alpha/2)*n))-1, 0), len(stats)-1)
	return Estimate{Value: value, Lo: min(stats[loIdx], value), Hi: max(stats[hiIdx], value)}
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

// withinVar is the part of the variance of the difference of means that more
// samples remove: (1/k^2) * sum_i (s^2(a_i)/n_ai + s^2(b_i)/n_bi) with the
// sample variance of each case.
func withinVar(a, b Groups) float64 {
	var sum float64
	for i := range a {
		sum += sampleVar(a[i])/float64(len(a[i])) + sampleVar(b[i])/float64(len(b[i]))
	}
	return sum / float64(len(a)*len(a))
}

func sampleVar(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := mean(xs)
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return ss / float64(len(xs)-1)
}

// MoreSamples estimates how many extra samples per case would resolve an
// inconclusive difference d between a and b. The variance of the estimate has
// a part that shrinks as 1/n (the noise inside each case, W) and, unless
// iv.FixedCases, a part that no sample removes (which cases were drawn, B =
// total - W). The goal is the variance at which the interval half-width equals
// the target: the difference itself (to separate the configurations) or what
// is left of margin (to show they are equivalent). Then n*W/(goal-B) is the
// samples per case needed.
//
// It returns 0 when the verdict is already resolved and at most MaxMore.
// casesLimited is true when B alone already exceeds the goal: more samples
// cannot settle the difference, more cases could.
func MoreSamples(d Estimate, a, b Groups, margin float64, iv Interval) (more int, casesLimited bool) {
	if Judge(d, margin) != Inconclusive {
		return 0, false
	}
	level, err := iv.level()
	if err != nil {
		return 1, false
	}
	target := math.Abs(d.Value)
	if target < margin {
		target = max(margin-target, margin/2)
	}
	z := math.Sqrt2 * math.Erfinv(level)
	total := math.Pow(d.HalfWidth()/z, 2)
	goal := math.Pow(target/z, 2)
	w := withinVar(a, b)
	var between float64
	if !iv.FixedCases {
		between = max(total-w, 0)
		if between >= goal {
			return 0, true
		}
	}
	if w == 0 {
		return 1, false
	}
	n := float64(min(a.MinSamples(), b.MinSamples()))
	need := int(math.Ceil(n*w/(goal-between) - n))
	return min(max(need, 1), MaxMore), false
}

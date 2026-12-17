package sampling

import (
	"fmt"
	"math"

	"github.com/RafaSG13/flare/internal/stats"
)

// Next returns the index of the case that should get the next sample. scores
// holds the sample scores collected so far for each case.
//
// The variance of a configuration's score is (1/k^2) * sum_i var_i/n_i over k
// cases. One more sample on case i lowers it by var_i/(n_i(n_i+1)), so the
// greedy choice that maximizes that gain gives the optimal allocation
// n_i proportional to the standard deviation of case i (Neyman allocation):
// cases that always score the same stop consuming samples, and noisy ones get
// more. A case with no samples comes first. Ties go to the lowest index.
func Next(scores [][]float64) int {
	best, bestGain := 0, -1.0
	for i, xs := range scores {
		n := float64(len(xs))
		gain := math.Inf(1)
		if n > 0 {
			gain = variance(xs) / (n * (n + 1))
		}
		if gain > bestGain {
			best, bestGain = i, gain
		}
	}
	return best
}

// variance estimates the variance of a case's score. It adds a Laplace-style
// term, p(1-p)/(n+2) with p = (sum+1)/(n+2), so that a case that scored the
// same in its first few samples is not frozen: its estimate fades as evidence
// accumulates instead of dropping to zero.
func variance(xs []float64) float64 {
	n := float64(len(xs))
	var sum float64
	for _, x := range xs {
		sum += x
	}
	m := sum / n
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	sample := 0.0
	if n > 1 {
		sample = ss / (n - 1)
	}
	p := (sum + 1) / (n + 2)
	return sample + p*(1-p)/(n+2)
}

// Stop is the condition that ends sampling before the budget does. The zero
// value never stops.
type Stop struct {
	// TargetHalfWidth stops once the 95% interval of the score is at most
	// this wide on each side. 0 disables it.
	TargetHalfWidth float64
	// Refs are the scores of other configurations to compare against (case id
	// to sample scores). Sampling stops once the difference to every one of
	// them is settled: better, worse or equivalent within Margin. Those looks
	// happen after every sample, so they use stats.InterimLevel.
	Refs   []map[string][]float64
	Margin float64
	// FixedCases judges on these cases only, instead of treating them as a
	// draw from a larger population (see stats.Interval).
	FixedCases bool
}

// Active reports whether s has any condition.
func (s Stop) Active() bool { return s.TargetHalfWidth > 0 || len(s.Refs) > 0 }

// Met reports whether every condition of s holds for the scores collected so
// far over the cases ids, and says why. Conditions that need an interval are
// not met while some case has fewer than stats.MinPerCase samples.
func (s Stop) Met(ids []string, own map[string][]float64) (bool, string) {
	if !s.Active() {
		return false, ""
	}
	var reasons []string
	if s.TargetHalfWidth > 0 {
		e, err := stats.MeanCI(groups(ids, own), stats.Interval{FixedCases: s.FixedCases})
		if err != nil || e.HalfWidth() > s.TargetHalfWidth {
			return false, ""
		}
		reasons = append(reasons, fmt.Sprintf("score interval is ±%.3f (target ±%.3f)", e.HalfWidth(), s.TargetHalfWidth))
	}
	for i, ref := range s.Refs {
		common := commonIDs(ids, ref)
		if len(common) == 0 {
			return false, ""
		}
		iv := stats.Interval{Level: stats.InterimLevel, FixedCases: s.FixedCases}
		a, b := groups(common, own), groups(common, ref)
		d, err := stats.DiffCI(a, b, iv)
		if err != nil {
			return false, ""
		}
		v := stats.Judge(d, s.Margin)
		if v == stats.Inconclusive {
			if _, limited := stats.MoreSamples(d, a, b, s.Margin, iv); !limited {
				return false, ""
			}
			reasons = append(reasons, fmt.Sprintf("reference %d cannot be settled by more samples (%+.2f: the difference depends on the cases)", i+1, d.Value))
			continue
		}
		reasons = append(reasons, fmt.Sprintf("reference %d is settled (%+.2f, %s)", i+1, d.Value, v))
	}
	out := ""
	for i, r := range reasons {
		if i > 0 {
			out += "; "
		}
		out += r
	}
	return true, out
}

func groups(ids []string, scores map[string][]float64) stats.Groups {
	g := make(stats.Groups, len(ids))
	for i, id := range ids {
		g[i] = scores[id]
	}
	return g
}

func commonIDs(ids []string, ref map[string][]float64) []string {
	var out []string
	for _, id := range ids {
		if len(ref[id]) > 0 {
			out = append(out, id)
		}
	}
	return out
}

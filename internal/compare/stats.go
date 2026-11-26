package compare

import (
	"slices"

	"github.com/RafaSG13/flare/internal/model"
)

// median returns the median of xs. ok is false when xs is empty. For an even
// number of values it is the mean of the two central ones. xs is not modified.
func median(xs []float64) (m float64, ok bool) {
	if len(xs) == 0 {
		return 0, false
	}
	s := slices.Clone(xs)
	slices.Sort(s)

	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid], true
	}
	return (s[mid-1] + s[mid]) / 2, true
}

// values collects, across all samples of b, the value of the metric called
// metric. Samples that do not report it are skipped.
func values(b model.Benchmark, metric string) []float64 {
	var out []float64
	for _, s := range b.Samples {
		for _, m := range s.Metrics {
			if m.Name == metric {
				out = append(out, m.Value)
				break
			}
		}
	}
	return out
}

// index maps each benchmark of r by name.
func index(r model.Run) map[string]model.Benchmark {
	m := make(map[string]model.Benchmark, len(r.Benchmarks))
	for _, b := range r.Benchmarks {
		m[b.Name] = b
	}
	return m
}

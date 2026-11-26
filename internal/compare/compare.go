package compare

import (
	"slices"

	"github.com/RafaSG13/flare/internal/model"
)

// Options tunes a comparison.
type Options struct {
	// Threshold is the percentage change above which a difference counts as
	// a regression or improvement instead of noise.
	Threshold float64
}

// BenchmarkReport is the comparison of one benchmark present in both runs.
// Verdict is the worst verdict among its metrics (Regression > Improvement >
// Noise).
type BenchmarkReport struct {
	Name    string        `json:"name"`
	Metrics []MetricDelta `json:"metrics"`
	Verdict Verdict       `json:"verdict"`
}

// Report is the outcome of comparing two runs. Benchmarks are sorted by name
// and only include those present in both runs.
type Report struct {
	Benchmarks    []BenchmarkReport `json:"benchmarks"`
	HasRegression bool              `json:"has_regression"`
}

// Compare compares head against base and reports the differences.
//
// It is a pure function: it performs no I/O and keeps no state, so the same
// inputs always produce the same Report. It does not modify base or head.
func Compare(base, head model.Run, opts Options) Report {
	baseByName := index(base)
	headByName := index(head)

	var names []string
	for name := range baseByName {
		names = append(names, name)
	}
	for name := range headByName {
		if _, ok := baseByName[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	threshold := opts.threshold()
	var report Report
	for _, name := range names {
		baseB, inBase := baseByName[name]
		headB, inHead := headByName[name]

		// Benchmarks on only one side cannot be compared; they are listed
		// but never count as a regression.
		switch {
		case !inHead:
			report.Benchmarks = append(report.Benchmarks, BenchmarkReport{Name: name, Verdict: OnlyInBase})
			continue
		case !inBase:
			report.Benchmarks = append(report.Benchmarks, BenchmarkReport{Name: name, Verdict: OnlyInHead})
			continue
		}

		deltas := metricDeltas(baseB, headB)

		// Verdict values are ordered Noise < Improvement < Regression, so
		// the worst one is the maximum.
		worst := Noise
		for _, d := range deltas {
			if !d.Valid {
				continue
			}
			worst = max(worst, Classify(d.DeltaPct, threshold))
		}

		report.Benchmarks = append(report.Benchmarks, BenchmarkReport{
			Name:    name,
			Metrics: deltas,
			Verdict: worst,
		})
		if worst == Regression {
			report.HasRegression = true
		}
	}
	return report
}

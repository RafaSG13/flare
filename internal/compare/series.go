package compare

import (
	"slices"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

// Point is the value of one benchmark metric in one run.
type Point struct {
	Date   time.Time
	Commit string
	Value  float64 // median of the samples of that run
}

// Series returns, in chronological order (Meta.Date), the median of metric
// for benchmark in every run that contains it. Runs without the benchmark or
// without the metric are skipped.
//
// It is pure: loading the runs from the store is the caller's job. runs is
// not modified.
func Series(runs []model.Run, benchmark, metric string) []Point {
	sorted := slices.Clone(runs)
	slices.SortStableFunc(sorted, func(a, b model.Run) int {
		return a.Meta.Date.Compare(b.Meta.Date)
	})

	var points []Point
	for _, run := range sorted {
		for _, b := range run.Benchmarks {
			if b.Name != benchmark {
				continue
			}
			if v, ok := median(values(b, metric)); ok {
				points = append(points, Point{Date: run.Meta.Date, Commit: run.Meta.Commit, Value: v})
			}
			break
		}
	}
	return points
}

// Trend is the direction a series is moving in.
type Trend int

const (
	// TrendNone: no significant movement.
	TrendNone Trend = iota
	// TrendImproving: values are decreasing by at least the threshold.
	TrendImproving
	// TrendRegressing: values are increasing by at least the threshold.
	TrendRegressing
)

// String returns the lowercase name of the trend.
func (t Trend) String() string {
	switch t {
	case TrendImproving:
		return "improving"
	case TrendRegressing:
		return "regressing"
	default:
		return "none"
	}
}

// DetectTrend fits a least-squares line to points (x = position, y = Value)
// and compares the change it predicts over the whole series, as a percentage
// of the first value, with threshold. A threshold <= 0 means DefaultThreshold.
//
// Fewer than 3 points or a first value of 0 yield TrendNone: there is not
// enough information to call a direction.
func DetectTrend(points []Point, threshold float64) Trend {
	n := len(points)
	if n < 3 || points[0].Value == 0 {
		return TrendNone
	}
	if threshold <= 0 {
		threshold = DefaultThreshold
	}

	var sumY float64
	for _, p := range points {
		sumY += p.Value
	}
	xMean, yMean := float64(n-1)/2, sumY/float64(n)

	var num, den float64
	for i, p := range points {
		dx := float64(i) - xMean
		num += dx * (p.Value - yMean)
		den += dx * dx
	}
	slope := num / den

	changePct := slope * float64(n-1) / points[0].Value * 100
	switch {
	case changePct >= threshold:
		return TrendRegressing
	case changePct <= -threshold:
		return TrendImproving
	default:
		return TrendNone
	}
}

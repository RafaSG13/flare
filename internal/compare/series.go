package compare

import (
	"math"
	"slices"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

// Point is the value of one benchmark metric in one run.
type Point struct {
	Date   time.Time
	Commit string
	Label  string  // Meta.Label of the run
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
				points = append(points, Point{Date: run.Meta.Date, Commit: run.Meta.Commit, Label: run.Meta.Label, Value: v})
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

// Step is the change between two consecutive points of a series.
type Step struct {
	Index    int     // index of the later point; always >= 1
	DeltaPct float64 // (points[Index]-points[Index-1]) / points[Index-1] * 100; positive = worse
}

// Summary condenses a series for display.
type Summary struct {
	Points      int     // len(points)
	First, Last float64 // values of the oldest and newest point
	TotalPct    float64 // Last vs First in percent; meaningful only when TotalValid
	TotalValid  bool    // at least 2 points and First != 0
	LastStep    Step    // newest step; meaningful only when HasLastStep
	HasLastStep bool    // at least 2 points and the second-to-last value != 0
	Biggest     Step    // step with the largest |DeltaPct|; meaningful only when HasBiggest
	HasBiggest  bool    // some step has |DeltaPct| > threshold
	Trend       Trend   // DetectTrend(points, threshold)
}

// Summarize condenses points (chronological, as returned by Series) into a
// Summary. A threshold <= 0 means DefaultThreshold. Steps whose previous
// value is 0 are skipped, and when several steps are equally large Biggest
// keeps the earliest. Empty input returns the zero Summary.
func Summarize(points []Point, threshold float64) Summary {
	if len(points) == 0 {
		return Summary{}
	}
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	n := len(points)
	s := Summary{
		Points: n,
		First:  points[0].Value,
		Last:   points[n-1].Value,
		Trend:  DetectTrend(points, threshold),
	}
	if n >= 2 && s.First != 0 {
		s.TotalValid = true
		s.TotalPct = (s.Last - s.First) / s.First * 100
	}
	var biggestAbs float64
	for i := 1; i < n; i++ {
		prev := points[i-1].Value
		if prev == 0 {
			continue
		}
		step := Step{Index: i, DeltaPct: (points[i].Value - prev) / prev * 100}
		if i == n-1 {
			s.LastStep, s.HasLastStep = step, true
		}
		if abs := math.Abs(step.DeltaPct); abs > threshold && abs > biggestAbs {
			s.Biggest, s.HasBiggest, biggestAbs = step, true, abs
		}
	}
	return s
}

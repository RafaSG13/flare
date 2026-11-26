package compare

import (
	"math"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

func seriesRun(day int, ns float64, names ...string) model.Run {
	r := model.Run{Meta: model.Meta{Date: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)}}
	for _, n := range names {
		r.Benchmarks = append(r.Benchmarks, model.Benchmark{Name: n, Samples: []model.Sample{
			{Iterations: 1, Metrics: []model.Metric{{Name: model.MetricNsPerOp, Value: ns}}},
		}})
	}
	return r
}

func TestSeriesOrdersChronologicallyAndSkipsMissing(t *testing.T) {
	runs := []model.Run{
		seriesRun(3, 30, "B"),
		seriesRun(1, 10, "B"),
		seriesRun(2, 99, "Other"),
		seriesRun(4, 40, "B"),
	}
	got := Series(runs, "B", model.MetricNsPerOp)

	want := []float64{10, 30, 40}
	if len(got) != len(want) {
		t.Fatalf("got %d points, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Value != w {
			t.Errorf("point %d = %v, want %v", i, got[i].Value, w)
		}
	}
	if runs[0].Meta.Date.Day() != 3 {
		t.Errorf("Series modified its input")
	}
}

func TestDetectTrend(t *testing.T) {
	pts := func(vs ...float64) []Point {
		var out []Point
		for _, v := range vs {
			out = append(out, Point{Value: v})
		}
		return out
	}
	tests := []struct {
		name string
		in   []Point
		want Trend
	}{
		{"rising", pts(100, 105, 112, 120), TrendRegressing},
		{"falling", pts(120, 112, 105, 100), TrendImproving},
		{"noise", pts(100, 101, 99, 100, 101), TrendNone},
		{"two points", pts(100, 200), TrendNone},
		{"zero first", pts(0, 10, 20), TrendNone},
		{"empty", nil, TrendNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectTrend(tt.in, 0); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSeriesCarriesLabel(t *testing.T) {
	r := seriesRun(1, 10, "B")
	r.Meta.Label = "baseline"
	got := Series([]model.Run{r}, "B", model.MetricNsPerOp)
	if len(got) != 1 || got[0].Label != "baseline" {
		t.Errorf("got %+v, want one point labelled baseline", got)
	}
}

func TestSummarize(t *testing.T) {
	pts := func(vs ...float64) []Point {
		var out []Point
		for _, v := range vs {
			out = append(out, Point{Value: v})
		}
		return out
	}
	tests := []struct {
		name string
		in   []Point
		want Summary
	}{
		{"empty", nil, Summary{}},
		{"one point", pts(100), Summary{Points: 1, First: 100, Last: 100}},
		{"step up", pts(100, 100, 150, 150), Summary{
			Points: 4, First: 100, Last: 150, TotalPct: 50, TotalValid: true,
			LastStep: Step{Index: 3, DeltaPct: 0}, HasLastStep: true,
			Biggest: Step{Index: 2, DeltaPct: 50}, HasBiggest: true,
			Trend: TrendRegressing,
		}},
		{"no step above threshold", pts(100, 102, 104), Summary{
			Points: 3, First: 100, Last: 104, TotalPct: 4, TotalValid: true,
			LastStep: Step{Index: 2, DeltaPct: 100.0 * 2 / 102}, HasLastStep: true,
		}},
		{"zero first skips its step", pts(0, 10, 20), Summary{
			Points: 3, First: 0, Last: 20,
			LastStep: Step{Index: 2, DeltaPct: 100}, HasLastStep: true,
			Biggest: Step{Index: 2, DeltaPct: 100}, HasBiggest: true,
		}},
		{"ties keep the earliest step", pts(100, 120, 100, 120), Summary{
			Points: 4, First: 100, Last: 120, TotalPct: 20, TotalValid: true,
			LastStep: Step{Index: 3, DeltaPct: 20}, HasLastStep: true,
			Biggest: Step{Index: 1, DeltaPct: 20}, HasBiggest: true, Trend: TrendRegressing,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Summarize(tt.in, 5)
			if got.Points != tt.want.Points || got.First != tt.want.First || got.Last != tt.want.Last ||
				got.TotalValid != tt.want.TotalValid || got.HasLastStep != tt.want.HasLastStep ||
				got.HasBiggest != tt.want.HasBiggest || got.Trend != tt.want.Trend ||
				got.LastStep.Index != tt.want.LastStep.Index || got.Biggest.Index != tt.want.Biggest.Index {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			if math.Abs(got.TotalPct-tt.want.TotalPct) > 1e-9 ||
				math.Abs(got.LastStep.DeltaPct-tt.want.LastStep.DeltaPct) > 1e-9 ||
				math.Abs(got.Biggest.DeltaPct-tt.want.Biggest.DeltaPct) > 1e-9 {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

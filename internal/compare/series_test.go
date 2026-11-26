package compare

import (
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

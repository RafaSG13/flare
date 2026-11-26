package compare

import (
	"math"
	"reflect"
	"testing"

	"github.com/RafaSG13/flare/internal/model"
)

func TestDeltaPct(t *testing.T) {
	tests := []struct {
		name       string
		base, head float64
		want       float64
		wantOK     bool
	}{
		{"worse", 100, 110, 10, true},
		{"better", 100, 90, -10, true},
		{"same", 100, 100, 0, true},
		{"zero base", 0, 5, 0, false},
		{"zero both", 0, 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := deltaPct(tc.base, tc.head)
			if ok != tc.wantOK || math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("deltaPct(%v, %v) = %v, %v; want %v, %v", tc.base, tc.head, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func bench(metric string, vals ...float64) model.Benchmark {
	b := model.Benchmark{Name: "BenchmarkA"}
	for _, v := range vals {
		b.Samples = append(b.Samples, model.Sample{Metrics: []model.Metric{{Name: metric, Value: v}}})
	}
	return b
}

func TestMetricDeltas(t *testing.T) {
	tests := []struct {
		name       string
		base, head model.Benchmark
		want       []MetricDelta
	}{
		{
			name: "uses medians of each side",
			base: bench("ns/op", 100, 100, 5000), // median 100, the outlier is ignored
			head: bench("ns/op", 110, 110, 110),
			want: []MetricDelta{{Name: "ns/op", Base: 100, Head: 110, DeltaPct: 10, Valid: true}},
		},
		{
			name: "improvement is negative",
			base: bench("ns/op", 100),
			head: bench("ns/op", 90),
			want: []MetricDelta{{Name: "ns/op", Base: 100, Head: 90, DeltaPct: -10, Valid: true}},
		},
		{
			name: "zero base and non-zero head is not valid",
			base: bench("allocs/op", 0),
			head: bench("allocs/op", 5),
			want: []MetricDelta{{Name: "allocs/op", Base: 0, Head: 5, Valid: false}},
		},
		{
			name: "zero on both sides is a valid 0 percent",
			base: bench("allocs/op", 0),
			head: bench("allocs/op", 0),
			want: []MetricDelta{{Name: "allocs/op", Base: 0, Head: 0, DeltaPct: 0, Valid: true}},
		},
		{
			name: "metric present on one side only is left out",
			base: bench("ns/op", 100),
			head: bench("B/op", 8),
			want: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := metricDeltas(tc.base, tc.head)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("metricDeltas = %+v, want %+v", got, tc.want)
			}
			for _, d := range got {
				if math.IsInf(d.DeltaPct, 0) || math.IsNaN(d.DeltaPct) {
					t.Errorf("DeltaPct = %v, must never be Inf/NaN", d.DeltaPct)
				}
			}
		})
	}
}

func TestMetricDeltasKeepsBaseOrder(t *testing.T) {
	mk := func(ns, b float64) model.Benchmark {
		return model.Benchmark{Samples: []model.Sample{{Metrics: []model.Metric{
			{Name: "ns/op", Value: ns}, {Name: "B/op", Value: b},
		}}}}
	}
	got := metricDeltas(mk(100, 10), mk(100, 10))
	if len(got) != 2 || got[0].Name != "ns/op" || got[1].Name != "B/op" {
		t.Errorf("metricDeltas = %+v, want ns/op then B/op", got)
	}
}

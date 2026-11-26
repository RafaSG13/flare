package compare

import (
	"reflect"
	"testing"

	"github.com/RafaSG13/flare/internal/model"
)

func TestMedian(t *testing.T) {
	tests := []struct {
		name   string
		in     []float64
		want   float64
		wantOK bool
	}{
		{"odd, unsorted", []float64{3, 1, 2, 10, 2}, 2, true},
		{"even", []float64{1, 2, 3, 4}, 2.5, true},
		{"single", []float64{7}, 7, true},
		{"outlier does not move it", []float64{10, 11, 10, 12, 1000}, 11, true},
		{"empty", []float64{}, 0, false},
		{"nil", nil, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := median(tc.in)
			if ok != tc.wantOK || got != tc.want {
				t.Errorf("median(%v) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestMedianDoesNotMutateInput(t *testing.T) {
	in := []float64{3, 1, 2}
	median(in)
	if want := []float64{3, 1, 2}; !reflect.DeepEqual(in, want) {
		t.Errorf("input after median = %v, want %v", in, want)
	}
}

func TestValues(t *testing.T) {
	b := model.Benchmark{Name: "BenchmarkA", Samples: []model.Sample{
		{Metrics: []model.Metric{{Name: model.MetricNsPerOp, Value: 10}, {Name: model.MetricBytesPerOp, Value: 8}}},
		{Metrics: []model.Metric{{Name: model.MetricBytesPerOp, Value: 8}}}, // no ns/op: skipped
		{Metrics: []model.Metric{{Name: model.MetricNsPerOp, Value: 12}}},
	}}

	if got, want := values(b, model.MetricNsPerOp), []float64{10, 12}; !reflect.DeepEqual(got, want) {
		t.Errorf("values(ns/op) = %v, want %v", got, want)
	}
	if got := values(b, "nope"); len(got) != 0 {
		t.Errorf("values(unknown) = %v, want empty", got)
	}
}

func TestIndex(t *testing.T) {
	r := model.Run{Benchmarks: []model.Benchmark{{Name: "A"}, {Name: "B"}}}
	idx := index(r)
	if len(idx) != 2 || idx["A"].Name != "A" || idx["B"].Name != "B" {
		t.Errorf("index = %+v", idx)
	}
}

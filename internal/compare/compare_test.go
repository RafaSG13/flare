package compare

import (
	"testing"

	"flare/internal/model"
)

func nsBench(name string, nsPerOp float64) model.Benchmark {
	return model.Benchmark{
		Name: name,
		Samples: []model.Sample{{
			Iterations: 1,
			Metrics:    []model.Metric{{Name: model.MetricNsPerOp, Unit: "ns/op", Value: nsPerOp}},
		}},
	}
}

func TestCompareVerdicts(t *testing.T) {
	tests := []struct {
		name          string
		head          float64
		wantVerdict   Verdict
		wantRegressed bool
	}{
		{"regression 10%", 110, Regression, true},
		{"noise 2%", 102, Noise, false},
		{"improvement 10%", 90, Improvement, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := model.Run{Benchmarks: []model.Benchmark{nsBench("BenchA", 100)}}
			head := model.Run{Benchmarks: []model.Benchmark{nsBench("BenchA", tt.head)}}

			got := Compare(base, head, Options{})
			if len(got.Benchmarks) != 1 {
				t.Fatalf("got %d benchmarks, want 1", len(got.Benchmarks))
			}
			if v := got.Benchmarks[0].Verdict; v != tt.wantVerdict {
				t.Errorf("verdict: got %v, want %v", v, tt.wantVerdict)
			}
			if got.HasRegression != tt.wantRegressed {
				t.Errorf("HasRegression: got %v, want %v", got.HasRegression, tt.wantRegressed)
			}
		})
	}
}

func TestCompareSortedAndCommonOnly(t *testing.T) {
	base := model.Run{Benchmarks: []model.Benchmark{nsBench("B", 100), nsBench("A", 100), nsBench("OnlyBase", 1)}}
	head := model.Run{Benchmarks: []model.Benchmark{nsBench("C", 1), nsBench("B", 100), nsBench("A", 100)}}

	got := Compare(base, head, Options{})
	if len(got.Benchmarks) != 2 || got.Benchmarks[0].Name != "A" || got.Benchmarks[1].Name != "B" {
		t.Errorf("got %+v, want [A B]", got.Benchmarks)
	}
}

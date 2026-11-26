package gobench

import (
	"os"
	"testing"

	"github.com/RafaSG13/flare/internal/model"
)

func TestParseSample(t *testing.T) {
	f, err := os.Open("../../../testdata/gobench/sample.txt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if error := f.Close(); error != nil {
			t.Errorf("Error closing flare file")
		}
	})

	run, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if run.Schema != model.SchemaV1 {
		t.Errorf("Schema = %q, want %q", run.Schema, model.SchemaV1)
	}

	wantNames := []string{"BenchmarkConcat", "BenchmarkBuilder"} // order of first appearance, "-10" trimmed
	if len(run.Benchmarks) != len(wantNames) {
		t.Fatalf("got %d benchmarks, want %d", len(run.Benchmarks), len(wantNames))
	}
	for i, b := range run.Benchmarks {
		if b.Name != wantNames[i] {
			t.Errorf("benchmark %d: name %q, want %q", i, b.Name, wantNames[i])
		}
		if len(b.Samples) != 5 {
			t.Errorf("%s: %d samples, want 5", b.Name, len(b.Samples))
		}
		for _, s := range b.Samples {
			if len(s.Metrics) != 3 {
				t.Errorf("%s: %d metrics, want 3", b.Name, len(s.Metrics))
			}
		}
	}

	first := run.Benchmarks[0].Samples[0]
	if first.Iterations != 548715 {
		t.Errorf("iterations = %d, want 548715", first.Iterations)
	}
	want := model.Metric{Name: model.MetricNsPerOp, Unit: "ns/op", Value: 2152}
	if first.Metrics[0] != want {
		t.Errorf("first metric = %+v, want %+v", first.Metrics[0], want)
	}
}

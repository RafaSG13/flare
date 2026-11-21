package gobench

import (
	"os"
	"strings"
	"testing"

	"flare/internal/model"
)

func TestParseSample(t *testing.T) {
	f, err := os.Open("../../../testdata/gobench/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	run, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse: %v", err)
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

func TestParse(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		wantErr        bool
		wantBenchmarks int
		wantSamples    int // total across benchmarks
		wantName       string
		wantMetrics    int // metrics in the first sample
	}{
		{
			name:           "with benchmem",
			input:          "BenchmarkA 1000 12.5 ns/op 56 B/op 2 allocs/op\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 3,
		},
		{
			name:           "without benchmem",
			input:          "BenchmarkA 1000 12.5 ns/op\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 1,
		},
		{
			name:           "GOMAXPROCS suffix is trimmed",
			input:          "BenchmarkA-8 1000 12.5 ns/op\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 1,
		},
		{
			name:           "hyphen that is not a procs suffix is kept",
			input:          "BenchmarkA-foo 1000 12.5 ns/op\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA-foo", wantMetrics: 1,
		},
		{
			name:           "repetitions are grouped",
			input:          "BenchmarkA-8 1000 12 ns/op\nBenchmarkA-8 1000 13 ns/op\nBenchmarkB-8 10 5 ns/op\n",
			wantBenchmarks: 2, wantSamples: 3, wantName: "BenchmarkA", wantMetrics: 1,
		},
		{
			name:           "headers and trailers are ignored",
			input:          "goos: linux\ngoarch: amd64\npkg: x\ncpu: y\nBenchmarkA 1 2 ns/op\nPASS\nok  \tx\t1.2s\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 1,
		},
		{
			name:           "bare name line from -v is skipped",
			input:          "BenchmarkA\nBenchmarkA 1 2 ns/op\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 1,
		},
		{
			name:           "custom unit",
			input:          "BenchmarkA 1 2 ns/op 9.5 MB/s\n",
			wantBenchmarks: 1, wantSamples: 1, wantName: "BenchmarkA", wantMetrics: 2,
		},
		{name: "non numeric iterations", input: "BenchmarkA x 12 ns/op\n", wantErr: true},
		{name: "non numeric value", input: "BenchmarkA 1000 abc ns/op\n", wantErr: true},
		{name: "odd number of fields", input: "BenchmarkA 1000 12 ns/op 56\n", wantErr: true},
		{name: "no metrics", input: "BenchmarkA 1000\n", wantErr: true},
		{name: "empty input", input: "", wantErr: true},
		{name: "only headers", input: "goos: linux\ngoarch: amd64\npkg: x\n", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			run, err := Parse(strings.NewReader(tc.input))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(run.Benchmarks) != tc.wantBenchmarks {
				t.Fatalf("got %d benchmarks, want %d", len(run.Benchmarks), tc.wantBenchmarks)
			}
			samples := 0
			for _, b := range run.Benchmarks {
				samples += len(b.Samples)
			}
			if samples != tc.wantSamples {
				t.Errorf("got %d samples, want %d", samples, tc.wantSamples)
			}
			if got := run.Benchmarks[0].Name; got != tc.wantName {
				t.Errorf("name = %q, want %q", got, tc.wantName)
			}
			if got := len(run.Benchmarks[0].Samples[0].Metrics); got != tc.wantMetrics {
				t.Errorf("metrics = %d, want %d", got, tc.wantMetrics)
			}
		})
	}
}

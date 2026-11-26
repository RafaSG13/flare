package cli

import (
	"bytes"
	"testing"

	"github.com/RafaSG13/flare/internal/compare"
)

func TestWriteTable(t *testing.T) {
	rep := compare.Report{Benchmarks: []compare.BenchmarkReport{{
		Name:    "BenchmarkX",
		Verdict: compare.Regression,
		Metrics: []compare.MetricDelta{
			{Name: "ns/op", Base: 100, Head: 120, DeltaPct: 20, Valid: true},
			{Name: "allocs/op", Base: 0, Head: 3, Valid: false},
		},
	}}}

	var buf bytes.Buffer
	writeTable(&buf, rep)

	want := "BENCHMARK   METRIC     BASE  HEAD  DELTA   VERDICT\n" +
		"BenchmarkX  ns/op      100   120   +20.0%  regression\n" +
		"BenchmarkX  allocs/op  0     3     n/a     \n"
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

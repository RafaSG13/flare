package model

import "time"

// SchemaV1 identifies the first version of the Flare JSON format. It is
// written into every Run so files on disk say which format they follow.
const SchemaV1 = "flare/v1"

// Run is one execution of a benchmark suite: every benchmark measured in
// that execution, however many times each was repeated.
type Run struct {
	Schema     string      `json:"schema"`
	Meta       Meta        `json:"meta"`
	Benchmarks []Benchmark `json:"benchmarks"`
}

// Meta describes the circumstances of a Run: when, where and from which
// code it was measured. It is what lets a history of runs be ordered and
// read later.
type Meta struct {
	Commit string    `json:"commit,omitempty"` // short git commit hash, if the run was made inside a repository
	Date   time.Time `json:"date"`
	Label  string    `json:"label,omitempty"` // free text chosen by the user, e.g. "before-refactor"
	Host   string    `json:"host,omitempty"`  // machine the benchmarks ran on
}

// Benchmark groups all the samples taken for a single benchmark name.
type Benchmark struct {
	Name    string   `json:"name"`
	Samples []Sample `json:"samples"`
}

// Sample is one repetition of a benchmark (one line of output for each
// repetition requested with `go test -count=N`).
type Sample struct {
	Iterations int64    `json:"iterations"`
	Metrics    []Metric `json:"metrics"`
}

// Metric is a single measured value, e.g. 1234 ns/op.
type Metric struct {
	Name  string  `json:"name"`
	Unit  string  `json:"unit,omitempty"`
	Value float64 `json:"value"`
}

// Names of the metrics reported by `go test -bench -benchmem`. For that
// format the metric name and its unit coincide.
const (
	MetricNsPerOp     = "ns/op"
	MetricBytesPerOp  = "B/op"
	MetricAllocsPerOp = "allocs/op"
)

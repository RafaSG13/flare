package model

// SchemaV1 identifies the first version of the Flare JSON format. It is
// written into every Run so files on disk say which format they follow.
const SchemaV1 = "flare/v1"

// Run is one execution of a benchmark suite: every benchmark measured in
// that execution, however many times each was repeated.
type Run struct {
	Schema     string      `json:"schema"`
	Benchmarks []Benchmark `json:"benchmarks"`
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

package gobench

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/RafaSG13/flare/internal/importer"
	"github.com/RafaSG13/flare/internal/model"
)

// Parse reads the text output of `go test -bench` and returns it as a
// model.Run.
//
// Only lines that start with "Benchmark" are interpreted; headers (goos,
// goarch, pkg, cpu) and trailers (PASS, ok ...) are ignored. Samples of the
// same benchmark (one per `-count` repetition) are grouped under a single
// model.Benchmark, in order of first appearance. The "-N" GOMAXPROCS suffix
// is removed from names so runs from different machines are comparable.
//
// Any metric unit is accepted, so output without -benchmem (only ns/op) and
// with custom b.ReportMetric units both parse.
func Parse(r io.Reader) (model.Run, error) {
	run := model.Run{Schema: model.SchemaV1}
	index := make(map[string]int) // benchmark name -> position in run.Benchmarks

	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := scanner.Text()
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			// With -v, go prints the bare name before the result line.
			continue
		}

		name, sample, err := parseLine(fields)
		if err != nil {
			return model.Run{}, fmt.Errorf("gobench: línea %d: %w", n, err)
		}

		i, ok := index[name]
		if !ok {
			i = len(run.Benchmarks)
			index[name] = i
			run.Benchmarks = append(run.Benchmarks, model.Benchmark{Name: name})
		}
		run.Benchmarks[i].Samples = append(run.Benchmarks[i].Samples, sample)
	}
	if err := scanner.Err(); err != nil {
		return model.Run{}, fmt.Errorf("gobench: %w", err)
	}
	if len(run.Benchmarks) == 0 {
		return model.Run{}, errors.New("gobench: no hay líneas de benchmark")
	}
	return run, nil
}

// parseLine converts the fields of one result line:
//
//	BenchmarkBuilder-8  1000000  1234 ns/op  56 B/op  2 allocs/op
func parseLine(fields []string) (string, model.Sample, error) {
	iterations, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return "", model.Sample{}, fmt.Errorf("iteraciones inválidas %q: %w", fields[1], err)
	}

	pairs := fields[2:]
	if len(pairs) == 0 || len(pairs)%2 != 0 {
		return "", model.Sample{}, fmt.Errorf("se esperaban pares valor/unidad, hay %d campos", len(pairs))
	}

	sample := model.Sample{Iterations: iterations}
	for i := 0; i < len(pairs); i += 2 {
		value, err := strconv.ParseFloat(pairs[i], 64)
		if err != nil {
			return "", model.Sample{}, fmt.Errorf("valor inválido %q: %w", pairs[i], err)
		}
		unit := pairs[i+1]
		sample.Metrics = append(sample.Metrics, model.Metric{Name: unit, Unit: unit, Value: value})
	}
	return trimProcs(fields[0]), sample, nil
}

// trimProcs removes the "-N" GOMAXPROCS suffix that go test appends to the
// benchmark name ("BenchmarkFoo-8" -> "BenchmarkFoo").
func trimProcs(name string) string {
	i := strings.LastIndexByte(name, '-')
	if i <= 0 || i == len(name)-1 {
		return name
	}
	for _, c := range name[i+1:] {
		if c < '0' || c > '9' {
			return name
		}
	}
	return name[:i]
}

// Importer adapts Parse to the importer.Importer interface.
type Importer struct{}

var _ importer.Importer = Importer{}

// Name returns the format name used by `flare import --format`.
func (Importer) Name() string { return "gobench" }

// Import parses `go test -bench` output; see Parse.
func (Importer) Import(r io.Reader) (model.Run, error) { return Parse(r) }

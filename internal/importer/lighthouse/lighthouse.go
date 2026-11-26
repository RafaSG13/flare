package lighthouse

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/RafaSG13/flare/internal/importer"
	"github.com/RafaSG13/flare/internal/model"
)

// auditIDs are the audits imported, in the order they appear in the run.
var auditIDs = []string{
	"first-contentful-paint",
	"largest-contentful-paint",
	"total-blocking-time",
	"cumulative-layout-shift",
	"speed-index",
}

// report is the minimal subset of a Lighthouse JSON report that is read.
type report struct {
	FetchTime    string `json:"fetchTime"`
	RequestedURL string `json:"requestedUrl"`
	FinalURL     string `json:"finalUrl"`
	Audits       map[string]struct {
		NumericValue float64 `json:"numericValue"`
		NumericUnit  string  `json:"numericUnit"`
	} `json:"audits"`
}

// Importer reads Lighthouse JSON reports.
type Importer struct{}

var _ importer.Importer = Importer{}

// Name returns the format name used by `flare import --format`.
func (Importer) Name() string { return "lighthouse" }

// Import decodes a Lighthouse report into a run with one benchmark (the page
// URL) and one sample holding a metric per known audit. Meta.Date is set from
// the report's fetchTime. It fails if none of the known audits is present.
func (Importer) Import(r io.Reader) (model.Run, error) {
	var rep report
	if err := json.NewDecoder(r).Decode(&rep); err != nil {
		return model.Run{}, fmt.Errorf("lighthouse: decode report: %w", err)
	}

	var metrics []model.Metric
	for _, id := range auditIDs {
		a, ok := rep.Audits[id]
		if !ok {
			continue
		}
		metrics = append(metrics, model.Metric{Name: id, Unit: a.NumericUnit, Value: a.NumericValue})
	}
	if len(metrics) == 0 {
		return model.Run{}, errors.New("lighthouse: no known audits found")
	}

	run := model.Run{Schema: model.SchemaV1}
	if rep.FetchTime != "" {
		t, err := time.Parse(time.RFC3339, rep.FetchTime)
		if err != nil {
			return model.Run{}, fmt.Errorf("lighthouse: fetchTime: %w", err)
		}
		run.Meta.Date = t
	}

	name := rep.FinalURL
	if name == "" {
		name = rep.RequestedURL
	}
	run.Benchmarks = []model.Benchmark{{
		Name:    name,
		Samples: []model.Sample{{Iterations: 1, Metrics: metrics}},
	}}
	return run, nil
}

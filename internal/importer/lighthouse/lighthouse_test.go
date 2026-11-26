package lighthouse_test

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/importer/lighthouse"
	"github.com/RafaSG13/flare/internal/model"
)

func TestImportGolden(t *testing.T) {
	f, err := os.Open("../../../testdata/lighthouse/report.json")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { f.Close() })

	run, err := lighthouse.Importer{}.Import(f)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	want := model.Run{
		Schema: model.SchemaV1,
		Meta:   model.Meta{Date: time.Date(2026, 11, 20, 10, 15, 30, 123000000, time.UTC)},
		Benchmarks: []model.Benchmark{{
			Name: "https://example.com/",
			Samples: []model.Sample{{Iterations: 1, Metrics: []model.Metric{
				{Name: "first-contentful-paint", Unit: "millisecond", Value: 1203.5},
				{Name: "largest-contentful-paint", Unit: "millisecond", Value: 2110.25},
				{Name: "total-blocking-time", Unit: "millisecond", Value: 145},
				{Name: "cumulative-layout-shift", Unit: "unitless", Value: 0.0412},
				{Name: "speed-index", Unit: "millisecond", Value: 1890.75},
			}}},
		}},
	}
	if !reflect.DeepEqual(run, want) {
		t.Errorf("got %+v, want %+v", run, want)
	}
}

func TestImportInvalid(t *testing.T) {
	tests := []struct {
		name, input string
	}{
		{"broken json", `{"audits":`},
		{"no audits", `{"finalUrl":"https://example.com/"}`},
		{"unknown audits only", `{"audits":{"foo":{"numericValue":1}}}`},
		{"bad fetchTime", `{"fetchTime":"yesterday","audits":{"speed-index":{"numericValue":1}}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run, err := lighthouse.Importer{}.Import(strings.NewReader(tt.input))
			if err == nil {
				t.Errorf("got nil error, want error")
			}
			if !strings.HasPrefix(err.Error(), "lighthouse:") {
				t.Errorf("got %q, want lighthouse: prefix", err)
			}
			if !reflect.DeepEqual(run, model.Run{}) {
				t.Errorf("got %+v, want zero run", run)
			}
		})
	}
}

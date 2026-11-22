package model

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestSchemaIsSerialized(t *testing.T) {
	data, err := json.Marshal(Run{Schema: SchemaV1})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if m["schema"] != "flare/v1" {
		t.Fatalf(`schema = %v, want "flare/v1" (json: %s)`, m["schema"], data)
	}
}

func TestRoundTrip(t *testing.T) {
	original := Run{
		Schema: SchemaV1,
		Meta: Meta{
			Commit: "3f2a9c1",
			Date:   time.Date(2026, 1, 21, 9, 30, 15, 0, time.UTC),
			Label:  "before",
			Host:   "laptop",
		},
		Benchmarks: []Benchmark{
			{
				Name: "BenchmarkConcat",
				Samples: []Sample{
					{Iterations: 548715, Metrics: []Metric{
						{Name: MetricNsPerOp, Unit: "ns/op", Value: 2152},
						{Name: MetricAllocsPerOp, Value: 99}, // no Unit: exercises omitempty
					}},
					{Iterations: 555627, Metrics: []Metric{
						{Name: MetricNsPerOp, Unit: "ns/op", Value: 2138.5},
						{Name: MetricAllocsPerOp, Value: 99},
					}},
				},
			},
			{
				Name: "BenchmarkBuilder",
				Samples: []Sample{
					{Iterations: 5284510, Metrics: []Metric{
						{Name: MetricNsPerOp, Unit: "ns/op", Value: 228.4},
						{Name: MetricBytesPerOp, Unit: "B/op", Value: 248},
					}},
					{Iterations: 5216080, Metrics: []Metric{
						{Name: MetricNsPerOp, Unit: "ns/op", Value: 229.2},
						{Name: MetricBytesPerOp, Value: 248},
					}},
				},
			},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got Run
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !reflect.DeepEqual(original, got) {
		t.Fatalf("round trip changed the value:\n got  %+v\n want %+v\njson: %s", got, original, data)
	}
}

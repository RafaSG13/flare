package runlog_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/evaluator"
	"github.com/RafaSG13/flare/internal/runlog"
)

func TestRoundTrip(t *testing.T) {
	want := runlog.Manifest{
		Schema: runlog.SchemaV1, Experiment: "e", Label: "omp haiku/low", Harness: "omp", Model: "haiku", Effort: "low",
		Args: []string{"--no-skills"}, Proxy: true, Started: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC), Samples: 2,
		Cases: []runlog.Case{
			{ID: "a", Sample: 1, Status: runlog.StatusPass, DurationMs: 1200, Trace: "a.1.trace.json",
				Results: []evaluator.Result{{Name: "contains", Type: "contains", Passed: true, Detail: "ok"}}},
			{ID: "a", Sample: 2, Status: runlog.StatusError, Error: "timeout"},
		},
	}
	var buf bytes.Buffer
	if err := want.Write(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := runlog.Load(&buf)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadErrors(t *testing.T) {
	base := `"schema":"flare.run/v1","experiment":"e","label":"l","harness":"omp","proxy":true,"started":"2026-12-16T10:00:00Z","samples":1`
	tests := []struct{ name, in, want string }{
		{"bad json", `{`, "runlog:"},
		{"unknown field", `{` + base + `,"bogus":1,"cases":[]}`, "unknown field"},
		{"bad schema", `{"schema":"x"}`, `unsupported schema "x"`},
		{"missing label", `{"schema":"flare.run/v1","experiment":"e","harness":"omp","samples":1}`, "required"},
		{"zero samples", `{"schema":"flare.run/v1","experiment":"e","label":"l","harness":"omp","samples":0}`, "samples must be >= 1"},
		{"bad status", `{` + base + `,"cases":[{"id":"a","sample":1,"status":"maybe"}]}`, `unknown status "maybe"`},
		{"sample out of range", `{` + base + `,"cases":[{"id":"a","sample":2,"status":"pass"}]}`, "bad id"},
		{"empty id", `{` + base + `,"cases":[{"id":"","sample":1,"status":"pass"}]}`, "bad id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := runlog.Load(strings.NewReader(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want containing %q", err, tt.want)
			}
			if m.Schema != "" {
				t.Errorf("got %+v, want zero Manifest on error", m)
			}
		})
	}
}

func TestCaseScore(t *testing.T) {
	res := []evaluator.Result{{Passed: true, Weight: 1}, {Passed: false, Weight: 1}}
	tests := []struct {
		name string
		c    runlog.Case
		want float64
	}{
		{"error", runlog.Case{Status: runlog.StatusError, Results: res}, 0},
		{"partial", runlog.Case{Status: runlog.StatusFail, Results: res}, 0.5},
		{"pass without results", runlog.Case{Status: runlog.StatusPass}, 1},
		{"fail without results", runlog.Case{Status: runlog.StatusFail}, 0},
	}
	for _, tt := range tests {
		if got := tt.c.Score(); got != tt.want {
			t.Errorf("%s: Score = %v, want %v", tt.name, got, tt.want)
		}
	}
}

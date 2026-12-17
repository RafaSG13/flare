package runlog

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/RafaSG13/flare/internal/evaluator"
)

// SchemaV1 identifies version 1 of the run manifest.
const SchemaV1 = "flare.run/v1"

// Sample outcomes.
const (
	StatusPass  = "pass"  // every evaluator passed
	StatusFail  = "fail"  // the run finished and at least one evaluator failed
	StatusError = "error" // the run itself failed: crash, timeout, unparsable stream
)

// Manifest describes one `flare run` invocation: one configuration applied to
// every case of one experiment, Samples times each.
type Manifest struct {
	Schema      string    `json:"schema"`
	Experiment  string    `json:"experiment"`
	Label       string    `json:"label"` // name of the configuration in reports
	Harness     string    `json:"harness"`
	Model       string    `json:"model,omitempty"`
	Effort      string    `json:"effort,omitempty"`
	AutoApprove bool      `json:"auto_approve,omitempty"`
	Args        []string  `json:"args,omitempty"` // extra harness arguments
	Proxy       bool      `json:"proxy"`
	Started     time.Time `json:"started"`
	Samples     int       `json:"samples"` // highest sample number of any case
	// Setup is what each case id was run with; absent in runs made before
	// fingerprints existed.
	Setup map[string]CaseSetup `json:"setup,omitempty"`
	Cases []Case               `json:"cases"`
}

// CaseSetup identifies what a case was run with.
type CaseSetup struct {
	Spec    string `json:"spec"`              // experiment.Case.Fingerprint
	Workdir string `json:"workdir,omitempty"` // hash of the workdir template; empty without one
}

// Case is one sample of one case. File names are relative to the manifest's
// directory and empty when the file was not produced.
type Case struct {
	ID         string             `json:"id"`
	Sample     int                `json:"sample"`            // 1-based
	Variant    int                `json:"variant,omitempty"` // 0: the case prompt, i > 0: its i-th variant
	Status     string             `json:"status"`
	Error      string             `json:"error,omitempty"`
	Results    []evaluator.Result `json:"results,omitempty"`
	DurationMs float64            `json:"duration_ms,omitempty"`
	Trace      string             `json:"trace,omitempty"`
	Raw        string             `json:"raw,omitempty"`
	Requests   string             `json:"requests,omitempty"`
	Metrics    string             `json:"metrics,omitempty"`
}

// Score grades the sample in [0, 1]: 0 when the run errored, the evaluators'
// score otherwise. A finished sample without recorded results scores 1 when it
// passed and 0 when it failed.
func (c Case) Score() float64 {
	switch {
	case c.Status == StatusError:
		return 0
	case len(c.Results) > 0:
		return evaluator.Score(c.Results)
	case c.Status == StatusPass:
		return 1
	}
	return 0
}

// Scores returns the score of every sample, grouped by case id.
func (m Manifest) Scores() map[string][]float64 {
	out := map[string][]float64{}
	for _, c := range m.Cases {
		out[c.ID] = append(out[c.ID], c.Score())
	}
	return out
}

// Load decodes and validates a manifest. On error it returns the zero value.
func Load(r io.Reader) (Manifest, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("runlog: %w", err)
	}
	if m.Schema != SchemaV1 {
		return Manifest{}, fmt.Errorf("runlog: unsupported schema %q, want %q", m.Schema, SchemaV1)
	}
	if m.Experiment == "" || m.Label == "" || m.Harness == "" {
		return Manifest{}, fmt.Errorf("runlog: experiment, label and harness are required")
	}
	if m.Samples < 1 {
		return Manifest{}, fmt.Errorf("runlog: samples must be >= 1, got %d", m.Samples)
	}
	for i, c := range m.Cases {
		switch c.Status {
		case StatusPass, StatusFail, StatusError:
		default:
			return Manifest{}, fmt.Errorf("runlog: cases[%d]: unknown status %q", i, c.Status)
		}
		if c.ID == "" || c.Sample < 1 || c.Sample > m.Samples {
			return Manifest{}, fmt.Errorf("runlog: cases[%d]: bad id %q or sample %d (samples: %d)", i, c.ID, c.Sample, m.Samples)
		}
	}
	return m, nil
}

// Write encodes m as indented JSON.
func (m Manifest) Write(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}

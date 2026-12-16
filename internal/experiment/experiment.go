package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/RafaSG13/flare/internal/evaluator"
	"github.com/RafaSG13/flare/internal/trace"
)

// SchemaV1 identifies version 1 of the experiment format.
const SchemaV1 = "flare.experiment/v1"

// Experiment is a validated dataset of cases.
type Experiment struct {
	Name        string
	Description string
	Cases       []Case
}

// Case is one prompt and the evaluators that judge the agent's run on it.
type Case struct {
	ID         string
	Prompt     string
	Tags       []string
	Workdir    string                // template directory copied per run; case value, else experiment value; may be empty
	Evaluators []evaluator.Evaluator // experiment-level first, then case-level
}

// CaseResult is the outcome of every evaluator of a case on one trace.
type CaseResult struct {
	CaseID  string             `json:"case_id"`
	Passed  bool               `json:"passed"` // every evaluator passed
	Score   float64            `json:"score"`  // in [0, 1], see evaluator.Score
	Results []evaluator.Result `json:"results"`
}

type fileExperiment struct {
	Schema      string            `json:"schema"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Workdir     string            `json:"workdir"`
	Evaluators  []json.RawMessage `json:"evaluators"`
	Cases       []fileCase        `json:"cases"`
}

type fileCase struct {
	ID         string            `json:"id"`
	Prompt     string            `json:"prompt"`
	Tags       []string          `json:"tags"`
	Workdir    string            `json:"workdir"`
	Evaluators []json.RawMessage `json:"evaluators"`
}

// Load decodes and validates an experiment, compiling its evaluators. A JSON
// error stops validation; every other violation is reported together. On error
// it returns the zero Experiment.
func Load(r io.Reader) (Experiment, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var f fileExperiment
	if err := dec.Decode(&f); err != nil {
		return Experiment{}, fmt.Errorf("experiment: %w", err)
	}

	var errs []error
	addf := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("experiment: "+format, args...))
	}

	if f.Schema != SchemaV1 {
		addf("unsupported schema %q, want %q", f.Schema, SchemaV1)
	}
	if strings.TrimSpace(f.Name) == "" {
		addf("missing name")
	}
	if len(f.Cases) == 0 {
		addf("no cases")
	}

	var shared []evaluator.Evaluator
	for j, raw := range f.Evaluators {
		ev, err := evaluator.Parse(raw)
		if err != nil {
			addf("evaluators[%d]: %v", j, err)
			continue
		}
		shared = append(shared, ev)
	}

	cases := make([]Case, 0, len(f.Cases))
	seen := make(map[string]bool, len(f.Cases))
	for i, fc := range f.Cases {
		switch {
		case fc.ID == "":
			addf("cases[%d]: missing id", i)
		case seen[fc.ID]:
			addf("cases[%d]: duplicate id %q", i, fc.ID)
		default:
			seen[fc.ID] = true
		}
		if strings.TrimSpace(fc.Prompt) == "" {
			addf("cases[%d] (%s): missing prompt", i, fc.ID)
		}
		evs := append([]evaluator.Evaluator(nil), shared...)
		for j, raw := range fc.Evaluators {
			ev, err := evaluator.Parse(raw)
			if err != nil {
				addf("cases[%d].evaluators[%d]: %v", i, j, err)
				continue
			}
			evs = append(evs, ev)
		}
		if len(shared) == 0 && len(fc.Evaluators) == 0 {
			addf("cases[%d] (%s): no evaluators", i, fc.ID)
		}
		workdir := fc.Workdir
		if workdir == "" {
			workdir = f.Workdir
		}
		cases = append(cases, Case{ID: fc.ID, Prompt: fc.Prompt, Tags: fc.Tags, Workdir: workdir, Evaluators: evs})
	}

	if len(errs) > 0 {
		return Experiment{}, errors.Join(errs...)
	}
	return Experiment{Name: f.Name, Description: f.Description, Cases: cases}, nil
}

// Case returns the case with the given id.
func (e Experiment) Case(id string) (Case, bool) {
	for _, c := range e.Cases {
		if c.ID == id {
			return c, true
		}
	}
	return Case{}, false
}

// Select returns the cases that carry at least one tag of include (every case
// when include is empty) and none of exclude, in experiment order.
func (e Experiment) Select(include, exclude []string) []Case {
	var out []Case
	for _, c := range e.Cases {
		if (len(include) == 0 || c.hasAny(include)) && !c.hasAny(exclude) {
			out = append(out, c)
		}
	}
	return out
}

func (c Case) hasAny(tags []string) bool {
	for _, t := range tags {
		for _, ct := range c.Tags {
			if ct == t {
				return true
			}
		}
	}
	return false
}

// Evaluate runs every evaluator of c on t, in order.
func (c Case) Evaluate(t trace.Trace) CaseResult {
	res := CaseResult{CaseID: c.ID, Passed: true, Results: make([]evaluator.Result, 0, len(c.Evaluators))}
	for _, ev := range c.Evaluators {
		r := ev.Evaluate(t)
		if !r.Passed {
			res.Passed = false
		}
		res.Results = append(res.Results, r)
	}
	res.Score = evaluator.Score(res.Results)
	return res
}

package experiment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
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

// Tags that mark the role of a case in an optimization: tune on train, accept
// on validation, report once on test.
const (
	TagTrain      = "train"
	TagValidation = "validation"
	TagTest       = "test"
)

// Case is one prompt and the evaluators that judge the agent's run on it.
type Case struct {
	ID         string
	Prompt     string
	Variants   []string // other wordings of Prompt, see PromptFor
	Tags       []string
	Workdir    string                // template directory copied per run; case value, else experiment value; may be empty
	Evaluators []evaluator.Evaluator // experiment-level first, then case-level
	// Fingerprint identifies what is scored: the prompt, its variants and the
	// evaluators (experiment-level ones included), not tags or workdir. Runs
	// of the same case with different fingerprints are not comparable.
	Fingerprint string
}

// PromptFor returns the prompt of sample k (1-based) and its variant: 0 is
// Prompt, i > 0 is Variants[i-1]. Samples rotate through the prompt and its
// variants, so sample k gets the same wording in every configuration.
func (c Case) PromptFor(k int) (string, int) {
	i := (k - 1) % (1 + len(c.Variants))
	if i == 0 {
		return c.Prompt, 0
	}
	return c.Variants[i-1], i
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
	Variants   []string          `json:"variants"`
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
	var sharedRaw []json.RawMessage
	for j, raw := range f.Evaluators {
		ev, err := evaluator.Parse(raw)
		if err != nil {
			addf("evaluators[%d]: %v", j, err)
			continue
		}
		shared = append(shared, ev)
		compact, err := compactJSON(raw)
		if err != nil {
			addf("evaluators[%d]: %v", j, err)
			continue
		}
		sharedRaw = append(sharedRaw, compact)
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
		wordings := map[string]bool{strings.TrimSpace(fc.Prompt): true}
		for j, v := range fc.Variants {
			switch t := strings.TrimSpace(v); {
			case t == "":
				addf("cases[%d] (%s): variants[%d] is empty", i, fc.ID, j)
			case wordings[t]:
				addf("cases[%d] (%s): variants[%d] repeats the prompt or another variant", i, fc.ID, j)
			default:
				wordings[t] = true
			}
		}
		evs := append([]evaluator.Evaluator(nil), shared...)
		evRaw := append([]json.RawMessage(nil), sharedRaw...)
		for j, raw := range fc.Evaluators {
			ev, err := evaluator.Parse(raw)
			if err != nil {
				addf("cases[%d].evaluators[%d]: %v", i, j, err)
				continue
			}
			evs = append(evs, ev)
			compact, err := compactJSON(raw)
			if err != nil {
				addf("cases[%d].evaluators[%d]: %v", i, j, err)
				continue
			}
			evRaw = append(evRaw, compact)
		}
		if len(shared) == 0 && len(fc.Evaluators) == 0 {
			addf("cases[%d] (%s): no evaluators", i, fc.ID)
		}
		workdir := fc.Workdir
		if workdir == "" {
			workdir = f.Workdir
		}
		cases = append(cases, Case{
			ID: fc.ID, Prompt: fc.Prompt, Variants: fc.Variants, Tags: fc.Tags, Workdir: workdir, Evaluators: evs,
			Fingerprint: fingerprint(fc.Prompt, fc.Variants, evRaw),
		})
	}

	if len(errs) > 0 {
		return Experiment{}, errors.Join(errs...)
	}
	return Experiment{Name: f.Name, Description: f.Description, Cases: cases}, nil
}

func compactJSON(raw json.RawMessage) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fingerprint hashes what a case scores: prompt, variants and evaluators.
func fingerprint(prompt string, variants []string, evaluators []json.RawMessage) string {
	b, _ := json.Marshal(struct {
		Prompt     string            `json:"prompt"`
		Variants   []string          `json:"variants,omitempty"`
		Evaluators []json.RawMessage `json:"evaluators"`
	}{prompt, variants, evaluators})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

// Split assigns every id to TagTrain, TagValidation or TagTest at random
// (seeded), with about the given fractions; each nonzero fraction gets at
// least one case and train keeps at least one.
func Split(ids []string, seed uint64, validation, test float64) (map[string]string, error) {
	if validation < 0 || validation >= 1 || test < 0 || test >= 1 || validation+test >= 1 {
		return nil, fmt.Errorf("experiment: split: fractions must lie in [0, 1) and sum to less than 1, got validation %v and test %v", validation, test)
	}
	n := len(ids)
	size := func(frac float64) int {
		k := int(math.Round(float64(n) * frac))
		if frac > 0 {
			k = max(k, 1)
		}
		return k
	}
	nv, nt := size(validation), size(test)
	if n-nv-nt < 1 {
		return nil, fmt.Errorf("experiment: split: %d cases cannot fill train, validation and test", n)
	}
	shuffled := slices.Clone(ids)
	rand.New(rand.NewPCG(seed, seed)).Shuffle(n, func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	out := make(map[string]string, n)
	for i, id := range shuffled {
		switch {
		case i < nt:
			out[id] = TagTest
		case i < nt+nv:
			out[id] = TagValidation
		default:
			out[id] = TagTrain
		}
	}
	return out, nil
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

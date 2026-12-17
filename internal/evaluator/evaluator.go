package evaluator

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/RafaSG13/flare/internal/trace"
)

// Evaluator checks one property of a trace.
type Evaluator interface {
	Evaluate(t trace.Trace) Result
}

// Result is the outcome of one evaluator on one trace. Weight and Required
// come from the evaluator's spec and feed Score; a Weight of 0 (results
// written before weights existed) counts as 1.
type Result struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Passed   bool    `json:"passed"`
	Detail   string  `json:"detail"`
	Weight   float64 `json:"weight,omitempty"`
	Required bool    `json:"required,omitempty"`
}

// Score grades one sample in [0, 1] from the results of its evaluators: the
// weighted fraction of evaluators that passed, or 0 when a required evaluator
// failed. No results score 0.
func Score(results []Result) float64 {
	var got, total float64
	for _, r := range results {
		w := r.Weight
		if w <= 0 {
			w = 1
		}
		total += w
		if r.Passed {
			got += w
		} else if r.Required {
			return 0
		}
	}
	if total == 0 {
		return 0
	}
	return got / total
}

// base holds the fields common to every evaluator spec.
type base struct {
	Type     string   `json:"type"`
	Name     string   `json:"name,omitempty"`
	Weight   *float64 `json:"weight,omitempty"`   // share of the score; default 1
	Required bool     `json:"required,omitempty"` // a failure sets the score to 0
}

// checkBase validates the fields common to every evaluator spec.
func (b base) checkBase() error {
	if b.Weight != nil && *b.Weight <= 0 {
		return fmt.Errorf("weight must be > 0, got %v", *b.Weight)
	}
	return nil
}

// result builds a Result named after Name, or Type when Name is empty.
func (b base) result(passed bool, detail string) Result {
	name := b.Name
	if name == "" {
		name = b.Type
	}
	w := 1.0
	if b.Weight != nil {
		w = *b.Weight
	}
	return Result{Name: name, Type: b.Type, Passed: passed, Detail: detail, Weight: w, Required: b.Required}
}

// config is an Evaluator that decodes from a JSON spec and validates itself.
type config interface {
	Evaluator
	checkBase() error
	// init validates the decoded parameters and precomputes derived state.
	init() error
}

var registry = map[string]func() config{
	"exact":           func() config { return &exact{} },
	"contains":        func() config { return &contains{} },
	"not_contains":    func() config { return &notContains{} },
	"regex":           func() config { return &regex{} },
	"yes_no":          func() config { return &yesNo{} },
	"tool_called":     func() config { return &toolCalled{} },
	"tool_not_called": func() config { return &toolNotCalled{} },
	"tool_sequence":   func() config { return &toolSequence{} },
	"skill_used":      func() config { return &skillUsed{} },
	"max_tool_calls":  func() config { return &maxToolCalls{} },
	"no_tool_errors":  func() config { return &noToolErrors{} },
}

// Types returns the registered evaluator types, sorted.
func Types() []string {
	types := make([]string, 0, len(registry))
	for t := range registry {
		types = append(types, t)
	}
	sort.Strings(types)
	return types
}

// Parse builds an Evaluator from its JSON spec.
func Parse(raw json.RawMessage) (Evaluator, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("evaluator: %w", err)
	}
	if head.Type == "" {
		return nil, errors.New("evaluator: missing type")
	}
	newCfg, ok := registry[head.Type]
	if !ok {
		return nil, fmt.Errorf("evaluator: unknown type %q (known: %s)", head.Type, strings.Join(Types(), ", "))
	}
	cfg := newCfg()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("evaluator: %s: %w", head.Type, err)
	}
	if err := cfg.checkBase(); err != nil {
		return nil, fmt.Errorf("evaluator: %s: %w", head.Type, err)
	}
	if err := cfg.init(); err != nil {
		return nil, fmt.Errorf("evaluator: %s: %w", head.Type, err)
	}
	return cfg, nil
}

// clip shortens s to 80 runes, appending an ellipsis when it cut.
func clip(s string) string {
	const limit = 80
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

// Expected returns the literal strings ev requires in the output: the value of
// an exact or contains evaluator. Other evaluators give no literal worth
// looking for (not_contains, regex and yes_no hold no answer text).
func Expected(ev Evaluator) []string {
	switch e := ev.(type) {
	case *exact:
		return []string{e.Value}
	case *contains:
		return []string{e.Value}
	}
	return nil
}

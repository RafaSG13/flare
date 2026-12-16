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

// Result is the outcome of one evaluator on one trace.
type Result struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// base holds the fields common to every evaluator spec.
type base struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

// result builds a Result named after Name, or Type when Name is empty.
func (b base) result(passed bool, detail string) Result {
	name := b.Name
	if name == "" {
		name = b.Type
	}
	return Result{Name: name, Type: b.Type, Passed: passed, Detail: detail}
}

// config is an Evaluator that decodes from a JSON spec and validates itself.
type config interface {
	Evaluator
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

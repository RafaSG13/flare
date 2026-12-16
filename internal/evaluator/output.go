package evaluator

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/RafaSG13/flare/internal/trace"
)

func requireValue(v string) error {
	if v == "" {
		return errors.New("missing value")
	}
	return nil
}

// exact passes when the trimmed output equals value.
type exact struct {
	base
	Value      string `json:"value"`
	IgnoreCase bool   `json:"ignore_case"`
}

func (e *exact) init() error { return requireValue(e.Value) }

func (e *exact) Evaluate(t trace.Trace) Result {
	got := strings.TrimSpace(t.Output)
	ok := got == e.Value
	if e.IgnoreCase {
		ok = strings.EqualFold(got, e.Value)
	}
	return e.result(ok, fmt.Sprintf("output %q, want %q", clip(got), e.Value))
}

// contains passes when the output contains value.
type contains struct {
	base
	Value      string `json:"value"`
	IgnoreCase bool   `json:"ignore_case"`
}

func (c *contains) init() error { return requireValue(c.Value) }

func (c *contains) Evaluate(t trace.Trace) Result {
	ok := containsValue(t.Output, c.Value, c.IgnoreCase)
	if ok {
		return c.result(true, fmt.Sprintf("output contains %q", c.Value))
	}
	return c.result(false, fmt.Sprintf("output does not contain %q", c.Value))
}

// notContains passes when the output does not contain value.
type notContains struct {
	base
	Value      string `json:"value"`
	IgnoreCase bool   `json:"ignore_case"`
}

func (n *notContains) init() error { return requireValue(n.Value) }

func (n *notContains) Evaluate(t trace.Trace) Result {
	if containsValue(t.Output, n.Value, n.IgnoreCase) {
		return n.result(false, fmt.Sprintf("output contains %q", n.Value))
	}
	return n.result(true, fmt.Sprintf("output does not contain %q", n.Value))
}

func containsValue(s, value string, ignoreCase bool) bool {
	if ignoreCase {
		s, value = strings.ToLower(s), strings.ToLower(value)
	}
	return strings.Contains(s, value)
}

// regex passes when the output matches pattern.
type regex struct {
	base
	Pattern string `json:"pattern"`
	re      *regexp.Regexp
}

func (r *regex) init() error {
	if r.Pattern == "" {
		return errors.New("missing pattern")
	}
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}
	r.re = re
	return nil
}

func (r *regex) Evaluate(t trace.Trace) Result {
	if r.re.MatchString(t.Output) {
		return r.result(true, fmt.Sprintf("output matches /%s/", r.Pattern))
	}
	return r.result(false, fmt.Sprintf("output does not match /%s/", r.Pattern))
}

// yesNo passes when the first word of the output is the expected answer.
type yesNo struct {
	base
	Expected string `json:"expected"`
}

func (y *yesNo) init() error {
	if y.Expected != "yes" && y.Expected != "no" {
		return fmt.Errorf("expected must be \"yes\" or \"no\", got %q", y.Expected)
	}
	return nil
}

func (y *yesNo) Evaluate(t trace.Trace) Result {
	got := normalizeYesNo(t.Output)
	return y.result(got == y.Expected, fmt.Sprintf("answer %q, want %q", got, y.Expected))
}

// normalizeYesNo maps the first word of s to "yes", "no" or "unknown".
// Leading non-letters (markdown emphasis, quotes) are skipped.
func normalizeYesNo(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimLeftFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	end := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if end < 0 {
		end = len(s)
	}
	switch s[:end] {
	case "yes", "sí", "si", "true":
		return "yes"
	case "no", "false":
		return "no"
	}
	return "unknown"
}

package evaluator

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/RafaSG13/flare/internal/trace"
)

// countCalls counts the calls named tool whose raw JSON input contains
// inputContains (any input when empty).
func countCalls(t trace.Trace, tool, inputContains string) int {
	n := 0
	for _, c := range t.ToolCalls() {
		if c.Name != tool {
			continue
		}
		if inputContains != "" && !bytes.Contains(c.Input, []byte(inputContains)) {
			continue
		}
		n++
	}
	return n
}

// toolCalled passes when the number of matching calls is within [min, max].
type toolCalled struct {
	base
	Tool          string `json:"tool"`
	InputContains string `json:"input_contains"`
	Min           *int   `json:"min"`
	Max           *int   `json:"max"`
	lo            int
}

func (c *toolCalled) init() error {
	if c.Tool == "" {
		return errors.New("missing tool")
	}
	c.lo = 1
	if c.Min != nil {
		c.lo = *c.Min
	}
	if c.lo < 0 {
		return errors.New("min must be >= 0")
	}
	if c.Max != nil && *c.Max < c.lo {
		return errors.New("max must be >= min")
	}
	return nil
}

func (c *toolCalled) Evaluate(t trace.Trace) Result {
	n := countCalls(t, c.Tool, c.InputContains)
	if c.Max == nil {
		return c.result(n >= c.lo, fmt.Sprintf("tool %q called %d times (want >= %d)", c.Tool, n, c.lo))
	}
	return c.result(n >= c.lo && n <= *c.Max,
		fmt.Sprintf("tool %q called %d times (want %d..%d)", c.Tool, n, c.lo, *c.Max))
}

// toolNotCalled passes when no matching call exists.
type toolNotCalled struct {
	base
	Tool          string `json:"tool"`
	InputContains string `json:"input_contains"`
}

func (c *toolNotCalled) init() error {
	if c.Tool == "" {
		return errors.New("missing tool")
	}
	return nil
}

func (c *toolNotCalled) Evaluate(t trace.Trace) Result {
	n := countCalls(t, c.Tool, c.InputContains)
	return c.result(n == 0, fmt.Sprintf("tool %q called %d times (want 0)", c.Tool, n))
}

// toolSequence passes when tools is an ordered, not necessarily contiguous,
// subsequence of the tool call names.
type toolSequence struct {
	base
	Tools []string `json:"tools"`
}

func (s *toolSequence) init() error {
	if len(s.Tools) < 2 {
		return errors.New("tools needs at least 2 names")
	}
	for i, name := range s.Tools {
		if name == "" {
			return fmt.Errorf("tools[%d] is empty", i)
		}
	}
	return nil
}

func (s *toolSequence) Evaluate(t trace.Trace) Result {
	next := 0
	for _, c := range t.ToolCalls() {
		if c.Name == s.Tools[next] {
			next++
			if next == len(s.Tools) {
				return s.result(true, "sequence found")
			}
		}
	}
	return s.result(false, fmt.Sprintf("sequence broken at %q (step %d of %d)", s.Tools[next], next+1, len(s.Tools)))
}

// skillUsed passes when some tool call loaded the skill.
type skillUsed struct {
	base
	Skill string `json:"skill"`
}

func (s *skillUsed) init() error {
	if s.Skill == "" {
		return errors.New("missing skill")
	}
	return nil
}

func (s *skillUsed) Evaluate(t trace.Trace) Result {
	for _, c := range t.ToolCalls() {
		if c.Skill == s.Skill {
			return s.result(true, fmt.Sprintf("skill %q used", s.Skill))
		}
	}
	return s.result(false, fmt.Sprintf("skill %q not used", s.Skill))
}

// maxToolCalls passes when the trace has at most max tool calls.
type maxToolCalls struct {
	base
	Max *int `json:"max"`
}

func (m *maxToolCalls) init() error {
	if m.Max == nil {
		return errors.New("missing max")
	}
	if *m.Max < 0 {
		return errors.New("max must be >= 0")
	}
	return nil
}

func (m *maxToolCalls) Evaluate(t trace.Trace) Result {
	n := len(t.ToolCalls())
	return m.result(n <= *m.Max, fmt.Sprintf("%d tool calls (max %d)", n, *m.Max))
}

// noToolErrors passes when no tool call reported an error.
type noToolErrors struct {
	base
}

func (n *noToolErrors) init() error { return nil }

func (n *noToolErrors) Evaluate(t trace.Trace) Result {
	count, first := 0, ""
	for _, c := range t.ToolCalls() {
		if c.IsError {
			if count == 0 {
				first = c.Name
			}
			count++
		}
	}
	if count == 0 {
		return n.result(true, "0 tool errors")
	}
	return n.result(false, fmt.Sprintf("%d tool errors (first: %s)", count, first))
}

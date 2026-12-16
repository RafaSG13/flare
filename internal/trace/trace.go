package trace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// SchemaV1 identifies version 1 of the normalized trace format.
const SchemaV1 = "flare.trace/v1"

// Trace is the normalized record of one agent run on one case.
type Trace struct {
	Schema  string `json:"schema"`
	CaseID  string `json:"case_id,omitempty"`
	Harness string `json:"harness,omitempty"` // "claude-code", "omp", "pi"; informational
	Output  string `json:"output"`            // final answer text of the agent
	Steps   []Step `json:"steps"`             // in execution order
	// Usage is the token usage of the whole run as reported by the harness.
	Usage *Usage `json:"usage,omitempty"`
	// DurationMs is the wall-clock time of the run, set by the runner.
	DurationMs float64 `json:"duration_ms,omitempty"`
	// Requests are the model API requests the harness made, in start order.
	// Present only when the run went through the capture proxy.
	Requests []Request `json:"requests,omitempty"`
	// Context is what the harness put in front of the model before the task:
	// read from the first captured API request. Nil without the proxy.
	Context *Context `json:"context,omitempty"`
}

// Context describes the harness's preamble: the system prompt, the initial
// messages (instructions, reminders and the prompt itself), the tool
// definitions and the skills the harness advertises to the model. Everything
// in it is paid for on every request and competes for the model's attention.
type Context struct {
	SystemBytes  int     `json:"system_bytes"`     // text of the system prompt
	MessageBytes int     `json:"message_bytes"`    // text of the initial messages
	Tools        int     `json:"tools"`            // tool definitions
	ToolBytes    int     `json:"tool_bytes"`       // JSON of the tool definitions
	Skills       []Skill `json:"skills,omitempty"` // skills advertised, in listing order; a name may repeat
	SkillBytes   int     `json:"skill_bytes"`      // text of the skill listing
	// Tokens is the prompt size of that first request (input plus cache read
	// and write), when the proxy could read its usage.
	Tokens *int64 `json:"tokens,omitempty"`
}

// Skill is one skill as advertised to the model.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Usage counts tokens. Input excludes cached tokens, which are counted
// separately, as in the Anthropic API.
type Usage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int64 `json:"cache_write_tokens,omitempty"`
}

// Total returns the sum of every token counter.
func (u Usage) Total() int64 {
	return u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
}

// Request summarizes one HTTP request from the harness to the model API. The
// raw request and response bodies are not part of the trace; they live in the
// proxy's capture file.
type Request struct {
	Method        string    `json:"method"`
	Path          string    `json:"path"` // path and query, without host
	Status        int       `json:"status"`
	Start         time.Time `json:"start"`
	TTFBMs        float64   `json:"ttfb_ms"`     // request sent to first response body byte
	DurationMs    float64   `json:"duration_ms"` // request sent to last response body byte
	RequestBytes  int64     `json:"request_bytes"`
	ResponseBytes int64     `json:"response_bytes"`
	Error         string    `json:"error,omitempty"` // transport failure or interrupted body
	Model         string    `json:"model,omitempty"` // model that served the request, when known
	Usage         *Usage    `json:"usage,omitempty"` // tokens of this response, when the proxy could read them
}

// StepKind discriminates the payload of a Step.
type StepKind string

// Step kinds.
const (
	StepText     StepKind = "text"
	StepThinking StepKind = "thinking"
	StepToolCall StepKind = "tool_call"
)

// Step is one event of the agent run.
type Step struct {
	Kind StepKind  `json:"kind"`
	Text string    `json:"text,omitempty"` // text and thinking steps
	Tool *ToolCall `json:"tool,omitempty"` // tool_call steps only
}

// ToolCall is one tool invocation and its result.
type ToolCall struct {
	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input,omitempty"`
	Output  string          `json:"output,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
	Skill   string          `json:"skill,omitempty"` // skill loaded by this call, set by adapters
}

// Load decodes and validates one trace. On error it returns the zero Trace.
func Load(r io.Reader) (Trace, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var t Trace
	if err := dec.Decode(&t); err != nil {
		return Trace{}, fmt.Errorf("trace: %w", err)
	}
	if t.Schema != SchemaV1 {
		return Trace{}, fmt.Errorf("trace: unsupported schema %q, want %q", t.Schema, SchemaV1)
	}
	for i, s := range t.Steps {
		if err := s.validate(); err != nil {
			return Trace{}, fmt.Errorf("trace: steps[%d]: %w", i, err)
		}
	}
	return t, nil
}

func (s Step) validate() error {
	switch s.Kind {
	case StepToolCall:
		if s.Tool == nil || s.Tool.Name == "" {
			return errors.New("tool_call without tool name")
		}
	case StepText, StepThinking:
		if s.Tool != nil {
			return fmt.Errorf("%s step must not have tool", s.Kind)
		}
	default:
		return fmt.Errorf("unknown kind %q", s.Kind)
	}
	return nil
}

// ToolCalls returns the tool calls of t in execution order.
func (t Trace) ToolCalls() []ToolCall {
	var calls []ToolCall
	for _, s := range t.Steps {
		if s.Kind == StepToolCall && s.Tool != nil {
			calls = append(calls, *s.Tool)
		}
	}
	return calls
}

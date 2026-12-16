package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/RafaSG13/flare/internal/trace"
)

type claudeCode struct{}

func (claudeCode) Name() string { return "claude-code" }

func (claudeCode) Command(cfg Config, prompt string) Cmd {
	flags := []string{"-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence"}
	if cfg.Model != "" {
		flags = append(flags, "--model", cfg.Model)
	}
	if cfg.Effort != "" {
		flags = append(flags, "--effort", cfg.Effort)
	}
	if cfg.AutoApprove {
		flags = append(flags, "--permission-mode", "bypassPermissions")
	}
	c := command("claude", cfg, flags, prompt, true)
	if cfg.BaseURL != "" {
		c.Env = []string{"ANTHROPIC_BASE_URL=" + cfg.BaseURL}
	}
	return c
}

// claudeEvent is the subset of a `claude -p --output-format stream-json` line
// that Parse reads. Unknown event types and fields are ignored: the stream
// carries hooks, rate limits and other events that are not part of the trace.
type claudeEvent struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	// Message is an object on assistant and user events but a plain string on
	// some system events (for example permission_denied), so it is decoded
	// only for the events that need it.
	Message json.RawMessage `json:"message"`
	Usage   *struct {
		InputTokens              int64 `json:"input_tokens"`
		OutputTokens             int64 `json:"output_tokens"`
		CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"` // on result events: the exact total of the run
	Result  json.RawMessage `json:"result"` // a string on result events; other events may use it differently
	IsError bool            `json:"is_error"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// Parse reads the stream of one Claude Code run. Events of sub-agents
// (parent_tool_use_id set) are skipped: the trace covers the main agent only.
func (claudeCode) Parse(r io.Reader) (trace.Trace, error) {
	dec := json.NewDecoder(r)
	t := trace.Trace{Schema: trace.SchemaV1, Harness: "claude-code"}
	calls := map[string]*trace.ToolCall{}
	done := false

	for n := 1; ; n++ {
		var ev claudeEvent
		if err := dec.Decode(&ev); err == io.EOF {
			break
		} else if err != nil {
			return trace.Trace{}, fmt.Errorf("claude-code: event %d: %w", n, err)
		}
		if ev.ParentToolUseID != nil {
			continue
		}

		switch ev.Type {
		case "assistant", "user":
			var msg struct {
				Content json.RawMessage `json:"content"`
			}
			var blocks []claudeBlock
			if json.Unmarshal(ev.Message, &msg) != nil || json.Unmarshal(msg.Content, &blocks) != nil {
				continue // plain-string content: a prompt echo, not a step
			}
			for _, b := range blocks {
				switch b.Type {
				case "text":
					if ev.Type != "assistant" {
						continue // text in a user event is injected context (e.g. a loaded skill), not agent output
					}
					t.Steps = append(t.Steps, trace.Step{Kind: trace.StepText, Text: b.Text})
				case "thinking":
					t.Steps = append(t.Steps, trace.Step{Kind: trace.StepThinking, Text: b.Thinking})
				case "tool_use":
					call := &trace.ToolCall{ID: b.ID, Name: b.Name, Input: b.Input}
					if b.Name == "Skill" {
						var in struct {
							Skill string `json:"skill"`
						}
						_ = json.Unmarshal(b.Input, &in)
						call.Skill = in.Skill
					}
					calls[b.ID] = call
					t.Steps = append(t.Steps, trace.Step{Kind: trace.StepToolCall, Tool: call})
				case "tool_result":
					if call := calls[b.ToolUseID]; call != nil {
						call.Output = claudeResultText(b.Content)
						call.IsError = b.IsError
					}
				}
			}
		case "result":
			done = true
			var result string
			_ = json.Unmarshal(ev.Result, &result)
			if ev.IsError || ev.Subtype != "success" {
				return trace.Trace{}, fmt.Errorf("claude-code: run failed (%s): %s", ev.Subtype, result)
			}
			t.Output = result
			// Assistant events snapshot usage when a message starts, so only the
			// result event has the final counts.
			if u := ev.Usage; u != nil {
				t.Usage = &trace.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens}
			}
		}
	}

	if !done {
		return trace.Trace{}, errors.New("claude-code: stream ended without a result event")
	}
	return t, nil
}

// claudeResultText flattens a tool_result content, which is either a string or
// a list of {type, text} blocks.
func claudeResultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	out := ""
	for _, b := range blocks {
		if b.Type == "text" {
			out += b.Text
		}
	}
	return out
}

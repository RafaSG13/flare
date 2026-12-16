package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/RafaSG13/flare/internal/trace"
)

// omp and pi share one event stream (`--mode json`): omp is a fork of pi.
// Parse reads message_end events only; message_update deltas and the
// tool_execution_* events carry the same data again.

type piEvent struct {
	Type    string `json:"type"`
	Message struct {
		Role         string          `json:"role"`
		Content      json.RawMessage `json:"content"`
		StopReason   string          `json:"stopReason"`
		ErrorMessage string          `json:"errorMessage"`
		ToolCallID   string          `json:"toolCallId"`
		Usage        *struct {
			Input      int64 `json:"input"`
			Output     int64 `json:"output"`
			CacheRead  int64 `json:"cacheRead"`
			CacheWrite int64 `json:"cacheWrite"`
		} `json:"usage"`
		IsError bool `json:"isError"`
	} `json:"message"`
}

type piBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func parsePiWire(name string, r io.Reader) (trace.Trace, error) {
	dec := json.NewDecoder(r)
	t := trace.Trace{Schema: trace.SchemaV1, Harness: name}
	calls := map[string]*trace.ToolCall{}
	ended := false
	var last *piEvent // last assistant message

	for n := 1; ; n++ {
		var ev piEvent
		if err := dec.Decode(&ev); err == io.EOF {
			break
		} else if err != nil {
			return trace.Trace{}, fmt.Errorf("%s: event %d: %w", name, n, err)
		}

		switch ev.Type {
		case "agent_end":
			ended = true
		case "message_end":
			var blocks []piBlock
			// User messages may carry plain-string content; only assistant and
			// toolResult messages matter here and both use block lists.
			_ = json.Unmarshal(ev.Message.Content, &blocks)
			switch ev.Message.Role {
			case "assistant":
				last = &ev
				if u := ev.Message.Usage; u != nil {
					if t.Usage == nil {
						t.Usage = &trace.Usage{}
					}
					t.Usage.InputTokens += u.Input
					t.Usage.OutputTokens += u.Output
					t.Usage.CacheReadTokens += u.CacheRead
					t.Usage.CacheWriteTokens += u.CacheWrite
				}
				for _, b := range blocks {
					switch b.Type {
					case "text":
						t.Steps = append(t.Steps, trace.Step{Kind: trace.StepText, Text: b.Text})
					case "thinking":
						t.Steps = append(t.Steps, trace.Step{Kind: trace.StepThinking, Text: b.Thinking})
					case "toolCall":
						call := &trace.ToolCall{ID: b.ID, Name: b.Name, Input: b.Arguments}
						call.Skill = piSkill(call)
						calls[b.ID] = call
						t.Steps = append(t.Steps, trace.Step{Kind: trace.StepToolCall, Tool: call})
					}
				}
			case "toolResult":
				if call := calls[ev.Message.ToolCallID]; call != nil {
					for _, b := range blocks {
						if b.Type == "text" {
							call.Output += b.Text
						}
					}
					call.IsError = ev.Message.IsError
				}
			}
		}
	}

	if !ended {
		return trace.Trace{}, fmt.Errorf("%s: stream ended without agent_end", name)
	}
	if last == nil {
		return trace.Trace{}, fmt.Errorf("%s: no assistant message", name)
	}
	if s := last.Message.StopReason; s == "error" || s == "aborted" {
		return trace.Trace{}, fmt.Errorf("%s: run stopped (%s): %s", name, s, last.Message.ErrorMessage)
	}
	var blocks []piBlock
	_ = json.Unmarshal(last.Message.Content, &blocks)
	for _, b := range blocks {
		if b.Type == "text" {
			t.Output += b.Text
		}
	}
	return t, nil
}

// piSkill returns the skill a call loads, or "". Both harnesses load a skill
// with `read`: omp accepts skill://<name>, and both read <dir>/SKILL.md, whose
// directory name is the skill name.
func piSkill(c *trace.ToolCall) string {
	if c.Name != "read" {
		return ""
	}
	var args struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(c.Input, &args) != nil || args.Path == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(args.Path, "skill://"); ok {
		name, _, _ := strings.Cut(rest, "/")
		return name
	}
	if path.Base(args.Path) == "SKILL.md" {
		return path.Base(path.Dir(args.Path))
	}
	return ""
}

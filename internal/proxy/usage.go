package proxy

import (
	"bufio"
	"encoding/json"
	"strings"

	"github.com/RafaSG13/flare/internal/trace"
)

// anthropicUsage is the usage object of the Anthropic Messages API.
type anthropicUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
}

func (u anthropicUsage) toTrace() *trace.Usage {
	return &trace.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens}
}

// parseAnthropic extracts the model and token usage from an Anthropic Messages
// response, either a server-sent event stream or a single JSON object. The
// stream's last message_delta carries the final counts; message_start is the
// fallback when the stream was cut. Anything else (other providers, errors)
// yields no usage.
func parseAnthropic(body string) (model string, usage *trace.Usage) {
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "{") {
		var msg struct {
			Model string          `json:"model"`
			Usage *anthropicUsage `json:"usage"`
		}
		if json.Unmarshal([]byte(trimmed), &msg) == nil && msg.Usage != nil {
			return msg.Model, msg.Usage.toTrace()
		}
		return "", nil
	}

	var started, delta *anthropicUsage
	sc := bufio.NewScanner(strings.NewReader(body))
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Model string          `json:"model"`
				Usage *anthropicUsage `json:"usage"`
			} `json:"message"`
			Usage *anthropicUsage `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			model, started = ev.Message.Model, ev.Message.Usage
		case "message_delta":
			if ev.Usage != nil {
				delta = ev.Usage
			}
		}
	}
	switch {
	case delta != nil:
		// A delta repeats the counters it knows; keep message_start's for the rest.
		u := *delta
		if started != nil && u.InputTokens == 0 && u.CacheReadInputTokens == 0 && u.CacheCreationInputTokens == 0 {
			u.InputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens = started.InputTokens, started.CacheReadInputTokens, started.CacheCreationInputTokens
		}
		return model, u.toTrace()
	case started != nil:
		return model, started.toTrace()
	}
	return model, nil
}

// requestModel reads the "model" field of a JSON request body.
func requestModel(body string) string {
	var req struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal([]byte(body), &req)
	return req.Model
}

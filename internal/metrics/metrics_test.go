package metrics_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/trace"
)

func call(name, input, output string, isErr bool, skill string) trace.Step {
	return trace.Step{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: name, Input: json.RawMessage(input), Output: output, IsError: isErr, Skill: skill}}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestTools(t *testing.T) {
	tr := trace.Trace{Output: "añadido", Steps: []trace.Step{
		{Kind: trace.StepThinking},
		call("Read", `{"p":1}`, "abc", false, ""),
		call("Bash", `{"c":"x"}`, "boom", true, ""),
		call("Skill", `{"skill":"rex"}`, "", false, "rex"),
		call("Read", `{"p":2}`, "defgh", true, ""),
		call("Skill", `{"skill":"rex"}`, "", false, "rex"),
		{Kind: trace.StepText, Text: "done"},
	}}
	m := metrics.Compute(tr)

	if m.Tools.Calls != 5 || m.Tools.Errors != 2 || !near(m.Tools.ErrorRate, 0.4) || m.Tools.Thinking != 1 {
		t.Errorf("tools %+v, want 5 calls, 2 errors, rate 0.4, 1 thinking step", m.Tools)
	}
	want := []metrics.ToolStat{
		{Name: "Read", Calls: 2, Errors: 1, ErrorRate: 0.5, OutputBytes: 8},
		{Name: "Skill", Calls: 2},
		{Name: "Bash", Calls: 1, Errors: 1, ErrorRate: 1, OutputBytes: 4},
	}
	if !reflect.DeepEqual(m.Tools.ByTool, want) {
		t.Errorf("by tool %+v, want %+v", m.Tools.ByTool, want)
	}
	if !reflect.DeepEqual(m.Tools.Skills, []string{"rex"}) {
		t.Errorf("skills %v, want [rex] once", m.Tools.Skills)
	}
	// The second Skill call repeats the first exactly; the two Reads differ.
	if m.Tools.Redundant != 1 || !reflect.DeepEqual(m.Tools.Path, []string{"Read", "Bash", "Skill", "Read", "Skill"}) {
		t.Errorf("redundant %d path %v, want 1 and the five calls in order", m.Tools.Redundant, m.Tools.Path)
	}
	if m.Size.ToolInput != 7+9+15+7+15 || m.Size.ToolOutput != 3+4+5 || m.Size.AnswerChars != 7 {
		t.Errorf("size %+v, want input 53, output 12, answer 7 runes", m.Size)
	}
}

func TestNoToolsNoData(t *testing.T) {
	m := metrics.Compute(trace.Trace{Output: "x"})
	if m.Tools.Calls != 0 || m.Tools.ErrorRate != 0 || m.Tokens != nil || m.API != nil {
		t.Errorf("got %+v, want zero tools and unknown (nil) tokens and API", m)
	}
}

func TestTokensSource(t *testing.T) {
	reqs := []trace.Request{
		{Usage: &trace.Usage{InputTokens: 1, OutputTokens: 10, CacheReadTokens: 100, CacheWriteTokens: 1000}},
		{Usage: &trace.Usage{InputTokens: 2, OutputTokens: 20}},
		{}, // usage unreadable
	}
	tests := []struct {
		name string
		tr   trace.Trace
		want *metrics.Tokens
	}{
		{"harness wins", trace.Trace{Usage: &trace.Usage{InputTokens: 5, OutputTokens: 6}, Requests: reqs},
			&metrics.Tokens{Input: 5, Output: 6, Total: 11, Source: "harness"}},
		{"proxy sum without harness usage", trace.Trace{Requests: reqs},
			&metrics.Tokens{Input: 3, Output: 30, CacheRead: 100, CacheWrite: 1000, Total: 1133, Source: "proxy"}},
		{"requests without usage", trace.Trace{Requests: []trace.Request{{}}}, nil},
	}
	for _, tt := range tests {
		if got := metrics.Compute(tt.tr).Tokens; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestAPI(t *testing.T) {
	var reqs []trace.Request
	// durations 100..1000 ms, ttfb half of each
	for i := 1; i <= 10; i++ {
		d := float64(i * 100)
		r := trace.Request{Status: 200, DurationMs: d, TTFBMs: d / 2, RequestBytes: 10, ResponseBytes: 20}
		if i == 3 {
			r.Status = 429
		}
		if i == 4 {
			r.Status, r.Error = 0, "dial tcp: refused"
		}
		if i <= 2 {
			r.Usage = &trace.Usage{OutputTokens: int64(i * 10)}
		}
		reqs = append(reqs, r)
	}
	m := metrics.Compute(trace.Trace{Requests: reqs})
	a := m.API
	if a == nil || a.Requests != 10 || a.Failed != 2 {
		t.Fatalf("api %+v, want 10 requests, 2 failed", a)
	}
	l := a.Latency
	if !near(l.Total, 5500) || !near(l.Mean, 550) || !near(l.P50, 500) || !near(l.P95, 1000) || !near(l.Max, 1000) {
		t.Errorf("latency %+v, want total 5500 mean 550 p50 500 p95 1000 max 1000", l)
	}
	if !near(a.TTFB.Mean, 275) || !near(a.TTFB.P50, 250) || !near(a.TTFB.Max, 500) {
		t.Errorf("ttfb %+v", a.TTFB)
	}
	if a.OutputTokens == nil || a.OutputTokens.Responses != 2 || !near(a.OutputTokens.Mean, 15) || a.OutputTokens.Max != 20 {
		t.Errorf("output tokens %+v, want 2 responses mean 15 max 20", a.OutputTokens)
	}
	if m.Size.RequestBytes != 100 || m.Size.ResponseBytes != 200 {
		t.Errorf("api sizes %d/%d, want 100/200", m.Size.RequestBytes, m.Size.ResponseBytes)
	}
}

func TestSingleRequestPercentiles(t *testing.T) {
	m := metrics.Compute(trace.Trace{Requests: []trace.Request{{Status: 200, DurationMs: 42, TTFBMs: 7}}})
	if l := m.API.Latency; l.P50 != 42 || l.P95 != 42 || l.Max != 42 || l.Mean != 42 {
		t.Errorf("latency %+v, want 42 everywhere", l)
	}
}

func TestContext(t *testing.T) {
	if m := metrics.Compute(trace.Trace{}); m.Context != nil {
		t.Errorf("context %+v without a captured request, want nil", m.Context)
	}
	n := int64(21000)
	tr := trace.Trace{Context: &trace.Context{Tokens: &n, SystemBytes: 10, Tools: 3, ToolBytes: 30, SkillBytes: 40, Skills: []trace.Skill{{Name: "a"}}}}
	c := metrics.Compute(tr).Context
	if c == nil || *c.Tokens != 21000 || c.Tools != 3 || c.SkillBytes != 40 || len(c.Skills) != 1 {
		t.Errorf("context %+v", c)
	}
}

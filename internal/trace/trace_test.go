package trace_test

import (
	"os"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/trace"
)

func TestLoadFixture(t *testing.T) {
	f, err := os.Open("../../testdata/trace/go-version-pass.json")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { f.Close() })

	tr, err := trace.Load(f)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if tr.CaseID != "go-version" || tr.Output != "1.27.4" || len(tr.Steps) != 3 {
		t.Errorf("got %+v, want case go-version, output 1.27.4, 3 steps", tr)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"bad schema", `{"schema":"x","output":""}`, `trace: unsupported schema "x", want "flare.trace/v1"`},
		{"unknown kind", `{"schema":"flare.trace/v1","steps":[{"kind":"zap"}]}`, `trace: steps[0]: unknown kind "zap"`},
		{"tool call without name", `{"schema":"flare.trace/v1","steps":[{"kind":"text"},{"kind":"tool_call","tool":{"name":""}}]}`, "trace: steps[1]: tool_call without tool name"},
		{"tool call without tool", `{"schema":"flare.trace/v1","steps":[{"kind":"tool_call"}]}`, "trace: steps[0]: tool_call without tool name"},
		{"text with tool", `{"schema":"flare.trace/v1","steps":[{"kind":"text","tool":{"name":"x"}}]}`, "trace: steps[0]: text step must not have tool"},
		{"unknown field", `{"schema":"flare.trace/v1","bogus":1}`, "trace: json: unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := trace.Load(strings.NewReader(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want containing %q", err, tt.want)
			}
			if got.Schema != "" || got.Steps != nil {
				t.Errorf("got %+v, want zero Trace on error", got)
			}
		})
	}
}

func TestLoadEmptySteps(t *testing.T) {
	tr, err := trace.Load(strings.NewReader(`{"schema":"flare.trace/v1","output":""}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if n := len(tr.ToolCalls()); n != 0 {
		t.Errorf("got %d tool calls, want 0", n)
	}
}

func TestToolCalls(t *testing.T) {
	tr := trace.Trace{Steps: []trace.Step{
		{Kind: trace.StepThinking, Text: "hm"},
		{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: "A"}},
		{Kind: trace.StepText, Text: "x"},
		{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: "B"}},
	}}
	calls := tr.ToolCalls()
	if len(calls) != 2 || calls[0].Name != "A" || calls[1].Name != "B" {
		t.Errorf("got %+v, want [A B]", calls)
	}
}

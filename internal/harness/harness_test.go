package harness

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/trace"
)

func mustGet(t *testing.T, name string) Harness {
	t.Helper()
	h, err := Get(name)
	if err != nil {
		t.Fatalf("Get(%q): %v", name, err)
	}
	return h
}

func parseFixture(t *testing.T, name, path string) trace.Trace {
	t.Helper()
	f, err := os.Open("../../testdata/raw/" + path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { f.Close() })
	tr, err := mustGet(t, name).Parse(f)
	if err != nil {
		t.Fatalf("Parse(%s): %v", path, err)
	}
	return tr
}

func TestGet(t *testing.T) {
	if got, want := Names(), []string{"claude-code", "omp", "pi"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
	_, err := Get("nope")
	if err == nil || !strings.Contains(err.Error(), `unknown harness "nope" (known: claude-code, omp, pi)`) {
		t.Errorf("Get(nope) error = %v", err)
	}
}

func TestCommand(t *testing.T) {
	tests := []struct {
		name     string
		harness  string
		cfg      Config
		wantPath string
		wantArgs []string
	}{
		{"claude defaults", "claude-code", Config{}, "claude",
			[]string{"-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--", "PROMPT"}},
		{"claude full", "claude-code", Config{Model: "haiku", Effort: "low", AutoApprove: true, ExtraArgs: []string{"--bare"}}, "claude",
			[]string{"-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence",
				"--model", "haiku", "--effort", "low", "--permission-mode", "bypassPermissions", "--bare", "--", "PROMPT"}},
		{"omp defaults", "omp", Config{}, "omp",
			[]string{"-p", "--mode", "json", "--no-session", "--", "PROMPT"}},
		{"omp full", "omp", Config{Model: "haiku", Effort: "high", AutoApprove: true, Bin: "/x/omp"}, "/x/omp",
			[]string{"-p", "--mode", "json", "--no-session", "--model", "haiku", "--thinking", "high", "--auto-approve", "--", "PROMPT"}},
		{"pi full", "pi", Config{Model: "anthropic/claude-haiku-4-5", Effort: "low", AutoApprove: true}, "pi",
			[]string{"-p", "--mode", "json", "--no-session", "--model", "anthropic/claude-haiku-4-5", "--thinking", "low", "PROMPT"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustGet(t, tt.harness).Command(tt.cfg, "PROMPT")
			if got.Path != tt.wantPath || !reflect.DeepEqual(got.Args, tt.wantArgs) {
				t.Errorf("got %s %q, want %s %q", got.Path, got.Args, tt.wantPath, tt.wantArgs)
			}
		})
	}
}

// kinds summarizes a trace as "kind[:tool]" strings.
func kinds(tr trace.Trace) []string {
	var out []string
	for _, s := range tr.Steps {
		k := string(s.Kind)
		if s.Tool != nil {
			k += ":" + s.Tool.Name
		}
		out = append(out, k)
	}
	return out
}

func TestParseFixtures(t *testing.T) {
	tests := []struct {
		name      string
		harness   string
		fixture   string
		wantSteps []string
		wantOut   string
		wantSkill string
		wantTool  string // output of the first tool call, substring
		wantUsage trace.Usage
	}{
		{"claude read", "claude-code", "claude-code/read.jsonl", []string{"tool_call:Read", "tool_call:Read", "text"}, "1.27.4", "", "module x", trace.Usage{InputTokens: 4, OutputTokens: 124, CacheReadTokens: 35379, CacheWriteTokens: 16428}},
		{"claude skill", "claude-code", "claude-code/skill.jsonl", []string{"thinking", "tool_call:Skill", "thinking", "text"}, "Ahoy, matey", "greeter", "", trace.Usage{InputTokens: 4, OutputTokens: 195, CacheReadTokens: 33775, CacheWriteTokens: 14664}},
		{"omp read", "omp", "omp/read.jsonl", []string{"tool_call:read", "text"}, "1.27.4", "", "go 1.27.4", trace.Usage{InputTokens: 6, OutputTokens: 56, CacheReadTokens: 19832, CacheWriteTokens: 19898}},
		{"omp skill", "omp", "omp/skill.jsonl", nil, "Ahoy, matey", "greeter", "", trace.Usage{InputTokens: 6, OutputTokens: 61, CacheReadTokens: 19855, CacheWriteTokens: 20004}},
		{"pi skill", "pi", "pi/skill.jsonl", []string{"thinking", "tool_call:read", "text"}, "Ahoy, matey", "greeter", "Ahoy, matey", trace.Usage{InputTokens: 20, OutputTokens: 25}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := parseFixture(t, tt.harness, tt.fixture)
			if tr.Schema != trace.SchemaV1 || tr.Harness != tt.harness {
				t.Errorf("got schema %q harness %q, want %q %q", tr.Schema, tr.Harness, trace.SchemaV1, tt.harness)
			}
			if tt.wantSteps != nil && !reflect.DeepEqual(kinds(tr), tt.wantSteps) {
				t.Errorf("steps %v, want %v", kinds(tr), tt.wantSteps)
			}
			if tr.Output != tt.wantOut {
				t.Errorf("output %q, want %q", tr.Output, tt.wantOut)
			}
			skill := ""
			for _, c := range tr.ToolCalls() {
				if c.Skill != "" {
					skill = c.Skill
				}
			}
			if skill != tt.wantSkill {
				t.Errorf("skill %q, want %q", skill, tt.wantSkill)
			}
			if tr.Usage == nil || *tr.Usage != tt.wantUsage {
				t.Errorf("usage %+v, want %+v", tr.Usage, tt.wantUsage)
			}
			if tt.wantTool != "" {
				if calls := tr.ToolCalls(); len(calls) == 0 || !strings.Contains(calls[0].Output, tt.wantTool) {
					t.Errorf("first tool output %+v, want containing %q", calls, tt.wantTool)
				}
			}
			// Whatever an adapter produces must satisfy the trace contract.
			if _, err := trace.Load(strings.NewReader(mustJSON(t, tr))); err != nil {
				t.Errorf("parsed trace does not round-trip through trace.Load: %v", err)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		harness string
		in      string
		want    string
	}{
		{"claude no result", "claude-code", `{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}]}}`, "claude-code: stream ended without a result event"},
		{"claude failed run", "claude-code", `{"type":"result","subtype":"error_max_turns","is_error":false,"result":""}`, "claude-code: run failed (error_max_turns)"},
		{"claude api error", "claude-code", `{"type":"result","subtype":"success","is_error":true,"result":"401 unauthorized"}`, "401 unauthorized"},
		{"claude malformed", "claude-code", `{"type":"assistant"}` + "\n{oops", "claude-code: event 2:"},
		{"omp no agent_end", "omp", `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"stop"}}`, "omp: stream ended without agent_end"},
		{"omp no assistant", "omp", `{"type":"agent_end","messages":[]}`, "omp: no assistant message"},
		{"omp error stop", "omp", `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"No API key"}}` + "\n" + `{"type":"agent_end"}`, "omp: run stopped (error): No API key"},
		{"pi aborted", "pi", `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"aborted"}}` + "\n" + `{"type":"agent_end"}`, "pi: run stopped (aborted)"},
		{"empty", "pi", ``, "pi: stream ended without agent_end"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, err := mustGet(t, tt.harness).Parse(strings.NewReader(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want containing %q", err, tt.want)
			}
			if tr.Schema != "" || tr.Steps != nil {
				t.Errorf("got %+v, want zero Trace on error", tr)
			}
		})
	}
}

func TestClaudeSkipsSubagentEvents(t *testing.T) {
	in := `{"type":"assistant","parent_tool_use_id":"toolu_x","message":{"content":[{"type":"tool_use","id":"s1","name":"Bash","input":{}}]}}
{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"tool_use","id":"m1","name":"Task","input":{}}]}}
{"type":"user","parent_tool_use_id":null,"message":{"content":[{"type":"tool_result","tool_use_id":"m1","content":[{"type":"text","text":"done"}],"is_error":true}]}}
{"type":"result","subtype":"success","is_error":false,"result":"ok"}`
	tr, err := mustGet(t, "claude-code").Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	calls := tr.ToolCalls()
	if len(calls) != 1 || calls[0].Name != "Task" || calls[0].Output != "done" || !calls[0].IsError {
		t.Errorf("got %+v, want one Task call with output done and is_error", calls)
	}
}

func TestPiSkill(t *testing.T) {
	tests := []struct {
		name string
		call trace.ToolCall
		want string
	}{
		{"skill uri", trace.ToolCall{Name: "read", Input: []byte(`{"path":"skill://rex"}`)}, "rex"},
		{"skill uri with subpath", trace.ToolCall{Name: "read", Input: []byte(`{"path":"skill://rex/references/a.md"}`)}, "rex"},
		{"SKILL.md path", trace.ToolCall{Name: "read", Input: []byte(`{"path":"/home/u/.pi/agent/skills/rex/SKILL.md"}`)}, "rex"},
		{"plain file", trace.ToolCall{Name: "read", Input: []byte(`{"path":"go.mod"}`)}, ""},
		{"other tool", trace.ToolCall{Name: "bash", Input: []byte(`{"path":"skill://rex"}`)}, ""},
		{"no input", trace.ToolCall{Name: "read"}, ""},
	}
	for _, tt := range tests {
		if got := piSkill(&tt.call); got != tt.want {
			t.Errorf("%s: piSkill = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func mustJSON(t *testing.T, tr trace.Trace) string {
	t.Helper()
	b, err := json.Marshal(tr)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func TestCommandProxy(t *testing.T) {
	const base = "http://127.0.0.1:9999"
	for _, name := range []string{"claude-code", "omp"} {
		c := mustGet(t, name).Command(Config{BaseURL: base}, "P")
		if !reflect.DeepEqual(c.Env, []string{"ANTHROPIC_BASE_URL=" + base}) || c.Files != nil {
			t.Errorf("%s: env %v files %v, want ANTHROPIC_BASE_URL only", name, c.Env, c.Files)
		}
		if c := mustGet(t, name).Command(Config{}, "P"); c.Env != nil {
			t.Errorf("%s without proxy: env %v, want none", name, c.Env)
		}
	}

	c := mustGet(t, "pi").Command(Config{BaseURL: base, Model: "openai/gpt-5"}, "P")
	wantArgs := []string{"-p", "--mode", "json", "--no-session", "--model", "openai/gpt-5", "-e", "$FLARE_HOME/proxy.ts", "P"}
	if !reflect.DeepEqual(c.Args, wantArgs) {
		t.Errorf("pi args %q, want %q", c.Args, wantArgs)
	}
	if !reflect.DeepEqual(c.Env, []string{"FLARE_PROXY_URL=" + base, "FLARE_PROXY_PROVIDER=openai"}) {
		t.Errorf("pi env %v", c.Env)
	}
	if ext := c.Files["proxy.ts"]; !strings.Contains(ext, "registerProvider(process.env.FLARE_PROXY_PROVIDER") {
		t.Errorf("pi extension %q", ext)
	}
	if c := mustGet(t, "pi").Command(Config{BaseURL: base}, "P"); c.Env[1] != "FLARE_PROXY_PROVIDER=anthropic" {
		t.Errorf("pi without model prefix: env %v, want the anthropic provider", c.Env)
	}
	if c := mustGet(t, "pi").Command(Config{}, "P"); c.Env != nil || c.Files != nil {
		t.Errorf("pi without proxy: env %v files %v, want none", c.Env, c.Files)
	}
}

func TestClaudeIgnoresSystemEventsWithStringMessage(t *testing.T) {
	in := `{"type":"system","subtype":"permission_denied","message":"A nested command can't be checked before it runs"}
{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}
{"type":"result","subtype":"success","is_error":false,"result":"done"}`
	tr, err := mustGet(t, "claude-code").Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tr.Output != "done" || len(tr.Steps) != 1 {
		t.Errorf("got %+v, want one text step and output done", tr)
	}
}

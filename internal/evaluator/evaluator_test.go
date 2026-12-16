package evaluator_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/evaluator"
	"github.com/RafaSG13/flare/internal/trace"
)

func call(name, input string) trace.Step {
	return trace.Step{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: name, Input: json.RawMessage(input)}}
}

func withOutput(out string) trace.Trace { return trace.Trace{Output: out} }

func withSteps(steps ...trace.Step) trace.Trace { return trace.Trace{Steps: steps} }

type evalCase struct {
	name   string
	spec   string
	trace  trace.Trace
	passed bool
	detail string // substring of Result.Detail
}

func runCases(t *testing.T, tests []evalCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev, err := evaluator.Parse(json.RawMessage(tt.spec))
			if err != nil {
				t.Fatalf("Parse(%s): %v", tt.spec, err)
			}
			got := ev.Evaluate(tt.trace)
			if got.Passed != tt.passed {
				t.Errorf("passed = %v, want %v (detail %q)", got.Passed, tt.passed, got.Detail)
			}
			if !strings.Contains(got.Detail, tt.detail) {
				t.Errorf("detail %q, want containing %q", got.Detail, tt.detail)
			}
		})
	}
}

func TestOutputEvaluators(t *testing.T) {
	runCases(t, []evalCase{
		{"exact pass trims", `{"type":"exact","value":"42"}`, withOutput("  42\n"), true, `output "42", want "42"`},
		{"exact fail", `{"type":"exact","value":"42"}`, withOutput("43"), false, `output "43", want "42"`},
		{"exact ignore case", `{"type":"exact","value":"Foo","ignore_case":true}`, withOutput("fOO"), true, ""},
		{"exact case sensitive", `{"type":"exact","value":"Foo"}`, withOutput("foo"), false, ""},
		{"exact clips long output", `{"type":"exact","value":"x"}`, withOutput(strings.Repeat("a", 200)), false, strings.Repeat("a", 80) + "…"},
		{"contains pass", `{"type":"contains","value":"1.27"}`, withOutput("go 1.27.4"), true, `output contains "1.27"`},
		{"contains fail", `{"type":"contains","value":"1.27"}`, withOutput("go 1.22"), false, `output does not contain "1.27"`},
		{"contains ignore case", `{"type":"contains","value":"GO","ignore_case":true}`, withOutput("let's go"), true, ""},
		{"not_contains pass", `{"type":"not_contains","value":"sorry"}`, withOutput("done"), true, `output does not contain "sorry"`},
		{"not_contains fail", `{"type":"not_contains","value":"sorry"}`, withOutput("sorry, no"), false, `output contains "sorry"`},
		{"not_contains case sensitive pass", `{"type":"not_contains","value":"sorry"}`, withOutput("Sorry, no"), true, ""},
		{"not_contains ignore case fail", `{"type":"not_contains","value":"sorry","ignore_case":true}`, withOutput("Sorry, no"), false, `output contains "sorry"`},
		{"regex pass", `{"type":"regex","pattern":"^v\\d+$"}`, withOutput("v12"), true, `output matches /^v\d+$/`},
		{"regex fail", `{"type":"regex","pattern":"^v\\d+$"}`, withOutput("12"), false, "does not match"},
		{"regex case-insensitive flag", `{"type":"regex","pattern":"(?i)hello"}`, withOutput("HELLO"), true, ""},
		{"yes_no markdown yes", `{"type":"yes_no","expected":"yes"}`, withOutput("**Sí**, existe."), true, `answer "yes", want "yes"`},
		{"yes_no no", `{"type":"yes_no","expected":"no"}`, withOutput("No."), true, `answer "no"`},
		{"yes_no wrong answer", `{"type":"yes_no","expected":"yes"}`, withOutput("No."), false, `answer "no", want "yes"`},
		{"yes_no unknown fails", `{"type":"yes_no","expected":"yes"}`, withOutput("Maybe"), false, `answer "unknown"`},
		{"yes_no empty is unknown", `{"type":"yes_no","expected":"no"}`, withOutput(""), false, `answer "unknown"`},
		{"yes_no word prefix is not yes", `{"type":"yes_no","expected":"yes"}`, withOutput("yesterday"), false, `answer "unknown"`},
	})
}

func TestToolEvaluators(t *testing.T) {
	two := withSteps(call("Read", `{"file_path":"/a/go.mod"}`), call("Read", `{"file_path":"/a/README.md"}`))
	runCases(t, []evalCase{
		{"tool_called default min pass", `{"type":"tool_called","tool":"Read"}`, two, true, `tool "Read" called 2 times (want >= 1)`},
		{"tool_called default min fail", `{"type":"tool_called","tool":"Bash"}`, two, false, `tool "Bash" called 0 times (want >= 1)`},
		{"tool_called case sensitive", `{"type":"tool_called","tool":"read"}`, two, false, "called 0 times"},
		{"tool_called count == min", `{"type":"tool_called","tool":"Read","min":2,"max":3}`, two, true, "(want 2..3)"},
		{"tool_called count == max", `{"type":"tool_called","tool":"Read","min":1,"max":2}`, two, true, "(want 1..2)"},
		{"tool_called count == max+1", `{"type":"tool_called","tool":"Read","min":0,"max":1}`, two, false, "called 2 times (want 0..1)"},
		{"tool_called count < min", `{"type":"tool_called","tool":"Read","min":3}`, two, false, "(want >= 3)"},
		{"tool_called min 0 no calls", `{"type":"tool_called","tool":"Bash","min":0}`, two, true, ""},
		{"tool_called input_contains match", `{"type":"tool_called","tool":"Read","input_contains":"go.mod"}`, two, true, "called 1 times"},
		{"tool_called input_contains miss", `{"type":"tool_called","tool":"Read","input_contains":"LICENSE"}`, two, false, "called 0 times"},
		{"tool_not_called pass", `{"type":"tool_not_called","tool":"Bash"}`, two, true, `tool "Bash" called 0 times (want 0)`},
		{"tool_not_called fail", `{"type":"tool_not_called","tool":"Read"}`, two, false, "called 2 times (want 0)"},
		{"tool_not_called input filter", `{"type":"tool_not_called","tool":"Read","input_contains":"LICENSE"}`, two, true, ""},
		{"tool_sequence non-contiguous", `{"type":"tool_sequence","tools":["Read","Edit"]}`,
			withSteps(call("Read", ``), call("Grep", ``), call("Edit", ``)), true, "sequence found"},
		{"tool_sequence reversed", `{"type":"tool_sequence","tools":["Edit","Read"]}`,
			withSteps(call("Read", ``), call("Edit", ``)), false, `sequence broken at "Read" (step 2 of 2)`},
		{"tool_sequence first missing", `{"type":"tool_sequence","tools":["Bash","Read"]}`, two, false, `sequence broken at "Bash" (step 1 of 2)`},
		{"skill_used pass", `{"type":"skill_used","skill":"rex"}`,
			withSteps(trace.Step{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: "Skill", Skill: "rex"}}), true, `skill "rex" used`},
		{"skill_used fail", `{"type":"skill_used","skill":"rex"}`, two, false, `skill "rex" not used`},
		{"max_tool_calls at limit", `{"type":"max_tool_calls","max":2}`, two, true, "2 tool calls (max 2)"},
		{"max_tool_calls over", `{"type":"max_tool_calls","max":1}`, two, false, "2 tool calls (max 1)"},
		{"max_tool_calls zero", `{"type":"max_tool_calls","max":0}`, withOutput("x"), true, ""},
		{"no_tool_errors pass", `{"type":"no_tool_errors"}`, two, true, "0 tool errors"},
		{"no_tool_errors fail", `{"type":"no_tool_errors"}`,
			withSteps(call("Read", ``), trace.Step{Kind: trace.StepToolCall, Tool: &trace.ToolCall{Name: "Bash", IsError: true}}), false, "1 tool errors (first: Bash)"},
	})
}

func TestResultName(t *testing.T) {
	tests := []struct {
		spec     string
		wantName string
	}{
		{`{"type":"no_tool_errors"}`, "no_tool_errors"},
		{`{"type":"no_tool_errors","name":"clean"}`, "clean"},
	}
	for _, tt := range tests {
		ev, err := evaluator.Parse(json.RawMessage(tt.spec))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		got := ev.Evaluate(trace.Trace{})
		if got.Name != tt.wantName || got.Type != "no_tool_errors" {
			t.Errorf("got name %q type %q, want name %q type no_tool_errors", got.Name, got.Type, tt.wantName)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		spec string
		want string
	}{
		{"not json", `{`, "evaluator:"},
		{"missing type", `{"value":"x"}`, "evaluator: missing type"},
		{"unknown type", `{"type":"nope"}`, `evaluator: unknown type "nope" (known: contains, exact, max_tool_calls`},
		{"unknown field", `{"type":"contains","value":"x","pattern":"y"}`, `evaluator: contains: json: unknown field "pattern"`},
		{"exact missing value", `{"type":"exact"}`, "evaluator: exact: missing value"},
		{"contains missing value", `{"type":"contains","value":""}`, "evaluator: contains: missing value"},
		{"regex missing pattern", `{"type":"regex"}`, "evaluator: regex: missing pattern"},
		{"regex invalid", `{"type":"regex","pattern":"("}`, "evaluator: regex: invalid pattern:"},
		{"yes_no bad expected", `{"type":"yes_no","expected":"maybe"}`, `evaluator: yes_no: expected must be "yes" or "no", got "maybe"`},
		{"tool_called missing tool", `{"type":"tool_called"}`, "evaluator: tool_called: missing tool"},
		{"tool_called negative min", `{"type":"tool_called","tool":"x","min":-1}`, "min must be >= 0"},
		{"tool_called max < min", `{"type":"tool_called","tool":"x","min":3,"max":2}`, "max must be >= min"},
		{"tool_called max < default min", `{"type":"tool_called","tool":"x","max":0}`, "max must be >= min"},
		{"tool_not_called missing tool", `{"type":"tool_not_called"}`, "missing tool"},
		{"tool_sequence too short", `{"type":"tool_sequence","tools":["a"]}`, "tools needs at least 2 names"},
		{"tool_sequence empty name", `{"type":"tool_sequence","tools":["a",""]}`, "tools[1] is empty"},
		{"skill_used missing", `{"type":"skill_used"}`, "missing skill"},
		{"max_tool_calls missing", `{"type":"max_tool_calls"}`, "missing max"},
		{"max_tool_calls negative", `{"type":"max_tool_calls","max":-1}`, "max must be >= 0"},
		{"no_tool_errors extra field", `{"type":"no_tool_errors","max":1}`, "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev, err := evaluator.Parse(json.RawMessage(tt.spec))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want containing %q", err, tt.want)
			}
			if ev != nil {
				t.Errorf("got evaluator %v, want nil on error", ev)
			}
		})
	}
}

func TestTypes(t *testing.T) {
	got := evaluator.Types()
	if len(got) != 11 {
		t.Fatalf("got %d types, want 11: %v", len(got), got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Errorf("types not sorted: %v", got)
		}
	}
}

func TestScore(t *testing.T) {
	pass := func(w float64) evaluator.Result { return evaluator.Result{Passed: true, Weight: w} }
	fail := func(w float64) evaluator.Result { return evaluator.Result{Passed: false, Weight: w} }
	failReq := evaluator.Result{Passed: false, Weight: 1, Required: true}
	tests := []struct {
		name string
		in   []evaluator.Result
		want float64
	}{
		{"no results", nil, 0},
		{"all pass", []evaluator.Result{pass(1), pass(1)}, 1},
		{"unweighted half", []evaluator.Result{pass(1), fail(1)}, 0.5},
		{"zero weight counts as 1 (old manifests)", []evaluator.Result{pass(0), fail(0)}, 0.5},
		{"weights", []evaluator.Result{pass(3), fail(1)}, 0.75},
		{"required failure zeroes the score", []evaluator.Result{pass(5), failReq}, 0},
		{"required pass keeps the weighted score", []evaluator.Result{{Passed: true, Weight: 1, Required: true}, fail(1)}, 0.5},
	}
	for _, tt := range tests {
		if got := evaluator.Score(tt.in); got != tt.want {
			t.Errorf("%s: Score = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestWeightAndRequiredReachTheResult(t *testing.T) {
	ev, err := evaluator.Parse(json.RawMessage(`{"type":"contains","value":"x","weight":2.5,"required":true}`))
	if err != nil {
		t.Fatal(err)
	}
	r := ev.Evaluate(withOutput("y"))
	if r.Weight != 2.5 || !r.Required || r.Passed {
		t.Errorf("result %+v, want weight 2.5, required, failed", r)
	}
	ev, _ = evaluator.Parse(json.RawMessage(`{"type":"contains","value":"x"}`))
	if r := ev.Evaluate(withOutput("x")); r.Weight != 1 || r.Required {
		t.Errorf("default result %+v, want weight 1, not required", r)
	}
}

func TestWeightMustBePositive(t *testing.T) {
	for _, w := range []string{"0", "-1"} {
		_, err := evaluator.Parse(json.RawMessage(`{"type":"no_tool_errors","weight":` + w + `}`))
		if err == nil || !strings.Contains(err.Error(), "weight must be > 0") {
			t.Errorf("weight %s: err = %v, want weight must be > 0", w, err)
		}
	}
}

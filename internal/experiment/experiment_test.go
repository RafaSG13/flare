package experiment_test

import (
	"os"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/experiment"
	"github.com/RafaSG13/flare/internal/trace"
)

func loadExperiment(t *testing.T, path string) (experiment.Experiment, error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { f.Close() })
	return experiment.Load(f)
}

func loadTrace(t *testing.T, path string) trace.Trace {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { f.Close() })
	tr, err := trace.Load(f)
	if err != nil {
		t.Fatalf("trace.Load(%s): %v", path, err)
	}
	return tr
}

func TestLoadRepoQA(t *testing.T) {
	exp, err := loadExperiment(t, "../../testdata/experiment/repo-qa.json")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if exp.Name != "repo-qa" || len(exp.Cases) != 2 {
		t.Fatalf("got %q with %d cases, want repo-qa with 2", exp.Name, len(exp.Cases))
	}
	for _, c := range exp.Cases {
		if len(c.Evaluators) != 4 {
			t.Errorf("case %s: got %d evaluators, want 4", c.ID, len(c.Evaluators))
		}
	}

	// Experiment-level evaluators run first.
	res := exp.Cases[0].Evaluate(trace.Trace{})
	if res.Results[0].Type != "max_tool_calls" || res.Results[1].Type != "no_tool_errors" {
		t.Errorf("got order %s, %s, want max_tool_calls, no_tool_errors first", res.Results[0].Type, res.Results[1].Type)
	}
}

func TestLoadInvalid(t *testing.T) {
	exp, err := loadExperiment(t, "../../testdata/experiment/invalid.json")
	if err == nil {
		t.Fatal("got nil error, want validation errors")
	}
	if len(exp.Cases) != 0 || exp.Name != "" {
		t.Errorf("got %+v, want zero Experiment on error", exp)
	}
	for _, want := range []string{
		"invalid pattern",
		`unknown type "nope"`,
		`duplicate id "a"`,
		"cases[2] (b): missing prompt",
		`unknown field "pattern"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%v", want, err)
		}
	}
	if n := len(strings.Split(strings.TrimSpace(err.Error()), "\n")); n != 5 {
		t.Errorf("got %d error lines, want 5:\n%v", n, err)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"bad json", `{`, []string{"experiment:"}},
		{"unknown top-level field", `{"schema":"flare.experiment/v1","bogus":1}`, []string{"unknown field"}},
		{"all top-level problems", `{"schema":"v0","name":" ","cases":[]}`, []string{
			`unsupported schema "v0", want "flare.experiment/v1"`, "missing name", "no cases"}},
		{"case problems", `{"schema":"flare.experiment/v1","name":"n","cases":[{"prompt":"p","evaluators":[{"type":"no_tool_errors"}]},{"id":"x","prompt":"p"}]}`, []string{
			"cases[0]: missing id", "cases[1] (x): no evaluators"}},
		{"bad experiment evaluator", `{"schema":"flare.experiment/v1","name":"n","evaluators":[{"type":"zzz"}],"cases":[{"id":"x","prompt":"p","evaluators":[{"type":"no_tool_errors"}]}]}`, []string{
			"experiment: evaluators[0]: evaluator: unknown type"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := experiment.Load(strings.NewReader(tt.in))
			if err == nil {
				t.Fatal("got nil error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error missing %q:\n%v", w, err)
				}
			}
		})
	}
}

func TestSharedEvaluatorsSatisfyCase(t *testing.T) {
	in := `{"schema":"flare.experiment/v1","name":"n","evaluators":[{"type":"no_tool_errors"}],"cases":[{"id":"x","prompt":"p"}]}`
	exp, err := experiment.Load(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if n := len(exp.Cases[0].Evaluators); n != 1 {
		t.Errorf("got %d evaluators, want 1", n)
	}
}

func TestCaseLookup(t *testing.T) {
	exp, err := loadExperiment(t, "../../testdata/experiment/repo-qa.json")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c, ok := exp.Case("go-version"); !ok || c.ID != "go-version" {
		t.Errorf("Case(go-version) = %+v, %v, want found", c, ok)
	}
	if _, ok := exp.Case("x"); ok {
		t.Error("Case(x) found, want not found")
	}
}

func TestEvaluate(t *testing.T) {
	exp, err := loadExperiment(t, "../../testdata/experiment/repo-qa.json")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c, _ := exp.Case("go-version")

	tests := []struct {
		name       string
		trace      string
		wantPassed bool
		failed     []string
	}{
		{"pass", "../../testdata/trace/go-version-pass.json", true, nil},
		{"fail", "../../testdata/trace/go-version-fail.json", false, []string{"no_tool_errors", "contains", "read-go-mod"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := c.Evaluate(loadTrace(t, tt.trace))
			if res.CaseID != "go-version" || len(res.Results) != 4 {
				t.Fatalf("got case %q with %d results, want go-version with 4", res.CaseID, len(res.Results))
			}
			if res.Passed != tt.wantPassed {
				t.Errorf("Passed = %v, want %v", res.Passed, tt.wantPassed)
			}
			var failed []string
			for _, r := range res.Results {
				if !r.Passed {
					failed = append(failed, r.Name)
				}
			}
			if strings.Join(failed, ",") != strings.Join(tt.failed, ",") {
				t.Errorf("failed %v, want %v", failed, tt.failed)
			}
		})
	}
}

func TestWorkdirInheritance(t *testing.T) {
	in := `{"schema":"flare.experiment/v1","name":"n","workdir":"shared","evaluators":[{"type":"no_tool_errors"}],
	"cases":[{"id":"a","prompt":"p"},{"id":"b","prompt":"p","workdir":"own"}]}`
	exp, err := experiment.Load(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for i, want := range []string{"shared", "own"} {
		if got := exp.Cases[i].Workdir; got != want {
			t.Errorf("case %s workdir %q, want %q", exp.Cases[i].ID, got, want)
		}
	}
}

func TestSelect(t *testing.T) {
	exp := mustLoad(t, `{"schema":"flare.experiment/v1","name":"e","evaluators":[{"type":"no_tool_errors"}],"cases":[
		{"id":"a","prompt":"p","tags":["train"]},
		{"id":"b","prompt":"p","tags":["holdout","slow"]},
		{"id":"c","prompt":"p"}]}`)
	tests := []struct {
		name             string
		include, exclude []string
		want             string
	}{
		{"no filter", nil, nil, "a b c"},
		{"include", []string{"train"}, nil, "a"},
		{"include any of", []string{"train", "slow"}, nil, "a b"},
		{"exclude", nil, []string{"slow"}, "a c"},
		{"exclude wins", []string{"holdout"}, []string{"slow"}, ""},
	}
	for _, tt := range tests {
		var ids []string
		for _, c := range exp.Select(tt.include, tt.exclude) {
			ids = append(ids, c.ID)
		}
		if got := strings.Join(ids, " "); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func mustLoad(t *testing.T, src string) experiment.Experiment {
	t.Helper()
	exp, err := experiment.Load(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return exp
}

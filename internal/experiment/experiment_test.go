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

func TestPromptForRotatesThroughVariants(t *testing.T) {
	exp := mustLoad(t, `{"schema":"flare.experiment/v1","name":"e","evaluators":[{"type":"no_tool_errors"}],"cases":[
		{"id":"a","prompt":"p0","variants":["p1","p2"]},{"id":"b","prompt":"q"}]}`)
	a, b := exp.Cases[0], exp.Cases[1]
	want := []struct {
		prompt string
		idx    int
	}{{"p0", 0}, {"p1", 1}, {"p2", 2}, {"p0", 0}}
	for k, w := range want {
		if p, i := a.PromptFor(k + 1); p != w.prompt || i != w.idx {
			t.Errorf("PromptFor(%d) = %q, %d, want %q, %d", k+1, p, i, w.prompt, w.idx)
		}
	}
	if p, i := b.PromptFor(5); p != "q" || i != 0 {
		t.Errorf("case without variants: PromptFor(5) = %q, %d, want q, 0", p, i)
	}
}

func TestVariantErrors(t *testing.T) {
	tests := []struct{ name, variants, want string }{
		{"empty", `["ok", "  "]`, "cases[0] (a): variants[1] is empty"},
		{"repeats the prompt", `["p"]`, "cases[0] (a): variants[0] repeats the prompt or another variant"},
		{"repeats a variant", `["x", " x"]`, "cases[0] (a): variants[1] repeats the prompt or another variant"},
	}
	for _, tt := range tests {
		src := `{"schema":"flare.experiment/v1","name":"e","evaluators":[{"type":"no_tool_errors"}],"cases":[{"id":"a","prompt":"p","variants":` + tt.variants + `}]}`
		if _, err := experiment.Load(strings.NewReader(src)); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestFingerprint(t *testing.T) {
	load := func(shared, caseEv, extra string) string {
		src := `{"schema":"flare.experiment/v1","name":"e","evaluators":[` + shared + `],"cases":[{"id":"a","prompt":"p",` + extra + `"evaluators":[` + caseEv + `]}]}`
		return mustLoad(t, src).Cases[0].Fingerprint
	}
	base := load(`{"type":"no_tool_errors"}`, `{"type":"contains","value":"1"}`, "")
	if len(base) != 16 {
		t.Fatalf("fingerprint %q, want 16 hex characters", base)
	}
	if got := load(`{ "type" : "no_tool_errors" }`, `{"type":"contains","value":"1"}`, `"tags":["x"],"workdir":"w",`); got != base {
		t.Errorf("tags, workdir and whitespace changed the fingerprint: %s, want %s", got, base)
	}
	for name, got := range map[string]string{
		"case evaluator":   load(`{"type":"no_tool_errors"}`, `{"type":"contains","value":"2"}`, ""),
		"shared evaluator": load(`{"type":"max_tool_calls","max":3}`, `{"type":"contains","value":"1"}`, ""),
		"variants":         load(`{"type":"no_tool_errors"}`, `{"type":"contains","value":"1"}`, `"variants":["q"],`),
	} {
		if got == base {
			t.Errorf("changing the %s kept the fingerprint %s", name, base)
		}
	}
}

func TestSplit(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	count := func(m map[string]string) map[string]int {
		n := map[string]int{}
		for _, tag := range m {
			n[tag]++
		}
		return n
	}
	got, err := experiment.Split(ids, 1, 0.25, 0.25)
	if err != nil {
		t.Fatal(err)
	}
	if n := count(got); n[experiment.TagTrain] != 4 || n[experiment.TagValidation] != 2 || n[experiment.TagTest] != 2 || len(got) != 8 {
		t.Errorf("8 ids: %v, want 4 train, 2 validation, 2 test", n)
	}
	again, _ := experiment.Split(ids, 1, 0.25, 0.25)
	for id, tag := range got {
		if again[id] != tag {
			t.Errorf("same seed, case %s: %s then %s", id, tag, again[id])
		}
	}
	if n := count(mustSplit(t, ids[:3], 0.25, 0.25)); n[experiment.TagTrain] != 1 || n[experiment.TagValidation] != 1 || n[experiment.TagTest] != 1 {
		t.Errorf("3 ids: %v, want one of each", n)
	}
	if _, err := experiment.Split(ids[:2], 1, 0.25, 0.25); err == nil || !strings.Contains(err.Error(), "cannot fill") {
		t.Errorf("2 ids: err = %v, want a cannot-fill error", err)
	}
	if _, err := experiment.Split(ids, 1, 0.5, 0.5); err == nil {
		t.Error("fractions summing to 1: no error")
	}
}

func mustSplit(t *testing.T, ids []string, v, te float64) map[string]string {
	t.Helper()
	m, err := experiment.Split(ids, 1, v, te)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

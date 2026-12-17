package report_test

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/evaluator"
	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/report"
	"github.com/RafaSG13/flare/internal/runlog"
	"github.com/RafaSG13/flare/internal/stats"
	"github.com/RafaSG13/flare/internal/trace"
)

// sample builds one finished sample of a case with the given total tokens.
func sample(id string, n int, status string, tokens int64, opts ...func(*report.Sample)) report.Sample {
	s := report.Sample{
		Case: runlog.Case{ID: id, Sample: n, Status: status},
		Metrics: &metrics.Metrics{
			DurationMs: 3000,
			Tokens:     &metrics.Tokens{Total: tokens, Output: tokens / 10, Source: "harness"},
		},
	}
	for _, o := range opts {
		o(&s)
	}
	return s
}

func errored(id string, n int, msg string) report.Sample {
	return report.Sample{Case: runlog.Case{ID: id, Sample: n, Status: runlog.StatusError, Error: msg}}
}

func withCalls(stats ...metrics.ToolStat) func(*report.Sample) {
	return func(s *report.Sample) {
		for _, st := range stats {
			s.Metrics.Tools.Calls += st.Calls
			s.Metrics.Tools.Errors += st.Errors
		}
		s.Metrics.Tools.ByTool = stats
	}
}

func withFail(name, detail string) func(*report.Sample) {
	return func(s *report.Sample) {
		s.Case.Results = append(s.Case.Results, evaluator.Result{Name: name, Type: name, Passed: false, Detail: detail})
	}
}

func withAPI(totalMs, p95 float64) func(*report.Sample) {
	return func(s *report.Sample) {
		s.Metrics.API = &metrics.API{Requests: 2, Latency: metrics.Latency{Total: totalMs, P95: p95}}
	}
}

func config(label, exp string, samples ...report.Sample) report.Config {
	n := 0
	for _, s := range samples {
		n = max(n, s.Case.Sample)
	}
	return report.Config{Manifest: runlog.Manifest{Schema: runlog.SchemaV1, Experiment: exp, Label: label, Harness: "omp", Samples: n}, Samples: samples}
}

func findKind(r report.Report, kind, cfg, caseID string) *report.Finding {
	for i, f := range r.Findings {
		if f.Kind == kind && f.Config == cfg && f.Case == caseID {
			return &r.Findings[i]
		}
	}
	return nil
}

func TestRankingAndComparison(t *testing.T) {
	pass, fail := runlog.StatusPass, runlog.StatusFail
	a := config("cheap", "e", sample("c1", 1, pass, 1000), sample("c2", 1, fail, 1000))
	b := config("full", "e", sample("c1", 1, pass, 3000), sample("c2", 1, pass, 3000))
	c := config("full-slow", "e", sample("c1", 1, pass, 4500), sample("c2", 1, pass, 4500))

	r, err := report.Build([]report.Config{a, b, c})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var order []string
	for _, s := range r.Configs {
		order = append(order, fmt.Sprintf("%d:%s", s.Rank, s.Label))
	}
	if got := strings.Join(order, " "); got != "1:full 2:full-slow 3:cheap" {
		t.Errorf("ranking %s, want 1:full 2:full-slow 3:cheap (pass rate first, then tokens)", got)
	}
	if s := r.Configs[2]; s.Passed != 1 || s.Failed != 1 || s.PassRate != 0.5 || *s.Tokens != 1000 {
		t.Errorf("cheap summary %+v", s)
	}
	if f := findKind(r, "cost-gap", "full-slow", ""); f == nil || f.Severity != report.Medium || !strings.Contains(f.Message, "50% more tokens than \"full\"") {
		t.Errorf("cost-gap finding %+v, want medium: 50%% more tokens than full", f)
	}
	if f := findKind(r, "quality-tradeoff", "cheap", ""); f == nil || !strings.Contains(f.Message, "67% fewer tokens") || !strings.Contains(f.Message, "scores 0.50 instead of 1.00 (1 of 2 samples passed against 2 of 2)") {
		t.Errorf("quality-tradeoff finding %+v", f)
	}
	if got := r.Matrix[1].Cells; got[2].Passed != 0 || got[2].Samples != 1 || got[0].Passed != 1 {
		t.Errorf("matrix row c2 cells %+v, want cheap failing c2", got)
	}
}

func TestErrorsCountAgainstPassRate(t *testing.T) {
	a := config("flaky-infra", "e", sample("c1", 1, runlog.StatusPass, 100), errored("c1", 2, "timeout after 10m"))
	b := config("solid", "e", sample("c1", 1, runlog.StatusPass, 900), sample("c1", 2, runlog.StatusPass, 900))
	r, err := report.Build([]report.Config{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if r.Configs[0].Label != "solid" || r.Configs[1].PassRate != 0.5 || r.Configs[1].Errors != 1 {
		t.Errorf("configs %+v, want solid first and the errored run counted as not passed", r.Configs)
	}
	if f := findKind(r, "run-errors", "flaky-infra", ""); f == nil || f.Severity != report.High || !strings.Contains(f.Message, "1 of 2 samples did not finish (first error: timeout after 10m)") {
		t.Errorf("run-errors finding %+v", f)
	}
	if got := r.Matrix[0].Cells[1]; got.Errors != 1 || got.Passed != 1 {
		t.Errorf("cell %+v", got)
	}
}

func TestBuildErrorsAndWarnings(t *testing.T) {
	pass := runlog.StatusPass
	if _, err := report.Build(nil); err == nil || !strings.Contains(err.Error(), "no runs") {
		t.Errorf("empty: %v", err)
	}
	if _, err := report.Build([]report.Config{config("a", "e1", sample("c", 1, pass, 1)), config("b", "e2", sample("c", 1, pass, 1))}); err == nil ||
		!strings.Contains(err.Error(), `different experiments: "e1" and "e2"`) {
		t.Errorf("mixed experiments: %v", err)
	}
	if _, err := report.Build([]report.Config{config("a", "e", sample("x", 1, pass, 1)), config("b", "e", sample("y", 1, pass, 1))}); err == nil ||
		!strings.Contains(err.Error(), "no case in common") {
		t.Errorf("disjoint cases: %v", err)
	}

	r, err := report.Build([]report.Config{
		config("same", "e", sample("c1", 1, pass, 1), sample("only-here", 1, pass, 1)),
		config("same", "e", sample("c1", 1, pass, 1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Cases) != 1 || r.Cases[0] != "c1" {
		t.Errorf("cases %v, want only c1", r.Cases)
	}
	joined := strings.Join(r.Warnings, "\n")
	if !strings.Contains(joined, `case "only-here" is not in every run`) || !strings.Contains(joined, `shown as "same #2"`) {
		t.Errorf("warnings %q", joined)
	}
	if r.Configs[0].Label == r.Configs[1].Label {
		t.Errorf("labels not disambiguated: %q", r.Configs[0].Label)
	}
}

func TestFindings(t *testing.T) {
	pass, fail := runlog.StatusPass, runlog.StatusFail
	tools := func(name string, calls, errs, outBytes int) metrics.ToolStat {
		return metrics.ToolStat{Name: name, Calls: calls, Errors: errs, OutputBytes: outBytes}
	}
	cfg := config("cfg", "e",
		// c1: flaky, one failing evaluator in the failing sample.
		sample("c1", 1, pass, 1000, withCalls(tools("Read", 2, 0, 100))),
		sample("c1", 2, fail, 1000, withCalls(tools("Read", 2, 0, 100)), withFail("contains", `output does not contain "1.27.4"`)),
		// c2: tool failing at the threshold (2 of 8 = 25%) and a single Bash failure elsewhere.
		sample("c2", 1, pass, 1000, withCalls(tools("Bash", 8, 2, 0), tools("Grep", 1, 1, 0))),
		// c3: 40 KB of Read output, many tool calls, and heavy on tokens.
		sample("c3", 1, pass, 9000, withCalls(tools("Read", 13, 0, 80<<10)), withAPI(500, 300)),
	)
	r, err := report.Build([]report.Config{cfg})
	if err != nil {
		t.Fatal(err)
	}

	if f := findKind(r, "evaluator-failed", "cfg", "c1"); f == nil || f.Severity != report.High || !strings.Contains(f.Message, `"contains" failed in 1 of 2 samples: output does not contain "1.27.4"`) {
		t.Errorf("evaluator-failed %+v", f)
	}
	if f := findKind(r, "flaky", "cfg", "c1"); f == nil || !strings.Contains(f.Message, "passes in 1 of 2 finished samples") {
		t.Errorf("flaky %+v", f)
	}
	var toolMsgs []string
	for _, f := range r.Findings {
		if f.Kind == "tool-failures" {
			toolMsgs = append(toolMsgs, f.Message)
		}
	}
	if len(toolMsgs) != 1 || !strings.Contains(toolMsgs[0], `"Bash" failed 2 of 8 calls (25%)`) {
		t.Errorf("tool-failures %q, want only Bash (Grep has a single failure)", toolMsgs)
	}
	if f := findKind(r, "heavy-tool-output", "cfg", ""); f == nil || !strings.Contains(f.Message, `"Read" returned 20 KB per sample (17 calls in 4 samples)`) {
		t.Errorf("heavy-tool-output %+v (80 KB over 4 samples)", f)
	}
	if f := findKind(r, "heavy-case", "cfg", "c3"); f == nil || !strings.Contains(f.Message, "uses 9000 tokens per sample, 9.0× the median case (1000)") {
		t.Errorf("heavy-case %+v", f)
	}
	if f := findKind(r, "many-tool-calls", "cfg", "c3"); f == nil || !strings.Contains(f.Message, "13.0 tool calls") {
		t.Errorf("many-tool-calls %+v", f)
	}
	if f := findKind(r, "api-share", "cfg", ""); f == nil || !strings.Contains(f.Message, "17%") {
		t.Errorf("api-share %+v, want 500ms of 3000ms = 17%%", f)
	}
	// High severity findings come first.
	if r.Findings[0].Severity != report.High {
		t.Errorf("first finding %+v, want a high one first", r.Findings[0])
	}
}

func TestNoFindingsWhenHealthy(t *testing.T) {
	r, err := report.Build([]report.Config{config("a", "e", sample("c", 1, runlog.StatusPass, 100, withCalls(metrics.ToolStat{Name: "Read", Calls: 1})))})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Errorf("findings %+v, want none", r.Findings)
	}
	var buf bytes.Buffer
	if err := r.WriteText(&buf); err != nil || !strings.Contains(buf.String(), "nothing stands out") {
		t.Errorf("text %q (err %v)", buf.String(), err)
	}
}

func TestRender(t *testing.T) {
	pass, fail := runlog.StatusPass, runlog.StatusFail
	r, err := report.Build([]report.Config{
		config("omp haiku/low", "smoke", sample("go-version", 1, pass, 39900, withAPI(1000, 700)), sample("go-version", 2, fail, 39900, withFail("contains", "nope"))),
		config("claude-code haiku/low", "smoke", sample("go-version", 1, pass, 52000), errored("go-version", 2, "boom")),
	})
	if err != nil {
		t.Fatal(err)
	}

	var text bytes.Buffer
	if err := r.WriteText(&text); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Experiment smoke: 2 configurations, 1 case",
		"  1  omp haiku/low",
		"1/2", // passed column
		"39.9k",
		"[high] claude-code haiku/low: 1 of 2 samples did not finish (first error: boom)",
	} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text missing %q:\n%s", want, text.String())
		}
	}

	if !regexp.MustCompile(`(?m)^  go-version +0\.50 \(1/2\) +0\.50 \(1/2\) 1E$`).MatchString(text.String()) {
		t.Errorf("text has no case row 'go-version 0.50 (1/2) 0.50 (1/2) 1E':\n%s", text.String())
	}
	if strings.Contains(text.String(), "0% more time") {
		t.Errorf("text mentions a negligible time gap:\n%s", text.String())
	}

	var md bytes.Buffer
	if err := r.WriteMarkdown(&md); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Flare report: smoke", "| 1 | omp haiku/low | 0.50 | - | 1/2 |", "| go-version | 0.50 (1/2) | 0.50 (1/2) 1E |", "- **high** claude-code haiku/low:"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("markdown missing %q:\n%s", want, md.String())
		}
	}
}

func TestNoCostGapFindingForNearlyEqualConfigs(t *testing.T) {
	pass := runlog.StatusPass
	r, err := report.Build([]report.Config{
		config("a", "e", sample("c", 1, pass, 10000)),
		config("b", "e", sample("c", 1, pass, 10200)), // 2% more
	})
	if err != nil {
		t.Fatal(err)
	}
	if f := findKind(r, "cost-gap", "b", ""); f != nil {
		t.Errorf("cost-gap %+v for a 2%% difference, want none", f)
	}
}

// withResults sets the evaluator results of a sample.
func withResults(rs ...evaluator.Result) func(*report.Sample) {
	return func(s *report.Sample) { s.Case.Results = rs }
}

func TestRankingUsesPartialCredit(t *testing.T) {
	ok := evaluator.Result{Name: "a", Passed: true}
	bad := evaluator.Result{Name: "b", Passed: false}
	// "close" fails every sample but gets 1 of 2 evaluators right each time;
	// "far" fails every sample on a required evaluator, so its score is 0.
	closeCfg := config("close", "e",
		sample("c1", 1, runlog.StatusFail, 1000, withResults(ok, bad)),
		sample("c1", 2, runlog.StatusFail, 1000, withResults(ok, bad)))
	req := evaluator.Result{Name: "r", Passed: false, Required: true}
	farCfg := config("far", "e",
		sample("c1", 1, runlog.StatusFail, 500, withResults(ok, req)),
		sample("c1", 2, runlog.StatusFail, 500, withResults(ok, req)))
	r, err := report.Build([]report.Config{farCfg, closeCfg})
	if err != nil {
		t.Fatal(err)
	}
	if r.Configs[0].Label != "close" || r.Configs[0].Score != 0.5 || r.Configs[1].Score != 0 {
		t.Errorf("ranking %+v, want close (0.5) before far (0) despite far using fewer tokens", r.Configs)
	}
	if r.Configs[0].PassRate != 0 {
		t.Errorf("pass rate %v, want 0: partial credit must not turn a failure into a pass", r.Configs[0].PassRate)
	}
}

// scored builds samples whose evaluators give the listed scores for one case.
func scored(label, caseID string, scores ...float64) report.Config {
	var ss []report.Sample
	for i, sc := range scores {
		res := []evaluator.Result{{Name: "a", Passed: sc >= 1, Weight: 1}}
		if sc > 0 && sc < 1 { // one passing and one failing evaluator weighted to hit sc
			res = []evaluator.Result{{Name: "a", Passed: true, Weight: sc}, {Name: "b", Passed: false, Weight: 1 - sc}}
		}
		status := runlog.StatusPass
		if sc < 1 {
			status = runlog.StatusFail
		}
		ss = append(ss, sample(caseID, i+1, status, 1000, withResults(res...)))
	}
	return config(label, "e", ss...)
}

func TestComparisonSeparatesRealGapFromNoise(t *testing.T) {
	good := scored("good", "c1", 1, 1, 1, 1)
	bad := scored("bad", "c1", 0, 0, 0, 0)
	r, err := report.Build([]report.Config{good, bad})
	if err != nil {
		t.Fatal(err)
	}
	if c := r.Comparisons[0]; c.Leader != "good" || c.Verdict != "better" || c.MoreSamples != 0 || *c.Diff != 1 {
		t.Errorf("clear gap: %+v, want good better by 1 with nothing to add", c)
	}
	if findKind(r, "noise", "bad", "") != nil {
		t.Error("noise finding for a resolved comparison")
	}

	a := scored("a", "c1", 1, 0, 1, 0)
	b := scored("b", "c1", 1, 0, 0, 0)
	r, err = report.Build([]report.Config{a, b})
	if err != nil {
		t.Fatal(err)
	}
	c := r.Comparisons[0]
	if c.Verdict != "inconclusive" || c.MoreSamples < 1 {
		t.Errorf("noisy gap: %+v, want inconclusive with more samples requested", c)
	}
	if f := findKind(r, "noise", "b", ""); f == nil || f.Severity != report.Medium || !strings.Contains(f.Message, "cannot be told from noise") {
		t.Errorf("noise finding %+v, want a medium finding", f)
	}
}

func TestComparisonNeedsThreeSamplesPerCase(t *testing.T) {
	r, err := report.Build([]report.Config{scored("a", "c1", 1, 1), scored("b", "c1", 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	c := r.Comparisons[0]
	if c.Diff != nil || c.Verdict != "inconclusive" || c.MoreSamples != 1 || c.PerCase != 2 {
		t.Errorf("two samples per case: %+v, want no interval and 1 more sample requested", c)
	}
	if r.Configs[0].ScoreLo != nil {
		t.Error("score interval with two samples per case")
	}
	if f := findKind(r, "noise", "b", ""); f == nil || !strings.Contains(f.Message, "too few") {
		t.Errorf("noise finding %+v, want one about too few samples", f)
	}
}

// withSkills sets the skills a sample loaded and its tool path.
func withSkills(loaded []string, path ...string) func(*report.Sample) {
	return func(s *report.Sample) {
		s.Metrics.Tools.Skills = loaded
		s.Metrics.Tools.Path = path
		s.Metrics.Tools.Calls = len(path)
	}
}

func withContext(tokens int64, skills ...trace.Skill) func(*report.Sample) {
	return func(s *report.Sample) {
		s.Metrics.Context = &metrics.Context{Tokens: &tokens, Skills: skills, SkillBytes: 100 * len(skills)}
	}
}

func withRedundant(n int) func(*report.Sample) {
	return func(s *report.Sample) { s.Metrics.Tools.Redundant = n }
}

var (
	greeter  = trace.Skill{Name: "greeter", Description: "Use when the user asks for a pirate greeting or a pirate welcome message."}
	welcomer = trace.Skill{Name: "welcomer", Description: "Use when the user asks for a greeting or a welcome message."}
	pdf      = trace.Skill{Name: "pdf", Description: "Extract text and tables from PDF files."}
)

func TestSkillAndHesitationFindings(t *testing.T) {
	ctx := withContext(20000, greeter, welcomer, pdf, greeter)
	crowded := config("crowded", "e",
		sample("greet", 1, runlog.StatusPass, 1000, ctx, withSkills([]string{"greeter"}, "Skill")),
		sample("greet", 2, runlog.StatusFail, 1000, ctx, withSkills([]string{"welcomer"}, "Skill")),
		sample("greet", 3, runlog.StatusFail, 1000, ctx, withSkills([]string{"greeter", "welcomer"}, "Skill", "Skill")),
		sample("read", 1, runlog.StatusPass, 1000, ctx, withRedundant(2), withSkills(nil, "Read", "Read", "Grep")),
		sample("read", 2, runlog.StatusPass, 1000, ctx, withRedundant(1), withSkills(nil, "Grep", "Read")),
		sample("read", 3, runlog.StatusPass, 1000, ctx, withRedundant(0), withSkills(nil, "Bash", "Read")))
	lean := config("lean", "e",
		sample("greet", 1, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills([]string{"greeter"}, "Skill")),
		sample("greet", 2, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills([]string{"greeter"}, "Skill")),
		sample("greet", 3, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills([]string{"greeter"}, "Skill")),
		sample("read", 1, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills(nil, "Read")),
		sample("read", 2, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills(nil, "Read")),
		sample("read", 3, runlog.StatusPass, 1000, withContext(8000, greeter), withSkills(nil, "Read")))
	r, err := report.Build([]report.Config{crowded, lean})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		kind, config, caseID, severity, text string
	}{
		{"skill-duplicate", "crowded", "", report.Medium, `skill "greeter" is advertised 2 times`},
		{"skill-overlap", "crowded", "", report.Medium, "1 pair of advertised skills has overlapping descriptions, so the model has to guess between them: greeter (loaded) / welcomer (loaded) (0.75, shared: greet, message, welcome; only greeter says: pirate; only welcomer says: nothing)"},
		{"skill-mix", "crowded", "greet", report.Medium, "loads more than one skill in 1 of 3 samples (greeter + welcomer)"},
		{"skill-choice", "crowded", "greet", report.Medium, "({greeter} in 1, {welcomer} in 1, {greeter, welcomer} in 1)"},
		{"redundant-calls", "crowded", "read", report.Low, "repeats an identical tool call 1.0 times per sample"},
		{"divergent-paths", "crowded", "read", report.Low, "different sequence of tools in each of its 3 samples"},
		{"context-gap", "crowded", "", report.Medium, `2.5× the context of "lean" (20.0k vs 8000 tokens before the task)`},
	}
	for _, tt := range tests {
		f := findKind(r, tt.kind, tt.config, tt.caseID)
		if f == nil || f.Severity != tt.severity || !strings.Contains(f.Message, tt.text) {
			t.Errorf("%s: finding %+v, want %s containing %q", tt.kind, f, tt.severity, tt.text)
		}
	}
	for _, f := range r.Findings {
		if f.Config == "lean" {
			t.Errorf("lean configuration has a finding: %+v", f)
		}
	}
	if c := r.Configs; c[0].ContextTokens == nil || *c[1].ContextTokens != 20000 || c[1].Redundant != 0.5 {
		t.Errorf("summaries %+v %+v, want context tokens and 0.5 redundant calls per sample for crowded", c[0], c[1])
	}
}

// tokened builds samples of case id with the given scores and tokens.
func tokened(label, id string, scores []float64, tokens []int64) report.Config {
	c := scored(label, id, scores...)
	for i := range c.Samples {
		c.Samples[i].Metrics.Tokens.Total = tokens[i]
	}
	return c
}

func TestDiffDecisions(t *testing.T) {
	ones, zeros := []float64{1, 1, 1, 1}, []float64{0, 0, 0, 0}
	t1000, t500, t1010 := []int64{1000, 1000, 1000, 1000}, []int64{500, 500, 500, 500}, []int64{1010, 990, 1000, 1010}
	tests := []struct {
		name       string
		base, cand report.Config
		decision   string
		reason     string
	}{
		{"higher score", tokened("b", "c", zeros, t1000), tokened("c", "c", ones, t1000), report.Adopt, "score is higher"},
		{"lower score", tokened("b", "c", ones, t1000), tokened("c", "c", zeros, t500), report.Reject, "score is lower"},
		{"same score, fewer tokens", tokened("b", "c", ones, t1000), tokened("c", "c", ones, t500), report.Adopt, "fewer tokens"},
		{"same score, more tokens", tokened("b", "c", ones, t500), tokened("c", "c", ones, t1000), report.Reject, "more tokens"},
		{"no difference", tokened("b", "c", ones, t1000), tokened("c", "c", ones, t1010), report.Reject, "no measurable difference"},
		{"noisy score", tokened("b", "c", []float64{1, 0, 1, 0}, t1000), tokened("c", "c", []float64{1, 1, 0, 1}, t1000), report.Inconclusive, "cannot be told from noise"},
		{"one sample", tokened("b", "c", []float64{1}, t1000), tokened("c", "c", []float64{0}, t1000), report.Inconclusive, "fewer than 3 samples"},
	}
	for _, tt := range tests {
		d, err := report.Diff(tt.base, tt.cand, report.DiffOptions{Margin: 0.03})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if d.Decision != tt.decision || !strings.Contains(d.Reason, tt.reason) {
			t.Errorf("%s: %s (%s), want %s (%s)", tt.name, d.Decision, d.Reason, tt.decision, tt.reason)
		}
		if d.Decision == report.Inconclusive && d.MoreSamples < 1 {
			t.Errorf("%s: inconclusive without asking for more samples", tt.name)
		}
	}
}

func TestDiffEvidence(t *testing.T) {
	ok := evaluator.Result{Name: "answer", Passed: true}
	bad := evaluator.Result{Name: "answer", Passed: false, Required: true}
	skillBad := evaluator.Result{Name: "skill_used", Passed: false}
	base := config("base", "e",
		sample("a", 1, runlog.StatusPass, 1000, withResults(ok)),
		sample("a", 2, runlog.StatusPass, 1000, withResults(ok)),
		sample("b", 1, runlog.StatusFail, 1000, withResults(bad)),
		sample("b", 2, runlog.StatusPass, 1000, withResults(ok)))
	cand := config("cand", "e",
		sample("a", 1, runlog.StatusFail, 1000, withResults(ok, skillBad)),
		sample("a", 2, runlog.StatusFail, 1000, withResults(ok, skillBad)),
		sample("b", 1, runlog.StatusPass, 1000, withResults(ok)),
		sample("b", 2, runlog.StatusPass, 1000, withResults(ok)))
	d, err := report.Diff(base, cand, report.DiffOptions{Margin: 0.03})
	if err != nil {
		t.Fatal(err)
	}
	byCase := map[string]report.CaseDelta{}
	for _, cd := range d.ByCase {
		byCase[cd.Case] = cd
	}
	if a := byCase["a"]; a.Diff != -0.5 || strings.Join(a.Broken, "") != "skill_used failed 0/2 -> 2/2" {
		t.Errorf("case a %+v, want -0.5 with skill_used broken", a)
	}
	if b := byCase["b"]; b.Diff != 0.5 || strings.Join(b.Fixed, "") != "answer failed 1/2 -> 0/2" {
		t.Errorf("case b %+v, want +0.5 with answer fixed", b)
	}
	if len(d.NewFindings) == 0 || !strings.Contains(d.NewFindings[0].Message, `evaluator "skill_used" failed`) {
		t.Errorf("new findings %+v, want the skill_used failure", d.NewFindings)
	}
	if len(d.GoneFindings) == 0 {
		t.Errorf("gone findings empty, want the answer failure and flakiness of case b")
	}
	var text bytes.Buffer
	if err := d.WriteText(&text); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`candidate "cand" against baseline "base", 2 cases`, "decision: INCONCLUSIVE", "worse: skill_used failed 0/2 -> 2/2", "Findings only in the candidate"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text missing %q:\n%s", want, text.String())
		}
	}
	if _, err := report.Diff(base, config("x", "other", sample("a", 1, runlog.StatusPass, 1)), report.DiffOptions{Margin: 0.03}); err == nil {
		t.Error("Diff across experiments: no error")
	}
}

// Cases that run in different workdirs advertise different skills; each is
// analyzed on its own, so the same skill in two cases is not a duplicate.
func TestAdvertisedSkillsPerCase(t *testing.T) {
	r, err := report.Build([]report.Config{config("c", "e",
		sample("plain", 1, runlog.StatusPass, 1000, withContext(8000, greeter, pdf)),
		sample("crowded", 1, runlog.StatusPass, 1000, withContext(8000, greeter, welcomer)))})
	if err != nil {
		t.Fatal(err)
	}
	if f := findKind(r, "skill-duplicate", "c", ""); f != nil {
		t.Errorf("duplicate across cases: %+v", f)
	}
	f := findKind(r, "skill-overlap", "c", "")
	if f == nil || f.Severity != report.Low || !strings.Contains(f.Message, "greeter / welcomer") || !strings.HasSuffix(f.Message, "[in case crowded]") {
		t.Errorf("overlap %+v, want a low finding for greeter / welcomer scoped to case crowded", f)
	}
}

// multiCase joins the single-case configs of scores (in order) into one.
func multiCase(label string, order []string, scores map[string][]float64) report.Config {
	c := scored(label, order[0], scores[order[0]]...)
	for _, id := range order[1:] {
		c.Samples = append(c.Samples, scored(label, id, scores[id]...).Samples...)
	}
	return c
}

func TestDiffRejectsARegressedCase(t *testing.T) {
	order := []string{"a", "b", "c", "d", "e", "f"}
	base, cand := map[string][]float64{"a": {1, 1, 1}}, map[string][]float64{"a": {0, 0, 0}}
	for _, id := range order[1:] {
		base[id], cand[id] = []float64{0, 0, 0}, []float64{1, 1, 1}
	}
	b, c := multiCase("base", order, base), multiCase("cand", order, cand)
	// Judged on these cases only, the mean rises by 0.67 ...
	opt := report.DiffOptions{Margin: 0.03, Interval: stats.Interval{FixedCases: true}}
	d, err := report.Diff(b, c, opt)
	if err != nil {
		t.Fatal(err)
	}
	if d.Score.Verdict != stats.Better {
		t.Fatalf("score verdict %s, want better", d.Score.Verdict)
	}
	// ... but case a fell from 1 to 0 in every sample.
	if d.Decision != report.Reject || !strings.Contains(d.Reason, "a regressed") || len(d.Regressed) != 1 {
		t.Errorf("%s (%s) regressed %v, want a reject naming case a", d.Decision, d.Reason, d.Regressed)
	}
	// With the cases drawn too, the difference is a matter of which cases
	// are in the experiment, and more samples will not settle it.
	d, err = report.Diff(b, c, report.DiffOptions{Margin: 0.03})
	if err != nil {
		t.Fatal(err)
	}
	if d.Decision == report.Adopt {
		t.Errorf("adopted %v: one regressed case out of six must not pass", d)
	}
}

func TestDiffDependsOnWhichCasesAreDrawn(t *testing.T) {
	order := []string{"a", "b", "c", "d", "e", "f"}
	base, cand := map[string][]float64{"a": {0, 0, 0}}, map[string][]float64{"a": {1, 1, 1}}
	for _, id := range order[1:] {
		base[id], cand[id] = []float64{1, 1, 1}, []float64{1, 1, 1}
	}
	b, c := multiCase("base", order, base), multiCase("cand", order, cand)
	d, err := report.Diff(b, c, report.DiffOptions{Margin: 0.03})
	if err != nil {
		t.Fatal(err)
	}
	if d.Decision != report.Inconclusive || d.MoreSamples != 0 || !strings.Contains(d.Reason, "depends on which cases are drawn") {
		t.Errorf("%s (%s) more %d, want inconclusive explaining that more samples will not help", d.Decision, d.Reason, d.MoreSamples)
	}
	d, err = report.Diff(b, c, report.DiffOptions{Margin: 0.03, Interval: stats.Interval{FixedCases: true}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Decision != report.Adopt {
		t.Errorf("fixed cases: %s (%s), want adopt", d.Decision, d.Reason)
	}
}

func TestDiffGuardIgnoresTokens(t *testing.T) {
	ones := []float64{1, 1, 1, 1}
	base, cand := tokened("b", "c", ones, []int64{500, 500, 500, 500}), tokened("c", "c", ones, []int64{1000, 1000, 1000, 1000})
	d, err := report.Diff(base, cand, report.DiffOptions{Margin: 0.03})
	if err != nil || d.Decision != report.Reject {
		t.Fatalf("without guard: %s (%v), want reject for the extra tokens", d.Decision, err)
	}
	d, err = report.Diff(base, cand, report.DiffOptions{Margin: 0.03, Guard: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Decision != report.Adopt || !strings.Contains(d.Reason, "not lower") || d.Tokens != nil {
		t.Errorf("guard: %s (%s) tokens %v, want adopt: the score is not lower, tokens ignored", d.Decision, d.Reason, d.Tokens)
	}
	worse := tokened("w", "c", []float64{0, 0, 0, 0}, []int64{500, 500, 500, 500})
	if d, _ := report.Diff(base, worse, report.DiffOptions{Margin: 0.03, Guard: true}); d.Decision != report.Reject {
		t.Errorf("guard with a lower score: %s, want reject", d.Decision)
	}
}

func withSetup(c report.Config, spec string) report.Config {
	c.Manifest.Setup = map[string]runlog.CaseSetup{}
	for _, s := range c.Samples {
		c.Manifest.Setup[s.Case.ID] = runlog.CaseSetup{Spec: spec}
	}
	return c
}

func TestRunsOfDifferentSpecsAreNotComparable(t *testing.T) {
	a := withSetup(scored("a", "c", 1, 1, 1), "aaaa")
	b := withSetup(scored("b", "c", 1, 1, 1), "bbbb")
	if _, err := report.Diff(a, b, report.DiffOptions{Margin: 0.03}); err == nil || !strings.Contains(err.Error(), `case "c" was run with different prompts or evaluators`) {
		t.Errorf("Diff: err = %v, want a refusal naming case c", err)
	}
	if _, err := report.Build([]report.Config{a, b}); err == nil || !strings.Contains(err.Error(), "not comparable") {
		t.Errorf("Build: err = %v, want a refusal", err)
	}

	same := withSetup(scored("b", "c", 1, 1, 1), "aaaa")
	d, err := report.Diff(a, same, report.DiffOptions{Margin: 0.03})
	if err != nil || len(d.Warnings) != 0 {
		t.Errorf("same specs: err %v warnings %v, want none", err, d.Warnings)
	}
	old := scored("old", "c", 1, 1, 1)
	d, err = report.Diff(a, old, report.DiffOptions{Margin: 0.03})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], `run "old" has no case fingerprints`) {
		t.Errorf("warnings %v, want one about the run without fingerprints", d.Warnings)
	}
}

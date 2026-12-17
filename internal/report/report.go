package report

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/runlog"
	"github.com/RafaSG13/flare/internal/stats"
)

// Sample is one finished or failed run of one case. Metrics is nil when the
// run produced no trace (status error).
type Sample struct {
	Case    runlog.Case
	Metrics *metrics.Metrics
}

// Config is everything one `flare run` produced.
type Config struct {
	Manifest runlog.Manifest
	Samples  []Sample
}

// Report is the comparison of one or more configurations.
type Report struct {
	Experiment string    `json:"experiment"`
	Cases      []string  `json:"cases"`   // compared cases, in first-seen order
	Configs    []Summary `json:"configs"` // ranked, best first
	Matrix     []CaseRow `json:"matrix"`
	// Comparisons sets every configuration against the leader (Configs[0]):
	// is the gap in score real or noise?
	Comparisons []Comparison `json:"comparisons,omitempty"`
	Findings    []Finding    `json:"findings"`
	Warnings    []string     `json:"warnings,omitempty"`
}

// Summary aggregates one configuration over the compared cases. Means are over
// the samples that finished (pass or fail); pointer fields are nil when no
// sample had the data.
type Summary struct {
	Rank          int      `json:"rank"`
	Label         string   `json:"label"`
	Harness       string   `json:"harness"`
	Model         string   `json:"model,omitempty"`
	Effort        string   `json:"effort,omitempty"`
	Samples       int      `json:"samples"`
	Passed        int      `json:"passed"`
	Failed        int      `json:"failed"`
	Errors        int      `json:"errors"`
	Score         float64  `json:"score"`              // mean over cases of the mean sample score, in [0, 1]; errors score 0
	ScoreLo       *float64 `json:"score_lo,omitempty"` // 95% interval of Score; nil with fewer than 2 samples in some case
	ScoreHi       *float64 `json:"score_hi,omitempty"`
	PassRate      float64  `json:"pass_rate"` // Passed / Samples; errors count as not passed
	ToolCalls     float64  `json:"tool_calls_mean"`
	ToolErrorRate float64  `json:"tool_error_rate"` // failed calls / all calls
	Tokens        *float64 `json:"tokens_mean,omitempty"`
	OutputTokens  *float64 `json:"output_tokens_mean,omitempty"`
	DurationMs    *float64 `json:"duration_ms_mean,omitempty"`
	APIP95Ms      *float64 `json:"api_p95_ms_mean,omitempty"`
	APIShare      *float64 `json:"api_share,omitempty"` // API time / run time
	// ContextTokens is the mean prompt size of the first API request: what
	// the harness spends before the task starts. Nil without the proxy.
	ContextTokens *float64 `json:"context_tokens_mean,omitempty"`
	Skills        *float64 `json:"skills_advertised_mean,omitempty"`
	Redundant     float64  `json:"redundant_calls_mean"` // identical repeated tool calls per finished sample
}

// CaseRow is the outcome of one case in every configuration, in the order of
// Report.Configs.
type CaseRow struct {
	Case  string `json:"case"`
	Cells []Cell `json:"cells"`
}

// Comparison is the score of the leader minus the score of another
// configuration, with its 95% interval over the same cases.
type Comparison struct {
	Leader      string        `json:"leader"`
	Other       string        `json:"other"`
	Diff        *float64      `json:"diff,omitempty"` // nil when some case has fewer than 2 samples
	Lo          *float64      `json:"lo,omitempty"`
	Hi          *float64      `json:"hi,omitempty"`
	Verdict     stats.Verdict `json:"verdict"`
	MoreSamples int           `json:"more_samples,omitempty"` // per case, to resolve an inconclusive difference
	PerCase     int           `json:"per_case"`               // samples per case in the thinner of the two runs
	// CasesLimited: more samples cannot settle the difference, it depends on
	// which cases are drawn.
	CasesLimited bool `json:"cases_limited,omitempty"`
}

// Cell is one configuration's samples of one case.
type Cell struct {
	Samples int     `json:"samples"`
	Passed  int     `json:"passed"`
	Errors  int     `json:"errors"`
	Score   float64 `json:"score"` // mean sample score
}

// Build compares cfgs. All must come from the same experiment. Only cases
// present in every configuration are compared; the others are reported as
// warnings.
func Build(cfgs []Config) (Report, error) {
	if len(cfgs) == 0 {
		return Report{}, errors.New("report: no runs to compare")
	}
	exp := cfgs[0].Manifest.Experiment
	for _, c := range cfgs[1:] {
		if c.Manifest.Experiment != exp {
			return Report{}, fmt.Errorf("report: runs are of different experiments: %q and %q", exp, c.Manifest.Experiment)
		}
	}
	r := Report{Experiment: exp}

	labels := uniqueLabels(cfgs, &r.Warnings)
	cases, dropped := commonCases(cfgs)
	r.Cases = cases
	for _, d := range dropped {
		r.Warnings = append(r.Warnings, fmt.Sprintf("case %q is not in every run and was left out of the comparison", d))
	}
	if len(cases) == 0 {
		return Report{}, errors.New("report: the runs have no case in common")
	}
	setupWarnings, err := checkSetup(cfgs, cases)
	if err != nil {
		return Report{}, err
	}
	r.Warnings = append(r.Warnings, setupWarnings...)
	inScope := map[string]bool{}
	for _, c := range cases {
		inScope[c] = true
	}

	scoped := make([][]Sample, len(cfgs))
	for i, c := range cfgs {
		for _, s := range c.Samples {
			if inScope[s.Case.ID] {
				scoped[i] = append(scoped[i], s)
			}
		}
	}

	for i, c := range cfgs {
		r.Configs = append(r.Configs, summarize(labels[i], c.Manifest, scoped[i]))
	}
	order := make([]int, len(cfgs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return better(r.Configs[order[a]], r.Configs[order[b]]) })
	ranked := make([]Summary, len(cfgs))
	rankedSamples := make([][]Sample, len(cfgs))
	rankedLabels := make([]string, len(cfgs))
	for pos, i := range order {
		ranked[pos] = r.Configs[i]
		ranked[pos].Rank = pos + 1
		rankedSamples[pos] = scoped[i]
		rankedLabels[pos] = labels[i]
	}
	r.Configs = ranked

	for _, id := range cases {
		row := CaseRow{Case: id}
		for _, ss := range rankedSamples {
			var cell Cell
			var scoreSum float64
			for _, s := range ss {
				if s.Case.ID != id {
					continue
				}
				cell.Samples++
				scoreSum += s.Case.Score()
				switch s.Case.Status {
				case runlog.StatusPass:
					cell.Passed++
				case runlog.StatusError:
					cell.Errors++
				}
			}
			if cell.Samples > 0 {
				cell.Score = scoreSum / float64(cell.Samples)
			}
			row.Cells = append(row.Cells, cell)
		}
		r.Matrix = append(r.Matrix, row)
	}

	groups := make([]stats.Groups, len(rankedSamples))
	for i, ss := range rankedSamples {
		groups[i] = scoreGroups(ss, cases)
		if e, err := stats.MeanCI(groups[i], stats.Interval{}); err == nil {
			r.Configs[i].ScoreLo, r.Configs[i].ScoreHi = &e.Lo, &e.Hi
		}
	}
	for i := 1; i < len(groups); i++ {
		r.Comparisons = append(r.Comparisons, compare(r.Configs[0].Label, r.Configs[i].Label, groups[0], groups[i]))
	}

	r.Findings = findings(r.Configs, rankedSamples, cases, r.Comparisons)
	return r, nil
}

// uniqueLabels returns each config's label, suffixing repeats with " #2", " #3".
func uniqueLabels(cfgs []Config, warnings *[]string) []string {
	seen := map[string]int{}
	out := make([]string, len(cfgs))
	for i, c := range cfgs {
		l := c.Manifest.Label
		seen[l]++
		if seen[l] > 1 {
			l = fmt.Sprintf("%s #%d", l, seen[l])
			*warnings = append(*warnings, fmt.Sprintf("two runs are labelled %q; the later one is shown as %q (use flare run -label)", c.Manifest.Label, l))
		}
		out[i] = l
	}
	return out
}

// checkSetup compares the case fingerprints of the runs. A case run with
// different prompts or evaluators in two runs makes them incomparable (error);
// runs without fingerprints, made before they existed, are only warned about.
func checkSetup(cfgs []Config, cases []string) (warnings []string, err error) {
	if len(cfgs) < 2 {
		return nil, nil
	}
	for _, id := range cases {
		spec := ""
		for _, c := range cfgs {
			s := c.Manifest.Setup[id].Spec
			switch {
			case s == "":
			case spec == "":
				spec = s
			case s != spec:
				return nil, fmt.Errorf("report: case %q was run with different prompts or evaluators: the runs are not comparable", id)
			}
		}
	}
	for _, c := range cfgs {
		if c.Manifest.Setup == nil {
			warnings = append(warnings, fmt.Sprintf("run %q has no case fingerprints (older flare run): prompts and evaluators were not checked", c.Manifest.Label))
		}
	}
	return warnings, nil
}

// commonCases returns the case ids present in every config (in first-seen
// order) and the ones that are not.
func commonCases(cfgs []Config) (common, dropped []string) {
	var order []string
	count := map[string]int{}
	for _, c := range cfgs {
		seen := map[string]bool{}
		for _, s := range c.Samples {
			id := s.Case.ID
			if seen[id] {
				continue
			}
			seen[id] = true
			if count[id] == 0 {
				order = append(order, id)
			}
			count[id]++
		}
	}
	for _, id := range order {
		if count[id] == len(cfgs) {
			common = append(common, id)
		} else {
			dropped = append(dropped, id)
		}
	}
	return common, dropped
}

func summarize(label string, m runlog.Manifest, samples []Sample) Summary {
	s := Summary{Label: label, Harness: m.Harness, Model: m.Model, Effort: m.Effort, Samples: len(samples)}
	var calls, toolErrs, redundant int
	var tokens, out, dur, p95, ctx, skills []float64
	var apiMs, apiRunMs float64
	finished := 0
	caseSum, caseN := map[string]float64{}, map[string]int{}
	for _, smp := range samples {
		caseSum[smp.Case.ID] += smp.Case.Score()
		caseN[smp.Case.ID]++
		switch smp.Case.Status {
		case runlog.StatusPass:
			s.Passed++
		case runlog.StatusFail:
			s.Failed++
		default:
			s.Errors++
		}
		mt := smp.Metrics
		if mt == nil {
			continue
		}
		finished++
		calls += mt.Tools.Calls
		toolErrs += mt.Tools.Errors
		redundant += mt.Tools.Redundant
		if c := mt.Context; c != nil {
			skills = append(skills, float64(len(c.Skills)))
			if c.Tokens != nil {
				ctx = append(ctx, float64(*c.Tokens))
			}
		}
		if mt.Tokens != nil {
			tokens = append(tokens, float64(mt.Tokens.Total))
			out = append(out, float64(mt.Tokens.Output))
		}
		d := mt.DurationMs
		if d == 0 {
			d = smp.Case.DurationMs
		}
		if d > 0 {
			dur = append(dur, d)
		}
		if mt.API != nil {
			p95 = append(p95, mt.API.Latency.P95)
			if d > 0 {
				apiMs += mt.API.Latency.Total
				apiRunMs += d
			}
		}
	}
	for id, n := range caseN {
		s.Score += caseSum[id] / float64(n)
	}
	if len(caseN) > 0 {
		s.Score /= float64(len(caseN))
	}
	if s.Samples > 0 {
		s.PassRate = float64(s.Passed) / float64(s.Samples)
	}
	if finished > 0 {
		s.ToolCalls = float64(calls) / float64(finished)
		s.Redundant = float64(redundant) / float64(finished)
	}
	if calls > 0 {
		s.ToolErrorRate = float64(toolErrs) / float64(calls)
	}
	s.Tokens, s.OutputTokens, s.DurationMs, s.APIP95Ms = mean(tokens), mean(out), mean(dur), mean(p95)
	s.ContextTokens, s.Skills = mean(ctx), mean(skills)
	if apiRunMs > 0 {
		share := apiMs / apiRunMs
		s.APIShare = &share
	}
	return s
}

func mean(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	var t float64
	for _, x := range xs {
		t += x
	}
	m := t / float64(len(xs))
	return &m
}

// better orders configurations: higher score, then higher pass rate, then
// fewer errors, then fewer tokens, then less time. Unknown values rank after
// known ones.
func better(a, b Summary) bool {
	if !sameScore(a.Score, b.Score) {
		return a.Score > b.Score
	}
	if a.PassRate != b.PassRate {
		return a.PassRate > b.PassRate
	}
	if a.Errors != b.Errors {
		return a.Errors < b.Errors
	}
	if c := cmpPtr(a.Tokens, b.Tokens); c != 0 {
		return c < 0
	}
	if c := cmpPtr(a.DurationMs, b.DurationMs); c != 0 {
		return c < 0
	}
	return false
}

// cmpPtr compares two optional numbers, nil sorting last.
func cmpPtr(a, b *float64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case *a < *b:
		return -1
	case *a > *b:
		return 1
	}
	return 0
}

// sameScore reports whether two scores are equal up to rounding.
func sameScore(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// scoreGroups lists the sample scores of ss for each of cases, in that order.
func scoreGroups(ss []Sample, cases []string) stats.Groups {
	idx := make(map[string]int, len(cases))
	for i, c := range cases {
		idx[c] = i
	}
	g := make(stats.Groups, len(cases))
	for _, s := range ss {
		i := idx[s.Case.ID]
		g[i] = append(g[i], s.Case.Score())
	}
	return g
}

// compare judges leader against other. With fewer than stats.MinPerCase
// samples in some case there is no interval, and the verdict asks for more.
func compare(leader, other string, a, b stats.Groups) Comparison {
	c := Comparison{Leader: leader, Other: other, Verdict: stats.Inconclusive, PerCase: min(a.MinSamples(), b.MinSamples())}
	d, err := stats.DiffCI(a, b, stats.Interval{})
	if err != nil {
		c.MoreSamples = max(stats.MinPerCase-c.PerCase, 1)
		return c
	}
	c.Diff, c.Lo, c.Hi = &d.Value, &d.Lo, &d.Hi
	c.Verdict = stats.Judge(d, stats.DefaultMargin)
	c.MoreSamples, c.CasesLimited = stats.MoreSamples(d, a, b, stats.DefaultMargin, stats.Interval{})
	return c
}

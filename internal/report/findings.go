package report

import (
	"fmt"
	"sort"

	"github.com/RafaSG13/flare/internal/runlog"
	"github.com/RafaSG13/flare/internal/stats"
)

// Severities, most important first.
const (
	High   = "high"
	Medium = "medium"
	Low    = "low"
)

// Thresholds behind the findings. They are deliberately plain numbers: every
// finding quotes the evidence it rests on.
const (
	toolErrorMinFailures  = 2    // failed calls of one tool before it is reported
	toolErrorMinRate      = 0.25 // ... and the share of its calls that failed
	toolOutputHeavyBytes  = 16 << 10
	manyToolCalls         = 12.0 // mean tool calls per sample of one case
	heavyCaseFactor       = 2.0  // case tokens vs the median case of the configuration
	heavyCaseMinCases     = 3
	apiShareLow           = 0.5
	apiShareMinDurationMs = 2000
	costGapMin            = 0.05 // smaller gaps are noise
	costGapMedium         = 0.30
	maxEvaluatorFindings  = 10
	contextGapFactor      = 1.5 // context tokens vs the lightest configuration
	manySkills            = 30  // advertised skills worth a mention
	redundantMin          = 1.0 // repeated identical calls per sample of one case
	divergentMinSamples   = 3   // finished samples of a case before its paths are compared
	divergentMinCalls     = 2.0 // mean tool calls per sample of that case
	maxOverlapsShown      = 3
)

// Finding is one observation about what to optimize, with its evidence in the
// message.
type Finding struct {
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	Config   string `json:"config,omitempty"`
	Case     string `json:"case,omitempty"`
	Message  string `json:"message"`
}

// findings derives the findings from ranked summaries and their samples (both
// in rank order).
func findings(sums []Summary, samples [][]Sample, cases []string, comps []Comparison) []Finding {
	var out []Finding
	for i, s := range sums {
		out = append(out, runErrors(s, samples[i])...)
		out = append(out, evaluatorFailures(s, samples[i])...)
		out = append(out, flaky(s, samples[i], cases)...)
		out = append(out, toolFailures(s, samples[i])...)
		out = append(out, heavyToolOutput(s, samples[i])...)
		out = append(out, heavyCases(s, samples[i], cases)...)
		out = append(out, manyCalls(s, samples[i], cases)...)
		out = append(out, apiShare(s)...)
		out = append(out, advertisedSkills(s, samples[i], cases)...)
		out = append(out, skillMix(s, samples[i], cases)...)
		out = append(out, skillChoice(s, samples[i], cases)...)
		out = append(out, redundantCalls(s, samples[i], cases)...)
		out = append(out, divergentPaths(s, samples[i], cases)...)
	}
	out = append(out, contextGap(sums)...)
	out = append(out, comparison(sums)...)
	out = append(out, noise(comps)...)

	rank := map[string]int{High: 0, Medium: 1, Low: 2}
	sort.SliceStable(out, func(a, b int) bool { return rank[out[a].Severity] < rank[out[b].Severity] })
	return out
}

func runErrors(s Summary, ss []Sample) []Finding {
	if s.Errors == 0 {
		return nil
	}
	first := ""
	for _, smp := range ss {
		if smp.Case.Status == runlog.StatusError {
			first = smp.Case.Error
			break
		}
	}
	return []Finding{{High, "run-errors", s.Label, "", fmt.Sprintf(
		"%d of %d samples did not finish (first error: %s). Fix the harness setup (credentials, model name, timeout) before reading any other number for this configuration.", s.Errors, s.Samples, first)}}
}

func evaluatorFailures(s Summary, ss []Sample) []Finding {
	type key struct{ c, ev string }
	fails := map[key]int{}
	detail := map[key]string{}
	total := map[string]int{}
	var order []key
	for _, smp := range ss {
		total[smp.Case.ID]++
		for _, r := range smp.Case.Results {
			if r.Passed {
				continue
			}
			k := key{smp.Case.ID, r.Name}
			if fails[k] == 0 {
				order = append(order, k)
				detail[k] = r.Detail
			}
			fails[k]++
		}
	}
	var out []Finding
	for _, k := range order {
		if len(out) == maxEvaluatorFindings {
			out = append(out, Finding{Low, "evaluator-failed", s.Label, "", fmt.Sprintf("%d more failing evaluators not listed", len(order)-maxEvaluatorFindings)})
			break
		}
		out = append(out, Finding{High, "evaluator-failed", s.Label, k.c, fmt.Sprintf(
			"evaluator %q failed in %d of %d samples: %s", k.ev, fails[k], total[k.c], detail[k])})
	}
	return out
}

func flaky(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		pass, fail := 0, 0
		for _, smp := range ss {
			if smp.Case.ID != id {
				continue
			}
			switch smp.Case.Status {
			case runlog.StatusPass:
				pass++
			case runlog.StatusFail:
				fail++
			}
		}
		if pass > 0 && fail > 0 {
			out = append(out, Finding{Medium, "flaky", s.Label, id, fmt.Sprintf(
				"passes in %d of %d finished samples: the outcome depends on luck, so the prompt or tools leave room to go wrong", pass, pass+fail)})
		}
	}
	return out
}

func toolFailures(s Summary, ss []Sample) []Finding {
	calls, errs := map[string]int{}, map[string]int{}
	for _, smp := range ss {
		if smp.Metrics == nil {
			continue
		}
		for _, t := range smp.Metrics.Tools.ByTool {
			calls[t.Name] += t.Calls
			errs[t.Name] += t.Errors
		}
	}
	var out []Finding
	for _, name := range sortedKeys(calls) {
		if errs[name] >= toolErrorMinFailures && float64(errs[name])/float64(calls[name]) >= toolErrorMinRate {
			out = append(out, Finding{Medium, "tool-failures", s.Label, "", fmt.Sprintf(
				"tool %q failed %d of %d calls (%.0f%%): look at its permissions, its arguments and how the prompt or skill tells the agent to use it",
				name, errs[name], calls[name], 100*float64(errs[name])/float64(calls[name]))})
		}
	}
	return out
}

func heavyToolOutput(s Summary, ss []Sample) []Finding {
	bytes, calls := map[string]int{}, map[string]int{}
	n := 0
	for _, smp := range ss {
		if smp.Metrics == nil {
			continue
		}
		n++
		for _, t := range smp.Metrics.Tools.ByTool {
			bytes[t.Name] += t.OutputBytes
			calls[t.Name] += t.Calls
		}
	}
	var out []Finding
	for _, name := range sortedKeys(bytes) {
		if n > 0 && bytes[name]/n >= toolOutputHeavyBytes {
			out = append(out, Finding{Medium, "heavy-tool-output", s.Label, "", fmt.Sprintf(
				"tool %q returned %s per sample (%d calls in %d samples): large outputs fill the context and cost tokens on every later turn; narrow the reads or filter the output",
				name, kb(bytes[name]/n), calls[name], n)})
		}
	}
	return out
}

func heavyCases(s Summary, ss []Sample, cases []string) []Finding {
	if len(cases) < heavyCaseMinCases {
		return nil
	}
	per := map[string]float64{}
	var vals []float64
	for _, id := range cases {
		var t float64
		var n int
		for _, smp := range ss {
			if smp.Case.ID == id && smp.Metrics != nil && smp.Metrics.Tokens != nil {
				t += float64(smp.Metrics.Tokens.Total)
				n++
			}
		}
		if n > 0 {
			per[id] = t / float64(n)
			vals = append(vals, per[id])
		}
	}
	if len(vals) < heavyCaseMinCases {
		return nil
	}
	sort.Float64s(vals)
	median := vals[len(vals)/2]
	var out []Finding
	for _, id := range cases {
		if v, ok := per[id]; ok && median > 0 && v >= heavyCaseFactor*median {
			out = append(out, Finding{Low, "heavy-case", s.Label, id, fmt.Sprintf(
				"uses %s tokens per sample, %.1f× the median case (%s)", count(v), v/median, count(median))})
		}
	}
	return out
}

func manyCalls(s Summary, ss []Sample, cases []string) []Finding {
	var out []Finding
	for _, id := range cases {
		var total, n int
		for _, smp := range ss {
			if smp.Case.ID == id && smp.Metrics != nil {
				total += smp.Metrics.Tools.Calls
				n++
			}
		}
		if n > 0 && float64(total)/float64(n) >= manyToolCalls {
			out = append(out, Finding{Medium, "many-tool-calls", s.Label, id, fmt.Sprintf(
				"averages %.1f tool calls per sample: a more direct prompt, a skill, or a narrower tool set may shorten the path", float64(total)/float64(n))})
		}
	}
	return out
}

func apiShare(s Summary) []Finding {
	if s.APIShare == nil || s.DurationMs == nil || *s.DurationMs < apiShareMinDurationMs || *s.APIShare >= apiShareLow {
		return nil
	}
	return []Finding{{Low, "api-share", s.Label, "", fmt.Sprintf(
		"only %.0f%% of the run time is spent waiting for the model API: the rest is tool execution and harness overhead, so a faster model will not help much", *s.APIShare*100)}}
}

// comparison reports the cost gap among configurations that tie on score,
// and cheaper configurations that give up quality.
func comparison(sums []Summary) []Finding {
	if len(sums) < 2 {
		return nil
	}
	best := sums[0]
	var out []Finding
	for _, o := range sums[1:] {
		switch {
		case sameScore(o.Score, best.Score) && best.Tokens != nil && o.Tokens != nil && *best.Tokens > 0:
			gap := *o.Tokens / *best.Tokens - 1
			sev := Low
			if gap >= costGapMedium {
				sev = Medium
			}
			if gap >= costGapMin {
				msg := fmt.Sprintf("%.0f%% more tokens than %q for the same score (%s vs %s per sample)", gap*100, best.Label, count(*o.Tokens), count(*best.Tokens))
				if best.DurationMs != nil && o.DurationMs != nil && *best.DurationMs > 0 {
					if d := (*o.DurationMs / *best.DurationMs - 1) * 100; abs(d) >= 5 {
						msg += fmt.Sprintf(" and %.0f%% %s time", abs(d), moreLess(*o.DurationMs, *best.DurationMs))
					}
				}
				out = append(out, Finding{sev, "cost-gap", o.Label, "", msg})
			}
		case o.Score < best.Score && best.Tokens != nil && o.Tokens != nil && *o.Tokens < *best.Tokens:
			out = append(out, Finding{Low, "quality-tradeoff", o.Label, "", fmt.Sprintf(
				"uses %.0f%% fewer tokens than %q but scores %.2f instead of %.2f (%d of %d samples passed against %d of %d)",
				(1 - *o.Tokens / *best.Tokens)*100, best.Label, o.Score, best.Score, o.Passed, o.Samples, best.Passed, best.Samples)})
		}
	}
	return out
}

// noise flags configurations whose gap to the leader the data cannot separate
// from chance, so the ranking between them should not be trusted.
func noise(comps []Comparison) []Finding {
	var out []Finding
	for _, c := range comps {
		if c.Verdict != stats.Inconclusive {
			continue
		}
		if c.Diff == nil {
			out = append(out, Finding{Medium, "noise", c.Other, "", fmt.Sprintf(
				"%d sample(s) per case is too few to compare with %q: at least %d are needed for an interval (flare run -more)", c.PerCase, c.Leader, stats.MinPerCase)})
			continue
		}
		if c.CasesLimited {
			out = append(out, Finding{Medium, "noise", c.Other, "", fmt.Sprintf(
				"the score gap to %q (%+.2f, 95%% interval %+.2f to %+.2f) depends on which cases are drawn: more samples will not settle it, more cases would",
				c.Leader, *c.Diff, *c.Lo, *c.Hi)})
			continue
		}
		out = append(out, Finding{Medium, "noise", c.Other, "", fmt.Sprintf(
			"the score gap to %q (%+.2f, 95%% interval %+.2f to %+.2f) cannot be told from noise; %s would settle it",
			c.Leader, *c.Diff, *c.Lo, *c.Hi, moreText(c.MoreSamples))})
	}
	return out
}

// moreText writes an estimate of extra samples per case, flagging the cap.
func moreText(n int) string {
	if n >= stats.MaxMore {
		return fmt.Sprintf("%d or more extra samples per case", stats.MaxMore)
	}
	if n == 1 {
		return "about 1 more sample per case"
	}
	return fmt.Sprintf("about %d more samples per case", n)
}

func moreLess(a, b float64) string {
	if a >= b {
		return "more"
	}
	return "less"
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func kb(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
}

func count(f float64) string {
	switch {
	case f >= 1_000_000:
		return fmt.Sprintf("%.1fM", f/1e6)
	case f >= 10_000:
		return fmt.Sprintf("%.1fk", f/1e3)
	}
	return fmt.Sprintf("%.0f", f)
}

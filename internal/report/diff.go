package report

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/RafaSG13/flare/internal/runlog"
	"github.com/RafaSG13/flare/internal/stats"
)

// Decisions of Diff.
const (
	Adopt        = "adopt"        // the candidate is better, or as good and cheaper
	Reject       = "reject"       // the candidate is worse, or brings no measurable gain
	Inconclusive = "inconclusive" // more samples are needed to decide
)

// tokenMargin is the relative token difference counted as no difference.
const tokenMargin = costGapMin

// Delta is a candidate configuration measured against a baseline on the same
// cases: a decision, and the evidence to explain it.
type Delta struct {
	Experiment string   `json:"experiment"`
	Baseline   Summary  `json:"baseline"`
	Candidate  Summary  `json:"candidate"`
	Cases      []string `json:"cases"`
	// Score is candidate minus baseline score.
	Score Change `json:"score"`
	// Tokens is candidate minus baseline tokens per sample; nil when some
	// case lacks token counts for 2 finished samples in either run.
	Tokens      *Change `json:"tokens,omitempty"`
	Decision    string  `json:"decision"`
	Reason      string  `json:"reason"`
	MoreSamples int     `json:"more_samples,omitempty"` // per case, when inconclusive
	// Regressed lists the cases where every candidate sample scored below
	// every baseline sample.
	Regressed []string `json:"regressed,omitempty"`
	// Level is the confidence level of the intervals.
	Level float64 `json:"level"`
	// FixedCases: the intervals cover only these cases, not new ones.
	FixedCases bool `json:"fixed_cases,omitempty"`
	// Guard: the candidate was judged for non-inferiority.
	Guard bool `json:"guard,omitempty"`
	// Looks is the number of comparisons of this experiment recorded so far,
	// this one included. Set by the caller; it is what Level was corrected for.
	Looks  int         `json:"looks,omitempty"`
	ByCase []CaseDelta `json:"by_case"` // largest score change first
	// NewFindings appear in the candidate's own report and not in the
	// baseline's (matched by kind and case); GoneFindings the reverse.
	NewFindings  []Finding `json:"new_findings,omitempty"`
	GoneFindings []Finding `json:"gone_findings,omitempty"`
	Warnings     []string  `json:"warnings,omitempty"`
}

// Change is a paired difference with its interval and verdict, from the
// candidate's side: "better" means a higher value.
type Change struct {
	Diff        *float64      `json:"diff,omitempty"` // nil when some case has fewer than 2 samples
	Lo          *float64      `json:"lo,omitempty"`
	Hi          *float64      `json:"hi,omitempty"`
	Margin      float64       `json:"margin"`
	Verdict     stats.Verdict `json:"verdict"`
	MoreSamples int           `json:"more_samples,omitempty"`
	PerCase     int           `json:"per_case"`
	// Level is the confidence level of the interval.
	Level float64 `json:"level"`
	// CasesLimited: more samples cannot settle the difference, it depends on
	// which cases are drawn.
	CasesLimited bool `json:"cases_limited,omitempty"`
}

// CaseDelta is how one case changed. Fixed and Broken list the evaluators whose
// failure rate went down or up, as "name: failed k/n -> k/n".
type CaseDelta struct {
	Case            string   `json:"case"`
	Baseline        float64  `json:"baseline_score"`
	Candidate       float64  `json:"candidate_score"`
	Diff            float64  `json:"diff"`
	BaselineTokens  *float64 `json:"baseline_tokens,omitempty"`
	CandidateTokens *float64 `json:"candidate_tokens,omitempty"`
	Fixed           []string `json:"fixed,omitempty"`
	Broken          []string `json:"broken,omitempty"`
}

// DiffOptions sets how Diff judges a candidate.
type DiffOptions struct {
	Margin   float64        // score difference counted as equivalent
	Interval stats.Interval // level and case treatment of every interval
	// Guard judges non-inferiority, for validation runs: adopt when the
	// score is not lower and no case regressed; tokens are ignored.
	Guard bool
}

// Diff measures cand against base. Token differences under 5% of the baseline
// count as none.
func Diff(base, cand Config, opt DiffOptions) (Delta, error) {
	if base.Manifest.Experiment != cand.Manifest.Experiment {
		return Delta{}, fmt.Errorf("report: runs are of different experiments: %q and %q", base.Manifest.Experiment, cand.Manifest.Experiment)
	}
	d := Delta{Experiment: base.Manifest.Experiment}
	cases, dropped := commonCases([]Config{base, cand})
	for _, id := range dropped {
		d.Warnings = append(d.Warnings, fmt.Sprintf("case %q is not in both runs and was left out", id))
	}
	if len(cases) == 0 {
		return Delta{}, errors.New("report: the runs have no case in common")
	}
	setupWarnings, err := checkSetup([]Config{base, cand}, cases)
	if err != nil {
		return Delta{}, err
	}
	d.Warnings = append(d.Warnings, setupWarnings...)
	d.Cases = cases
	bs, cs := scope(base.Samples, cases), scope(cand.Samples, cases)
	candLabel := cand.Manifest.Label
	if candLabel == base.Manifest.Label {
		candLabel += " (candidate)"
		d.Warnings = append(d.Warnings, fmt.Sprintf("both runs are labelled %q", base.Manifest.Label))
	}
	d.Baseline = summarize(base.Manifest.Label, base.Manifest, bs)
	d.Candidate = summarize(candLabel, cand.Manifest, cs)

	d.Score = change(scoreGroups(cs, cases), scoreGroups(bs, cases), opt.Margin, opt.Interval)
	d.Level, d.FixedCases, d.Guard = d.Score.Level, opt.Interval.FixedCases, opt.Guard
	bt, ct := tokenGroups(bs, cases), tokenGroups(cs, cases)
	if !opt.Guard && bt != nil && ct != nil && bt.Mean() > 0 {
		t := change(ct, bt, tokenMargin*bt.Mean(), opt.Interval)
		d.Tokens = &t
	}
	d.Regressed = regressed(bs, cs, cases)
	d.Decision, d.Reason, d.MoreSamples = decide(d.Score, d.Tokens, opt.Guard)
	if d.Decision == Adopt && len(d.Regressed) > 0 {
		d.Decision, d.MoreSamples = Reject, 0
		d.Reason = fmt.Sprintf("%s regressed: every candidate sample scored below every baseline sample", strings.Join(d.Regressed, ", "))
	}

	for _, id := range cases {
		d.ByCase = append(d.ByCase, caseDelta(id, bs, cs))
	}
	sort.SliceStable(d.ByCase, func(i, j int) bool { return math.Abs(d.ByCase[i].Diff) > math.Abs(d.ByCase[j].Diff) })

	bf := findings([]Summary{d.Baseline}, [][]Sample{bs}, cases, nil)
	cf := findings([]Summary{d.Candidate}, [][]Sample{cs}, cases, nil)
	d.NewFindings, d.GoneFindings = only(cf, bf), only(bf, cf)
	return d, nil
}

// regressed lists the cases where both runs have at least stats.MinPerCase
// samples and every candidate sample scored below every baseline sample.
func regressed(bs, cs []Sample, cases []string) []string {
	var out []string
	for _, id := range cases {
		var b, c []float64
		for _, s := range bs {
			if s.Case.ID == id {
				b = append(b, s.Case.Score())
			}
		}
		for _, s := range cs {
			if s.Case.ID == id {
				c = append(c, s.Case.Score())
			}
		}
		if len(b) < stats.MinPerCase || len(c) < stats.MinPerCase {
			continue
		}
		if slices.Max(c) < slices.Min(b) {
			out = append(out, id)
		}
	}
	return out
}

func scope(ss []Sample, cases []string) []Sample {
	in := map[string]bool{}
	for _, c := range cases {
		in[c] = true
	}
	var out []Sample
	for _, s := range ss {
		if in[s.Case.ID] {
			out = append(out, s)
		}
	}
	return out
}

// tokenGroups lists the token totals of finished samples per case, or nil when
// some case has fewer than stats.MinPerCase of them.
func tokenGroups(ss []Sample, cases []string) stats.Groups {
	idx := map[string]int{}
	for i, c := range cases {
		idx[c] = i
	}
	g := make(stats.Groups, len(cases))
	for _, s := range ss {
		if s.Metrics != nil && s.Metrics.Tokens != nil {
			i := idx[s.Case.ID]
			g[i] = append(g[i], float64(s.Metrics.Tokens.Total))
		}
	}
	if g.MinSamples() < stats.MinPerCase {
		return nil
	}
	return g
}

func change(cand, base stats.Groups, margin float64, iv stats.Interval) Change {
	c := Change{Margin: margin, Verdict: stats.Inconclusive, PerCase: min(cand.MinSamples(), base.MinSamples()), Level: iv.Level}
	if c.Level == 0 {
		c.Level = stats.DefaultLevel
	}
	e, err := stats.DiffCI(cand, base, iv)
	if err != nil {
		c.MoreSamples = max(stats.MinPerCase-c.PerCase, 1)
		return c
	}
	c.Diff, c.Lo, c.Hi = &e.Value, &e.Lo, &e.Hi
	c.Verdict = stats.Judge(e, margin)
	c.MoreSamples, c.CasesLimited = stats.MoreSamples(e, cand, base, margin, iv)
	return c
}

// decide turns the score and token changes into a decision. Quality comes
// first; at equal quality, fewer tokens is a gain.
func decide(score Change, tokens *Change, guard bool) (decision, reason string, more int) {
	if guard && (score.Verdict == stats.Better || score.Verdict == stats.Equivalent) {
		return Adopt, "the score is not lower (better or equivalent within the margin)", 0
	}
	switch score.Verdict {
	case stats.Better:
		return Adopt, "the score is higher", 0
	case stats.Worse:
		return Reject, "the score is lower", 0
	case stats.Inconclusive:
		if score.CasesLimited {
			return Inconclusive, "the score difference depends on which cases are drawn: more samples will not settle it (more cases would, or -fixed-cases for a change aimed at named cases)", 0
		}
		if score.Diff == nil {
			return Inconclusive, fmt.Sprintf("fewer than %d samples in some case: no interval yet", stats.MinPerCase), score.MoreSamples
		}
		return Inconclusive, "the score difference cannot be told from noise yet", score.MoreSamples
	}
	if tokens == nil {
		return Reject, "the score is the same and token usage is unknown, so no saving can be shown", 0
	}
	switch tokens.Verdict {
	case stats.Worse:
		return Adopt, "the score is the same and it uses fewer tokens", 0
	case stats.Better:
		return Reject, "the score is the same and it uses more tokens", 0
	case stats.Equivalent:
		return Reject, "no measurable difference in score or tokens", 0
	}
	return Inconclusive, "the score is the same; the token difference cannot be told from noise yet", tokens.MoreSamples
}

func caseDelta(id string, bs, cs []Sample) CaseDelta {
	cd := CaseDelta{Case: id}
	var bScores, cScores []float64
	var bTok, cTok []float64
	bFail, bN := caseOutcomes(bs, id, &bScores, &bTok)
	cFail, cN := caseOutcomes(cs, id, &cScores, &cTok)
	cd.Baseline, cd.Candidate = avg(bScores), avg(cScores)
	cd.Diff = cd.Candidate - cd.Baseline
	cd.BaselineTokens, cd.CandidateTokens = mean(bTok), mean(cTok)

	names := map[string]bool{}
	var order []string
	for _, m := range []map[string]int{bFail, cFail} {
		for n := range m {
			if !names[n] {
				names[n] = true
				order = append(order, n)
			}
		}
	}
	sort.Strings(order)
	for _, n := range order {
		br, cr := rate(bFail[n], bN), rate(cFail[n], cN)
		line := fmt.Sprintf("%s failed %d/%d -> %d/%d", n, bFail[n], bN, cFail[n], cN)
		switch {
		case cr < br:
			cd.Fixed = append(cd.Fixed, line)
		case cr > br:
			cd.Broken = append(cd.Broken, line)
		}
	}
	return cd
}

// caseOutcomes counts, for case id, the failures of each evaluator over
// the finished samples, and collects every sample's score and the finished
// samples' tokens.
func caseOutcomes(ss []Sample, id string, scores, tokens *[]float64) (map[string]int, int) {
	fails := map[string]int{}
	n := 0
	for _, s := range ss {
		if s.Case.ID != id {
			continue
		}
		*scores = append(*scores, s.Case.Score())
		if s.Case.Status == runlog.StatusError {
			continue
		}
		n++
		if s.Metrics != nil && s.Metrics.Tokens != nil {
			*tokens = append(*tokens, float64(s.Metrics.Tokens.Total))
		}
		for _, r := range s.Case.Results {
			if !r.Passed {
				fails[r.Name]++
			}
		}
	}
	return fails, n
}

func rate(k, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(k) / float64(n)
}

func avg(xs []float64) float64 {
	if m := mean(xs); m != nil {
		return *m
	}
	return 0
}

// only returns the findings of a that have no match in b. Findings match on
// kind, case and the message up to its first digit, which names the evaluator
// or tool involved but not the counts.
func only(a, b []Finding) []Finding {
	key := func(f Finding) string {
		stem := f.Message
		if i := strings.IndexFunc(stem, func(r rune) bool { return r >= '0' && r <= '9' }); i >= 0 {
			stem = stem[:i]
		}
		return f.Kind + "\x00" + f.Case + "\x00" + stem
	}
	in := map[string]bool{}
	for _, f := range b {
		in[key(f)] = true
	}
	var out []Finding
	for _, f := range a {
		if !in[key(f)] {
			out = append(out, f)
		}
	}
	return out
}

// WriteText renders d as plain text.
func (d Delta) WriteText(w io.Writer) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "compare %s: candidate %q against baseline %q, %d %s\n", d.Experiment, d.Candidate.Label, d.Baseline.Label, len(d.Cases), plural(len(d.Cases), "case", "cases"))
	for _, wn := range d.Warnings {
		fmt.Fprintf(&sb, "warning: %s\n", wn)
	}
	fmt.Fprintf(&sb, "decision: %s: %s", strings.ToUpper(d.Decision), d.Reason)
	if d.MoreSamples > 0 {
		fmt.Fprintf(&sb, " (%s; flare run -more)", moreText(d.MoreSamples))
	}
	sb.WriteString("\n")
	if d.Looks > 1 {
		fmt.Fprintf(&sb, "confidence: %s (comparison %d of this experiment in the journal)\n", levelText(d.Level), d.Looks)
	}
	if d.Guard {
		sb.WriteString("mode: guard (non-inferiority)\n")
	}
	if d.FixedCases {
		sb.WriteString("intervals: these cases only (-fixed-cases)\n")
	}
	if len(d.Regressed) > 0 {
		fmt.Fprintf(&sb, "regressed: %s\n", strings.Join(d.Regressed, ", "))
	}
	fmt.Fprintf(&sb, "  score   %s\n", changeText(d.Score, func(f float64) string { return fmt.Sprintf("%+.2f", f) }))
	switch {
	case d.Tokens != nil:
		fmt.Fprintf(&sb, "  tokens  per sample %s\n", changeText(*d.Tokens, signedCount))
	case d.Guard:
		sb.WriteString("  tokens  ignored in guard mode\n")
	default:
		fmt.Fprintf(&sb, "  tokens  not compared: some case lacks token counts for %d finished samples\n", stats.MinPerCase)
	}

	sb.WriteString("\nPer sample (mean)\n")
	tw := tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  \tbaseline\tcandidate")
	b, c := d.Baseline, d.Candidate
	rows := [][3]string{
		{"score", fmt.Sprintf("%.2f", b.Score), fmt.Sprintf("%.2f", c.Score)},
		{"passed", fmt.Sprintf("%d/%d", b.Passed, b.Samples), fmt.Sprintf("%d/%d", c.Passed, c.Samples)},
		{"errors", fmt.Sprint(b.Errors), fmt.Sprint(c.Errors)},
		{"tokens", num(b.Tokens), num(c.Tokens)},
		{"output tokens", num(b.OutputTokens), num(c.OutputTokens)},
		{"tool calls", fmt.Sprintf("%.1f", b.ToolCalls), fmt.Sprintf("%.1f", c.ToolCalls)},
		{"tool fail", fmt.Sprintf("%.0f%%", b.ToolErrorRate*100), fmt.Sprintf("%.0f%%", c.ToolErrorRate*100)},
		{"repeated calls", fmt.Sprintf("%.1f", b.Redundant), fmt.Sprintf("%.1f", c.Redundant)},
		{"context tokens", num(b.ContextTokens), num(c.ContextTokens)},
		{"skills advertised", num(b.Skills), num(c.Skills)},
		{"time", dur(b.DurationMs), dur(c.DurationMs)},
	}
	for _, r := range rows {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", r[0], r[1], r[2])
	}
	tw.Flush()

	sb.WriteString("\nCases (score baseline -> candidate, largest change first)\n")
	tw = tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	same := 0
	for _, cd := range d.ByCase {
		if cd.Diff == 0 && len(cd.Fixed) == 0 && len(cd.Broken) == 0 {
			same++
			continue
		}
		var ev []string
		if len(cd.Broken) > 0 {
			ev = append(ev, "worse: "+strings.Join(cd.Broken, "; "))
		}
		if len(cd.Fixed) > 0 {
			ev = append(ev, "better: "+strings.Join(cd.Fixed, "; "))
		}
		fmt.Fprintf(tw, "  %s\t%.2f -> %.2f\t%+.2f\t%s -> %s tokens\t%s\n", cd.Case, cd.Baseline, cd.Candidate, cd.Diff, num(cd.BaselineTokens), num(cd.CandidateTokens), strings.Join(ev, " | "))
	}
	tw.Flush()
	if same > 0 {
		fmt.Fprintf(&sb, "  %d %s unchanged\n", same, plural(same, "case", "cases"))
	}

	writeFindingList(&sb, "\nFindings only in the candidate (new problems)\n", d.NewFindings)
	writeFindingList(&sb, "\nFindings only in the baseline (gone in the candidate)\n", d.GoneFindings)
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeFindingList(sb *strings.Builder, title string, fs []Finding) {
	if len(fs) == 0 {
		return
	}
	sb.WriteString(title)
	for _, f := range fs {
		scope := ""
		if f.Case != "" {
			scope = "case " + f.Case + ": "
		}
		fmt.Fprintf(sb, "  [%s] %s%s\n", f.Severity, scope, f.Message)
	}
}

func changeText(c Change, f func(float64) string) string {
	if c.Diff == nil {
		return fmt.Sprintf("no interval yet (%d sample(s) per case, at least %d needed)", c.PerCase, stats.MinPerCase)
	}
	return fmt.Sprintf("%s (%s interval %s to %s): %s", f(*c.Diff), levelText(c.Level), f(*c.Lo), f(*c.Hi), changeVerdict(c.Verdict))
}

func levelText(level float64) string { return strconv.FormatFloat(level*100, 'f', -1, 64) + "%" }

func changeVerdict(v stats.Verdict) string {
	switch v {
	case stats.Better:
		return "higher"
	case stats.Worse:
		return "lower"
	case stats.Equivalent:
		return "no difference"
	}
	return "not settled"
}

func signedCount(f float64) string {
	if f < 0 {
		return "-" + count(-f)
	}
	return "+" + count(f)
}

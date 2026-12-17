package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/experiment"
	"github.com/RafaSG13/flare/internal/harness"
	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/proxy"
	"github.com/RafaSG13/flare/internal/runlog"
	"github.com/RafaSG13/flare/internal/sampling"
	"github.com/RafaSG13/flare/internal/stats"
	"github.com/RafaSG13/flare/internal/task"
	"github.com/RafaSG13/flare/internal/trace"
)

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, " ") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

func runRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	harnessName := fs.String("harness", "", "harness to run: "+strings.Join(harness.Names(), ", ")+" (required)")
	model := fs.String("model", "", "model passed to the harness")
	effort := fs.String("effort", "", "reasoning effort (--effort for claude-code, --thinking for omp and pi)")
	autoApprove := fs.Bool("auto-approve", false, "let the agent run every tool without asking")
	bin := fs.String("bin", "", "harness executable (default: the harness name on PATH)")
	var extra stringList
	fs.Var(&extra, "arg", "extra argument for the harness, repeatable")
	useProxy := fs.Bool("proxy", true, "route the harness's model API traffic through a capture proxy (latencies and raw requests)")
	upstream := fs.String("upstream", "https://api.anthropic.com", "model API the capture proxy forwards to")
	caseID := fs.String("case", "", "run only this case (default: all)")
	out := fs.String("out", "", "directory for traces (default: .flare/runs/<timestamp>-<harness>)")
	timeout := fs.Duration("timeout", 10*time.Minute, "time limit per case")
	samples := fs.Int("n", 1, "runs per case; more than one gives scores with an interval instead of a single draw")
	label := fs.String("label", "", "name of this configuration in reports (default: harness, model and effort)")
	more := fs.Bool("more", false, "continue the run in -out: keep its samples and add new ones (same configuration required)")
	budget := fs.Int("budget", 0, "adaptive sampling: run at most this many samples in total, spent where scores are noisiest (instead of -n)")
	pilot := fs.Int("pilot", stats.MinPerCase, "adaptive sampling: samples per case before the budget is steered by variance")
	targetCI := fs.Float64("target-ci", 0, "adaptive sampling: stop once the score's 95% interval is at most ± this wide")
	var vs stringList
	fs.Var(&vs, "vs", "adaptive sampling: stop once the difference to this run directory is settled, repeatable")
	margin := fs.Float64("margin", stats.DefaultMargin, "adaptive sampling: score difference counted as equivalent")
	fixedCases := fs.Bool("fixed-cases", false, "adaptive sampling: judge -vs and -target-ci on these cases only (for a change aimed at named cases)")
	var tags, excludeTags stringList
	fs.Var(&tags, "tag", "run only the cases with this tag, repeatable (a case needs any one of them)")
	fs.Var(&excludeTags, "exclude-tag", "skip the cases with this tag, repeatable")
	maxTokens := fs.Int64("max-tokens", 0, "stop starting samples once this invocation's samples have used this many tokens (0: no cap); a sample already running finishes")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "flare: run: "+format+"\n", a...)
		return ExitError
	}
	adaptive := *budget > 0
	switch {
	case *samples < 1:
		return fail("-n must be >= 1")
	case *budget < 0:
		return fail("-budget must be >= 1")
	case adaptive && explicit["n"]:
		return fail("-n and -budget are alternatives: -n runs a fixed number per case, -budget spends a total where it matters")
	case !adaptive && (explicit["pilot"] || explicit["target-ci"] || explicit["margin"] || explicit["fixed-cases"] || len(vs) > 0):
		return fail("-pilot, -target-ci, -vs, -fixed-cases and -margin steer adaptive sampling and need -budget")
	case *pilot < 1:
		return fail("-pilot must be >= 1")
	case *targetCI < 0 || *margin < 0:
		return fail("-target-ci and -margin must be >= 0")
	case *maxTokens < 0:
		return fail("-max-tokens must be >= 0")
	case *harnessName == "":
		return fail("-harness is required")
	case fs.NArg() != 1:
		return fail("want 1 experiment file")
	}
	h, err := harness.Get(*harnessName)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	expPath := fs.Arg(0)
	exp, err := loadExperiment(expPath)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}

	cases := exp.Select(tags, excludeTags)
	if *caseID != "" {
		c, ok := exp.Case(*caseID)
		if !ok {
			return fail("experiment %q has no case %q", exp.Name, *caseID)
		}
		cases = slices.DeleteFunc(cases, func(x experiment.Case) bool { return x.ID != c.ID })
	}
	if len(cases) == 0 {
		return fail("no case of experiment %q matches -case, -tag and -exclude-tag", exp.Name)
	}

	setup, err := caseSetups(cases, filepath.Dir(expPath))
	if err != nil {
		return fail("%v", err)
	}

	outDir := *out
	if outDir == "" {
		outDir = filepath.Join(".flare", "runs", time.Now().Format("20060102-150405")+"-"+h.Name())
	}
	manifestPath := filepath.Join(outDir, "run.json")

	manifest := runlog.Manifest{
		Schema: runlog.SchemaV1, Experiment: exp.Name, Label: *label, Harness: h.Name(), Model: *model, Effort: *effort,
		AutoApprove: *autoApprove, Args: extra, Proxy: *useProxy, Started: time.Now().UTC(), Samples: *samples, Setup: setup,
	}
	if manifest.Label == "" {
		manifest.Label = defaultLabel(h.Name(), *model, *effort, extra)
	}
	_, statErr := os.Stat(manifestPath)
	switch {
	case *more:
		prev, err := loadManifest(outDir)
		if err != nil {
			return fail("-more: %v", err)
		}
		if err := sameConfiguration(prev, manifest); err != nil {
			return fail("-more: %v", err)
		}
		for _, c := range cases {
			was, ok := prev.Setup[c.ID]
			if !ok {
				continue
			}
			switch now := setup[c.ID]; {
			case was.Spec != now.Spec:
				return fail("-more: case %q changed since the run started: its prompt, variants or evaluators differ", c.ID)
			case was.Workdir != now.Workdir:
				return fail("-more: case %q changed since the run started: its workdir template differs", c.ID)
			}
		}
		manifest = prev
		if manifest.Setup == nil {
			manifest.Setup = map[string]runlog.CaseSetup{}
		}
		for id, s := range setup {
			manifest.Setup[id] = s
		}
	case statErr == nil:
		return fail("%s already holds a run: use -more to add samples to it or pick another -out", outDir)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fail("%v", err)
	}

	ids := make([]string, len(cases))
	scores := manifest.Scores() // case id -> sample scores, including earlier samples
	next := map[string]int{}    // case id -> next sample number
	for i, c := range cases {
		ids[i] = c.ID
	}
	for _, c := range manifest.Cases {
		next[c.ID] = max(next[c.ID], c.Sample)
	}

	r := &runner{
		h: h, cfg: harness.Config{Model: *model, Effort: *effort, AutoApprove: *autoApprove, Bin: *bin, ExtraArgs: extra},
		expDir: filepath.Dir(expPath), outDir: outDir, upstream: *upstream, useProxy: *useProxy, timeout: *timeout,
		suffix: *samples > 1 || adaptive || *more, manifest: &manifest, scores: scores, next: next, maxTokens: *maxTokens,
		stdout: stdout, stderr: stderr,
	}

	var stopReason string
	if adaptive {
		var stop sampling.Stop
		stop.TargetHalfWidth, stop.Margin, stop.FixedCases = *targetCI, *margin, *fixedCases
		for _, dir := range vs {
			ref, err := loadManifest(dir)
			if err != nil {
				return fail("-vs: %v", err)
			}
			if ref.Experiment != exp.Name {
				return fail("-vs: %s is a run of experiment %q, not %q", dir, ref.Experiment, exp.Name)
			}
			for _, c := range cases {
				if was, ok := ref.Setup[c.ID]; ok && was.Spec != "" && was.Spec != setup[c.ID].Spec {
					return fail("-vs: %s: case %q has different prompts or evaluators", dir, c.ID)
				}
			}
			stop.Refs = append(stop.Refs, ref.Scores())
		}
		need := 0
		for _, c := range cases {
			need += max(*pilot-len(scores[c.ID]), 0)
		}
		if need > *budget {
			return fail("-budget %d cannot cover the pilot (%d more samples: %d per case)", *budget, need, *pilot)
		}
		fmt.Fprintf(stdout, "run: harness %s, %d cases, adaptive: budget %d samples, pilot %d per case, traces in %s\n", h.Name(), len(cases), *budget, *pilot, outDir)
		stopReason = "budget spent"
		spent := 0
	pilotLoop:
		for _, c := range cases {
			for len(scores[c.ID]) < *pilot {
				if r.capped() {
					break pilotLoop
				}
				r.sample(c)
				spent++
			}
		}
		for spent < *budget {
			if r.capped() {
				stopReason = r.capText()
				break
			}
			if ok, why := stop.Met(ids, scores); ok {
				stopReason = why
				break
			}
			groups := make([][]float64, len(cases))
			for i, c := range cases {
				groups[i] = scores[c.ID]
			}
			r.sample(cases[sampling.Next(groups)])
			spent++
		}
		counts := make([]string, len(cases))
		for i, c := range cases {
			counts[i] = fmt.Sprintf("%s=%d", c.ID, len(scores[c.ID]))
		}
		fmt.Fprintf(stdout, "sampling: stopped after %d samples (%s); samples per case: %s\n", spent, stopReason, strings.Join(counts, " "))
	} else {
		fmt.Fprintf(stdout, "run: harness %s, %d cases x %d samples, traces in %s\n", h.Name(), len(cases), *samples, outDir)
	fixed:
		for _, c := range cases {
			for k := 0; k < *samples; k++ {
				if r.capped() {
					fmt.Fprintf(stdout, "sampling: stopped after %d of %d samples (%s)\n", r.total, len(cases)**samples, r.capText())
					break fixed
				}
				r.sample(c)
			}
		}
	}
	if r.maxTokens > 0 {
		fmt.Fprintf(stdout, "tokens: %d used by this invocation (cap %d)\n", r.tokens, r.maxTokens)
		if r.unknownTokens > 0 {
			fmt.Fprintf(stdout, "warning: %d samples reported no token usage and are not counted against -max-tokens (run with -proxy)\n", r.unknownTokens)
		}
	}

	for _, c := range manifest.Cases {
		manifest.Samples = max(manifest.Samples, c.Sample)
	}
	if werr := writeManifest(manifestPath, manifest); werr != nil {
		return fail("%v", werr)
	}
	fmt.Fprintf(stdout, "summary: %d/%d samples passed, %d failed, %d errors (%s)\n", r.total-r.failed-r.errored, r.total, r.failed, r.errored, manifest.Label)
	switch {
	case r.errored > 0:
		return ExitError
	case r.failed > 0:
		return ExitFail
	}
	return ExitOK
}

// runner executes samples of cases and records them in the manifest.
type runner struct {
	h        harness.Harness
	cfg      harness.Config
	expDir   string
	outDir   string
	upstream string
	useProxy bool
	timeout  time.Duration
	suffix   bool // number the files and names of every sample, even the first
	manifest *runlog.Manifest
	scores   map[string][]float64 // sample scores per case, kept current
	next     map[string]int       // last sample number per case
	stdout   io.Writer
	stderr   io.Writer

	maxTokens     int64 // 0: no cap
	tokens        int64 // used by the samples of this invocation
	unknownTokens int   // samples whose usage could not be read

	total, failed, errored int
}

// capped reports whether the token cap stops new samples.
func (r *runner) capped() bool { return r.maxTokens > 0 && r.tokens >= r.maxTokens }

func (r *runner) capText() string {
	return fmt.Sprintf("token cap reached: %d of %d", r.tokens, r.maxTokens)
}

// addTokens counts a sample's usage: the trace's when it finished, else the
// sum of the API responses the proxy captured.
func (r *runner) addTokens(res task.Result, m *metrics.Metrics) {
	if m != nil && m.Tokens != nil {
		r.tokens += m.Tokens.Total
		return
	}
	var n int64
	found := false
	for _, rec := range res.Requests {
		if rec.Usage != nil {
			n += rec.Usage.Total()
			found = true
		}
	}
	if found {
		r.tokens += n
		return
	}
	r.unknownTokens++
}

// sample runs c once more and records the outcome.
func (r *runner) sample(c experiment.Case) {
	r.total++
	r.next[c.ID]++
	k := r.next[c.ID]
	prompt, variant := c.PromptFor(k)
	spec := task.Spec{CaseID: c.ID, Prompt: prompt, Template: templateDir(r.expDir, c.Workdir)}
	if r.useProxy {
		spec.Upstream = r.upstream
	}
	name, display := fileName(c.ID), c.ID
	if r.suffix {
		name += "." + strconv.Itoa(k)
		display = fmt.Sprintf("%s#%d", c.ID, k)
	}
	entry := runlog.Case{ID: c.ID, Sample: k, Variant: variant}
	defer func() {
		r.manifest.Cases = append(r.manifest.Cases, entry)
		r.scores[c.ID] = append(r.scores[c.ID], entry.Score())
	}()

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	res, err := task.Run(ctx, r.h, r.cfg, spec, task.ExecOS)
	cancel()
	entry.DurationMs = float64(res.Duration.Microseconds()) / 1000

	base := filepath.Join(r.outDir, name)
	if len(res.Raw) > 0 {
		if werr := os.WriteFile(base+".raw.jsonl", res.Raw, 0o644); werr != nil {
			fmt.Fprintf(r.stderr, "flare: run: %v\n", werr)
		} else {
			entry.Raw = name + ".raw.jsonl"
		}
	}
	if len(res.Requests) > 0 {
		if werr := writeRequests(base+".requests.jsonl", res.Requests); werr != nil {
			fmt.Fprintf(r.stderr, "flare: run: %v\n", werr)
		} else {
			entry.Requests = name + ".requests.jsonl"
		}
	}
	if err != nil {
		r.addTokens(res, nil)
		r.errored++
		entry.Status, entry.Error = runlog.StatusError, err.Error()
		fmt.Fprintf(r.stdout, "case %s: ERROR %v\n", display, err)
		return
	}
	m := metrics.Compute(res.Trace)
	r.addTokens(res, &m)
	if werr := writeTrace(base+".trace.json", res.Trace); werr != nil {
		fmt.Fprintf(r.stderr, "flare: run: %v\n", werr)
		r.errored++
		entry.Status, entry.Error = runlog.StatusError, werr.Error()
		return
	}
	entry.Trace = name + ".trace.json"

	cr := c.Evaluate(res.Trace)
	entry.Results = cr.Results
	entry.Status = runlog.StatusPass
	if !cr.Passed {
		entry.Status = runlog.StatusFail
		r.failed++
	}
	cr.CaseID = display
	printCase(r.stdout, cr, runSuffix(res))
	fmt.Fprintf(r.stdout, "  metrics: %s\n", metricsLine(m))
	if werr := writeJSON(base+".metrics.json", m); werr != nil {
		fmt.Fprintf(r.stderr, "flare: run: %v\n", werr)
	} else {
		entry.Metrics = name + ".metrics.json"
	}
}

// templateDir resolves a case's workdir template against the experiment's
// directory; empty stays empty.
func templateDir(expDir, workdir string) string {
	if workdir != "" && !filepath.IsAbs(workdir) {
		return filepath.Join(expDir, workdir)
	}
	return workdir
}

// loadManifest reads the run.json of a run directory.
func loadManifest(dir string) (runlog.Manifest, error) {
	f, err := os.Open(filepath.Join(dir, "run.json"))
	if err != nil {
		return runlog.Manifest{}, fmt.Errorf("%s: %w (is it a `flare run` output directory?)", dir, err)
	}
	defer f.Close()
	m, err := runlog.Load(f)
	if err != nil {
		return runlog.Manifest{}, fmt.Errorf("%s: %w", dir, err)
	}
	return m, nil
}

// sameConfiguration checks that a run being continued used the configuration
// now requested: mixing samples of different configurations would make the
// scores meaningless.
func sameConfiguration(prev, now runlog.Manifest) error {
	var diff []string
	check := func(name string, a, b any) {
		if fmt.Sprint(a) != fmt.Sprint(b) {
			diff = append(diff, fmt.Sprintf("%s was %v, now %v", name, a, b))
		}
	}
	check("experiment", prev.Experiment, now.Experiment)
	check("label", prev.Label, now.Label)
	check("harness", prev.Harness, now.Harness)
	check("model", prev.Model, now.Model)
	check("effort", prev.Effort, now.Effort)
	check("auto-approve", prev.AutoApprove, now.AutoApprove)
	check("args", prev.Args, now.Args)
	check("proxy", prev.Proxy, now.Proxy)
	if len(diff) > 0 {
		return fmt.Errorf("the run differs from the one being continued (%s)", strings.Join(diff, "; "))
	}
	return nil
}

// defaultLabel names a configuration after what distinguishes it.
func defaultLabel(harness, model, effort string, extra []string) string {
	label := harness
	switch {
	case model != "" && effort != "":
		label += " " + model + "/" + effort
	case model != "":
		label += " " + model
	case effort != "":
		label += " default/" + effort
	}
	if len(extra) > 0 {
		label += " +" + strings.Join(extra, " ")
	}
	return label
}

func writeManifest(path string, m runlog.Manifest) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := m.Write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// runSuffix describes a finished run: wall time and, when captured, the API
// requests and the time spent waiting on them.
func runSuffix(res task.Result) string {
	s := fmt.Sprintf(" in %s", res.Duration.Round(100*time.Millisecond))
	if n := len(res.Requests); n > 0 {
		var api float64
		for _, r := range res.Requests {
			api += r.DurationMs
		}
		s += fmt.Sprintf(", %d requests (%s in the API)", n, (time.Duration(api * float64(time.Millisecond))).Round(100*time.Millisecond))
	}
	return s
}

func writeRequests(path string, recs []proxy.Record) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, r := range recs {
		if err := enc.Encode(r); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

// fileName makes a case id safe to use as a file name.
func fileName(id string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '_'
		}
		return r
	}, id)
}

func writeJSON(path string, v any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeTrace(path string, t trace.Trace) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := encodeTrace(f, t); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func encodeTrace(w io.Writer, t trace.Trace) error {
	if t.Steps == nil {
		t.Steps = []trace.Step{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(t)
}

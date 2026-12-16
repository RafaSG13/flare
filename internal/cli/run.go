package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/experiment"
	"github.com/RafaSG13/flare/internal/harness"
	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/proxy"
	"github.com/RafaSG13/flare/internal/runlog"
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
	samples := fs.Int("n", 1, "runs per case; more than one gives pass rates instead of a single draw")
	label := fs.String("label", "", "name of this configuration in reports (default: harness, model and effort)")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if *samples < 1 {
		fmt.Fprintln(stderr, "flare: run: -n must be >= 1")
		return ExitError
	}
	if *harnessName == "" {
		fmt.Fprintln(stderr, "flare: run: -harness is required")
		return ExitError
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "flare: run: want 1 experiment file")
		return ExitError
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

	cases := exp.Cases
	if *caseID != "" {
		c, ok := exp.Case(*caseID)
		if !ok {
			fmt.Fprintf(stderr, "flare: run: experiment %q has no case %q\n", exp.Name, *caseID)
			return ExitError
		}
		cases = []experiment.Case{c}
	}

	outDir := *out
	if outDir == "" {
		outDir = filepath.Join(".flare", "runs", time.Now().Format("20060102-150405")+"-"+h.Name())
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "flare: run: %v\n", err)
		return ExitError
	}

	cfg := harness.Config{Model: *model, Effort: *effort, AutoApprove: *autoApprove, Bin: *bin, ExtraArgs: extra}
	fmt.Fprintf(stdout, "run: harness %s, %d cases x %d samples, traces in %s\n", h.Name(), len(cases), *samples, outDir)

	manifest := runlog.Manifest{
		Schema: runlog.SchemaV1, Experiment: exp.Name, Label: *label, Harness: h.Name(), Model: *model, Effort: *effort,
		AutoApprove: *autoApprove, Args: extra, Proxy: *useProxy, Started: time.Now().UTC(), Samples: *samples,
	}
	if manifest.Label == "" {
		manifest.Label = defaultLabel(h.Name(), *model, *effort, extra)
	}

	failed, errored, total := 0, 0, 0
	for _, c := range cases {
		template := c.Workdir
		if template != "" && !filepath.IsAbs(template) {
			template = filepath.Join(filepath.Dir(expPath), template)
		}
		spec := task.Spec{CaseID: c.ID, Prompt: c.Prompt, Template: template}
		if *useProxy {
			spec.Upstream = *upstream
		}
		for k := 1; k <= *samples; k++ {
			total++
			name := fileName(c.ID)
			display := c.ID
			if *samples > 1 {
				name += "." + strconv.Itoa(k)
				display = fmt.Sprintf("%s#%d", c.ID, k)
			}
			entry := runlog.Case{ID: c.ID, Sample: k}

			ctx, cancel := context.WithTimeout(context.Background(), *timeout)
			res, err := task.Run(ctx, h, cfg, spec, task.ExecOS)
			cancel()
			entry.DurationMs = float64(res.Duration.Microseconds()) / 1000

			base := filepath.Join(outDir, name)
			if len(res.Raw) > 0 {
				if werr := os.WriteFile(base+".raw.jsonl", res.Raw, 0o644); werr != nil {
					fmt.Fprintf(stderr, "flare: run: %v\n", werr)
				} else {
					entry.Raw = name + ".raw.jsonl"
				}
			}
			if len(res.Requests) > 0 {
				if werr := writeRequests(base+".requests.jsonl", res.Requests); werr != nil {
					fmt.Fprintf(stderr, "flare: run: %v\n", werr)
				} else {
					entry.Requests = name + ".requests.jsonl"
				}
			}
			if err != nil {
				errored++
				entry.Status, entry.Error = runlog.StatusError, err.Error()
				manifest.Cases = append(manifest.Cases, entry)
				fmt.Fprintf(stdout, "case %s: ERROR %v\n", display, err)
				continue
			}
			if werr := writeTrace(base+".trace.json", res.Trace); werr != nil {
				fmt.Fprintf(stderr, "flare: run: %v\n", werr)
				errored++
				entry.Status, entry.Error = runlog.StatusError, werr.Error()
				manifest.Cases = append(manifest.Cases, entry)
				continue
			}
			entry.Trace = name + ".trace.json"

			cr := c.Evaluate(res.Trace)
			entry.Results = cr.Results
			entry.Status = runlog.StatusPass
			if !cr.Passed {
				entry.Status = runlog.StatusFail
				failed++
			}
			cr.CaseID = display
			printCase(stdout, cr, runSuffix(res))
			m := metrics.Compute(res.Trace)
			fmt.Fprintf(stdout, "  metrics: %s\n", metricsLine(m))
			if werr := writeJSON(base+".metrics.json", m); werr != nil {
				fmt.Fprintf(stderr, "flare: run: %v\n", werr)
			} else {
				entry.Metrics = name + ".metrics.json"
			}
			manifest.Cases = append(manifest.Cases, entry)
		}
	}

	if werr := writeManifest(filepath.Join(outDir, "run.json"), manifest); werr != nil {
		fmt.Fprintf(stderr, "flare: run: %v\n", werr)
		return ExitError
	}
	fmt.Fprintf(stdout, "summary: %d/%d samples passed, %d failed, %d errors (%s)\n", total-failed-errored, total, failed, errored, manifest.Label)
	switch {
	case errored > 0:
		return ExitError
	case failed > 0:
		return ExitFail
	}
	return ExitOK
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

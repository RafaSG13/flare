package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/RafaSG13/flare/internal/metrics"
	"github.com/RafaSG13/flare/internal/report"
	"github.com/RafaSG13/flare/internal/runlog"
)

func runReport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, markdown or json")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "flare: report: want at least 1 run directory")
		return ExitError
	}
	if *format != "text" && *format != "markdown" && *format != "json" {
		fmt.Fprintf(stderr, "flare: report: unknown format %q (want text, markdown or json)\n", *format)
		return ExitError
	}

	cfgs := make([]report.Config, 0, fs.NArg())
	for _, dir := range fs.Args() {
		cfg, err := loadRun(dir)
		if err != nil {
			fmt.Fprintf(stderr, "flare: %v\n", err)
			return ExitError
		}
		cfgs = append(cfgs, cfg)
	}
	rep, err := report.Build(cfgs)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}

	switch *format {
	case "markdown":
		err = rep.WriteMarkdown(stdout)
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(rep)
	default:
		err = rep.WriteText(stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "flare: report: %v\n", err)
		return ExitError
	}
	return ExitOK
}

// loadRun reads a run directory: its manifest and the metrics of every sample
// that left a trace.
func loadRun(dir string) (report.Config, error) {
	f, err := os.Open(filepath.Join(dir, "run.json"))
	if err != nil {
		return report.Config{}, fmt.Errorf("report: %s: %w (is it a `flare run` output directory?)", dir, err)
	}
	m, err := runlog.Load(f)
	f.Close()
	if err != nil {
		return report.Config{}, fmt.Errorf("%s: %w", dir, err)
	}

	cfg := report.Config{Manifest: m}
	for _, c := range m.Cases {
		s := report.Sample{Case: c}
		if c.Trace != "" {
			tr, err := loadTrace(filepath.Join(dir, c.Trace))
			if err != nil {
				return report.Config{}, fmt.Errorf("report: %s: case %s sample %d: %w", dir, c.ID, c.Sample, err)
			}
			mt := metrics.Compute(tr)
			s.Metrics = &mt
		}
		cfg.Samples = append(cfg.Samples, s)
	}
	return cfg, nil
}

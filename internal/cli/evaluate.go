package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/RafaSG13/flare/internal/experiment"
	"github.com/RafaSG13/flare/internal/trace"
)

func runEvaluate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tracePath := fs.String("trace", "", "trace file to evaluate (required)")
	caseID := fs.String("case", "", "case id (default: case_id of the trace)")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if *tracePath == "" {
		fmt.Fprintln(stderr, "flare: evaluate: -trace is required")
		return ExitError
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "flare: evaluate: want 1 experiment file")
		return ExitError
	}

	exp, err := loadExperiment(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	tr, err := loadTrace(*tracePath)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}

	id := *caseID
	if id == "" {
		id = tr.CaseID
	}
	if id == "" {
		fmt.Fprintln(stderr, "flare: evaluate: no case id: pass -case or set case_id in the trace")
		return ExitError
	}
	c, ok := exp.Case(id)
	if !ok {
		fmt.Fprintf(stderr, "flare: evaluate: experiment %q has no case %q\n", exp.Name, id)
		return ExitError
	}

	res := c.Evaluate(tr)
	printCase(stdout, res, "")
	if !res.Passed {
		return ExitFail
	}
	return ExitOK
}

// printCase renders one case result; suffix is appended to the header line.
func printCase(w io.Writer, res experiment.CaseResult, suffix string) {
	passed := 0
	for _, r := range res.Results {
		if r.Passed {
			passed++
		}
	}
	fmt.Fprintf(w, "case %s: %s (%d/%d passed, score %.2f)%s\n", res.CaseID, status(res.Passed), passed, len(res.Results), res.Score, suffix)
	for _, r := range res.Results {
		fmt.Fprintf(w, "  %-4s  %-16s  %s\n", status(r.Passed), r.Name, r.Detail)
	}
}

func status(passed bool) string {
	if passed {
		return "PASS"
	}
	return "FAIL"
}

func loadTrace(path string) (trace.Trace, error) {
	f, err := os.Open(path)
	if err != nil {
		return trace.Trace{}, err
	}
	defer f.Close()
	return trace.Load(f)
}

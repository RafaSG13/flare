package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/RafaSG13/flare/internal/experiment"
)

func runValidate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "flare: validate: want 1 experiment file")
		return ExitError
	}

	exp, err := loadExperiment(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}

	evaluators := 0
	for _, c := range exp.Cases {
		evaluators += len(c.Evaluators)
	}
	fmt.Fprintf(stdout, "ok: experiment %q: %d cases, %d evaluators\n", exp.Name, len(exp.Cases), evaluators)
	return ExitOK
}

func loadExperiment(path string) (experiment.Experiment, error) {
	f, err := os.Open(path)
	if err != nil {
		return experiment.Experiment{}, err
	}
	defer f.Close()
	return experiment.Load(f)
}

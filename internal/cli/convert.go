package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/RafaSG13/flare/internal/harness"
)

func runConvert(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	harnessName := fs.String("harness", "", "harness that produced the stream: "+strings.Join(harness.Names(), ", ")+" (required)")
	caseID := fs.String("case", "", "case_id to set in the trace")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if *harnessName == "" {
		fmt.Fprintln(stderr, "flare: convert: -harness is required")
		return ExitError
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "flare: convert: want 1 raw stream file")
		return ExitError
	}
	h, err := harness.Get(*harnessName)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	defer f.Close()
	tr, err := h.Parse(f)
	if err != nil {
		fmt.Fprintf(stderr, "flare: %v\n", err)
		return ExitError
	}
	tr.CaseID = *caseID
	if err := encodeTrace(stdout, tr); err != nil {
		fmt.Fprintf(stderr, "flare: convert: %v\n", err)
		return ExitError
	}
	return ExitOK
}

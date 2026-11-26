package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/RafaSG13/flare/internal/compare"
	"github.com/RafaSG13/flare/internal/store"
)

// runCompare implements `flare compare <runA> <runB>`: it loads both runs from
// .flare/, compares B (head) against A (base) and prints the report as a table
// or, with --format json, as indented JSON.
func runCompare(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)

	threshold := fs.Float64("threshold", compare.DefaultThreshold, "percentage change above which a difference is not noise")
	format := fs.String("format", "text", "output format: text or json")

	if err := fs.Parse(args); err != nil {
		return ExitError
	}
	if *threshold <= 0 {
		fmt.Fprintf(stderr, "flare compare: threshold must be greater than 0, got %g\n", *threshold)
		return ExitError
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "flare compare: unsupported format %q\n", *format)
		return ExitError
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "usage: flare compare [--threshold pct] [--format text|json] <runA> <runB>")
		return ExitError
	}

	disk := store.NewDisk(".")

	base, err := disk.Get(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "flare compare: %v\n", err)
		return ExitError
	}
	head, err := disk.Get(fs.Arg(1))
	if err != nil {
		fmt.Fprintf(stderr, "flare compare: %v\n", err)
		return ExitError
	}

	report := compare.Compare(base, head, compare.Options{Threshold: *threshold})

	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "flare compare: %v\n", err)
			return ExitError
		}
		if report.HasRegression {
			return ExitRegression
		}
		return ExitOK
	}

	writeTable(stdout, report)

	if report.HasRegression {
		return ExitRegression
	}

	return ExitOK
}

package cli

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/RafaSG13/flare/internal/store"
)

// runImport implements `flare import`: it reads benchmark output from stdin,
// converts it to a model.Run, stores it under .flare/ and prints the run ID.
func runImport(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)

	format := fs.String("format", "gobench", "input format (gobench, lighthouse)")
	label := fs.String("label", "", "free-text label for the run")

	if err := fs.Parse(args); err != nil {
		return ExitError
	}

	reg := newImporters()
	imp, err := reg.Get(*format)
	if err != nil {
		fmt.Fprintf(stderr, "flare import: %v\n", err)
		return ExitError
	}

	run, err := imp.Import(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "flare import: %v\n", err)
		return ExitError
	}

	// Keep the date set by the importer (e.g. a report's fetch time).
	date := run.Meta.Date
	run.Meta = store.CollectMeta(*label, time.Now())
	if !date.IsZero() {
		run.Meta.Date = date
	}

	id, err := store.NewDisk(".").Save(run)
	if err != nil {
		fmt.Fprintf(stderr, "flare import: %v\n", err)
		return ExitError
	}

	fmt.Fprintln(stdout, id)
	return ExitOK
}

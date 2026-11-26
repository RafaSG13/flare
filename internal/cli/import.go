package cli

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/RafaSG13/flare/internal/importer/gobench"
	"github.com/RafaSG13/flare/internal/store"
)

// runImport implements `flare import`: it reads benchmark output from stdin,
// converts it to a model.Run, stores it under .flare/ and prints the run ID.
func runImport(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)

	format := fs.String("format", "gobench", "input format")
	label := fs.String("label", "", "free-text label for the run")

	if err := fs.Parse(args); err != nil {
		return ExitError
	}

	if *format != "gobench" {
		fmt.Fprintf(stderr, "flare import: unsupported format %q\n", *format)
		return ExitError
	}

	run, err := gobench.Parse(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "flare import: %v\n", err)
		return ExitError
	}

	run.Meta = store.CollectMeta(*label, time.Now())

	id, err := store.NewDisk(".").Save(run)
	if err != nil {
		fmt.Fprintf(stderr, "flare import: %v\n", err)
		return ExitError
	}

	fmt.Fprintln(stdout, id)
	return ExitOK
}

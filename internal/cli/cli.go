package cli

import (
	"flare/internal/store"
	"flare/internal/tui"
	"fmt"
	"io"
)

// Exit codes returned by Run and passed to os.Exit by main.
const (
	ExitOK         = 0
	ExitRegression = 1
	ExitError      = 2
)

const usage = `usage: flare <command> [flags]

commands:
  import    import benchmark results from stdin
  list      list stored runs, oldest first
  compare   compare two stored runs
`

// Run executes the subcommand named by args[0] and returns the process exit
// code. It never calls os.Exit; all I/O goes through the given streams.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitError
	}

	switch args[0] {
	case "import":
		return runImport(args[1:], stdin, stdout, stderr)
	case "list":
		return runList(args[1:], stdin, stdout, stderr)
	case "compare":
		return runCompare(args[1:], stdin, stdout, stderr)
	case "tui":
		err := tui.Run(store.NewDisk("."))
		if err != nil {
			fmt.Fprintf(stderr, "flare: error running TUI: %v\n", err)
			return ExitError
		}
		return ExitOK
	default:
		fmt.Fprintf(stderr, "flare: unknown command %q\n\n%s", args[0], usage)
		return ExitError
	}
}

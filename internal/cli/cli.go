package cli

import (
	"fmt"
	"github.com/RafaSG13/flare/internal/store"
	"github.com/RafaSG13/flare/internal/tui"
	"io"
	"runtime/debug"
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
  tui       explore runs interactively

flags:
  --version print the version
`

// Run executes the subcommand named by args[0] and returns the process exit
// code. It never calls os.Exit; all I/O goes through the given streams.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitError
	}

	if args[0] == "--version" {
		fmt.Fprintln(stdout, version())
		return ExitOK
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

// version returns the module version recorded by the Go toolchain: the tag
// for `go install ...@vX.Y.Z`, "(devel)" for local builds.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

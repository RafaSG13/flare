package cli

import (
	"fmt"
	"io"
	"runtime/debug"
)

// Exit codes returned by Run and passed to os.Exit by main.
const (
	ExitOK           = 0 // success; every evaluator passed; compare: adopt the candidate
	ExitFail         = 1 // at least one evaluator failed; compare: reject the candidate
	ExitError        = 2 // usage, I/O or validation error
	ExitInconclusive = 3 // compare: more samples are needed to decide
)

const usage = `usage: flare <command> [flags]

commands:
  validate  <experiment.json>                          check an experiment file
  evaluate  -trace <trace.json> [-case <id>] <experiment.json>
                                                     evaluate one trace against its case
  run       -harness <name> [flags] <experiment.json>  run every case through a harness
                                                     (claude-code, omp, pi), then evaluate;
                                                     -n N, -more or -budget B choose how many samples
  metrics   [-json] <trace.json>...                    tool calls, tokens, sizes and latencies of traces
  report    [-format text|markdown|json] <run-dir>...  compare run directories of one experiment
  convert   -harness <name> [-case <id>] <raw.jsonl>   convert a raw harness stream to a trace
  compare   [flags] <baseline-dir> <candidate-dir>     decide whether a candidate beats a baseline:
                                                     exit 0 adopt, 1 reject, 3 inconclusive
  skills    [-json] <skills-dir|trace.json>...          find duplicated and overlapping skills
                                                     (exit 1 when there are any)
  leak      [-json] <base-exp.json> <cand-exp.json>   find case answers or prompts copied into a candidate's workdir
                                                     (exit 1 when found)
  split     [-seed 1] [-validation 0.25] [-test 0.25] -out <new.json> <experiment.json>
                                                     tag the cases train, validation and test

flags:
  --version print the version
`

// Run executes the subcommand named by args[0] and returns the process exit
// code. It never calls os.Exit; all I/O goes through the given streams.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitError
	}

	switch args[0] {
	case "--version":
		fmt.Fprintln(stdout, version())
		return ExitOK
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "evaluate":
		return runEvaluate(args[1:], stdout, stderr)
	case "run":
		return runRun(args[1:], stdout, stderr)
	case "metrics":
		return runMetrics(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "convert":
		return runConvert(args[1:], stdout, stderr)
	case "compare":
		return runCompare(args[1:], stdout, stderr)
	case "skills":
		return runSkills(args[1:], stdout, stderr)
	case "leak":
		return runLeak(args[1:], stdout, stderr)
	case "split":
		return runSplit(args[1:], stdout, stderr)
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

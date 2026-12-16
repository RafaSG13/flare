<p align="center">
  <img src="assets/flare-logo.svg" alt="Flare" width="160">
</p>

# Flare

Flare evaluates and optimizes coding-agent harnesses: run an experiment of cases through a harness, capture its traces, measure them and report what to optimize.

## Pipeline

1. **Experiment**: cases plus evaluators (deterministic checks on the answer and assertions on the trace). *Implemented.*
2. **Task**: run a harness (Claude Code, omp, pi) with a given model, effort and temperature on each case.
3. **Traces**: tool calls, thinking, skills, latencies, normalized across harnesses.
4. **Metrics**: tool-call counts, tokens, failures per tool call, input/output size.
5. **Report**: compare configurations and show what to optimize.

See [ROADMAP.md](ROADMAP.md) for the iteration plan.

## Usage

```sh
make build

# check an experiment file
./bin/flare validate testdata/experiment/repo-qa.json
# ok: experiment "repo-qa": 2 cases, 8 evaluators

# evaluate one trace against its case (exit 1 if any evaluator fails)
./bin/flare evaluate -trace testdata/trace/go-version-fail.json testdata/experiment/repo-qa.json
# case go-version: FAIL (1/4 passed)
#   PASS  max_tool_calls    1 tool calls (max 10)
#   FAIL  no_tool_errors    1 tool errors (first: Bash)
#   FAIL  contains          output does not contain "1.27.4"
#   FAIL  read-go-mod       tool "Read" called 0 times (want >= 1)
```

Exit codes: `0` success, `1` an evaluator failed, `2` usage, I/O or validation error.

## Archived code

The previous benchmark-comparison version of Flare (a TUI for `go test -bench` results) is no longer in this repository. It remains in the git history before the commit "remove the benchmark-comparison Flare code".

# Repository Guidelines

## Project Overview
Flare is a Go CLI that evaluates and optimizes coding-agent harnesses (Claude Code, omp, pi). Pipeline: **Experiment** (cases + evaluators) → **Task** (run a harness with model/effort/temperature) → **Traces** (tool calls, thinking, skills, latencies) → **Metrics** → **Report**. It is built by iterations; see `ROADMAP.md`.

**Status: iteration 1 (Experiment).** Implemented: `internal/trace`, `internal/evaluator`, `internal/experiment`, `internal/cli` (`validate`, `evaluate`). Not implemented: Task, harness adapters, proxy, metrics, report. Do not assume they exist.

`TUI-Benchmarks-WIP/` is an archived nested module (the previous benchmark-comparison Flare); do not modify or import it.

## Architecture & Data Flow
Strict dependency direction, never reversed:

```
cmd/flare -> cli -> experiment -> evaluator -> trace
                 \-> trace
```

- `trace` imports nothing from the project; `evaluator` imports only `trace`; `experiment` imports `evaluator` and `trace`.
- `trace`, `evaluator` and `experiment` are pure: no file I/O, only `io.Reader`. File access lives in `cli`.
- `cli` holds parsing, I/O and rendering, no evaluation logic. `cmd/flare` only boots `cli`.

Flow: experiment JSON → `experiment.Load` (compiles evaluators) → `Case.Evaluate(trace)` → `CaseResult` rendered by `cli`.

## Schemas
- `flare.experiment/v1`: `{schema, name, description?, evaluators?[], cases[]{id, prompt, tags?, evaluators?[]}}`. Experiment-level evaluators apply to every case and run first. Unknown fields are rejected. Validation reports every violation at once (`errors.Join`); a JSON error stops early.
- `flare.trace/v1`: `{schema, case_id?, harness?, output, steps[]{kind: text|thinking|tool_call, text?, tool?{id?, name, input?, output?, is_error?, skill?}}}`. `ToolCall.Skill` is set by harness adapters so evaluators do not depend on the harness. Tool names are native to each harness (`Read` in Claude Code, `read` in omp/pi), not normalized. Future usage/latency data are new fields inside v1.

## Evaluator types
Common fields: `type`, `name` (optional; defaults to the type). Unknown fields are errors.
- Output: `exact`, `contains`, `not_contains` (`value`, `ignore_case`), `regex` (`pattern`), `yes_no` (`expected`: `yes`|`no`).
- Trace: `tool_called` (`tool`, `input_contains?`, `min` default 1, `max?`), `tool_not_called`, `tool_sequence` (`tools`, ordered subsequence), `skill_used` (`skill`), `max_tool_calls` (`max`), `no_tool_errors`.

New evaluator: add a struct embedding `base` with `init()` and `Evaluate`, and register it in `registry` in `internal/evaluator/evaluator.go`.

## Development Commands
```sh
make check   # vet + test -race + build (full gate; run before finishing)
make vet     # go vet ./...
make test    # go test -race ./...
make build   # go fmt ./... then go build -o bin/flare ./cmd/flare
make run     # go run ./cmd/flare
```
Run `go ...` from the repo root: nested modules (`TUI-Benchmarks-WIP/`) are excluded from `./...`.

## Code Conventions
- Standard Go naming and `go fmt`. Everything in English: code, comments, error messages.
- Every package has a `doc.go` stating its dependency rules; exported symbols have godoc starting with the symbol name.
- Errors: plain `error`, wrapped with `%w`, prefixed by package (`trace: ...`, `evaluator: <type>: ...`, `experiment: ...`, CLI prints `flare: ...`). On error return the zero value.
- CLI exit codes: `0` ok, `1` evaluator failed, `2` usage/I/O/validation error. Stdlib `flag`, one `FlagSet` per command.
- No third-party dependencies: the root `go.mod` has no `require`.

## Testing
- Stdlib `testing` only, table-driven, messages like `got X, want Y`; `t.Fatalf` for setup, `t.Errorf` for mismatches.
- Fixtures in root `testdata/` (`experiment/`, `trace/`), reached by relative path (e.g. `../../testdata/...`).
- Gate: `make check`.

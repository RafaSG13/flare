# Repository Guidelines

## Project Overview
Flare is a Go CLI that evaluates and optimizes coding-agent harnesses (Claude Code, omp, pi). Pipeline: **Experiment** (cases + evaluators) → **Task** (run a harness with model/effort/temperature) → **Traces** (tool calls, thinking, skills, latencies) → **Metrics** → **Report**. It is built by iterations; see `ROADMAP.md`.

**Status: iteration 6 (scores and sampling).** Implemented: `internal/trace`, `internal/evaluator`, `internal/experiment`, `internal/harness` (claude-code, omp, pi), `internal/proxy`, `internal/metrics`, `internal/runlog`, `internal/report`, `internal/task`, `internal/cli` (`validate`, `evaluate`, `run`, `convert`)., `internal/stats`, `internal/sampling`.

## Architecture & Data Flow
Strict dependency direction, never reversed:

```
cmd/flare -> cli -> task -> harness -> trace
                        \-> proxy -> trace
                 \-> experiment -> evaluator -> trace
```
`metrics` imports only `trace`; `runlog` imports `evaluator`; `stats` imports nothing from the project; `sampling` imports `stats`; `report` imports `runlog`, `metrics` and `stats`. `cli` also imports `harness`, `metrics`, `proxy`, `sampling`, `stats` and `trace` directly.

- `trace` imports nothing from the project; `evaluator` and `harness` import only `trace`; `experiment` imports `evaluator` and `trace`; `proxy` imports `trace`; `task` imports `harness`, `proxy` and `trace`.
- `trace`, `evaluator`, `experiment` and `harness` are pure: no file I/O, no processes, only `io.Reader`. `proxy` only opens a local listener and dials the upstream. `task` is the only package that starts processes and copies directories (process start sits behind `task.Exec`). File access for experiments and traces lives in `cli`.
- `cli` holds parsing, I/O and rendering, no evaluation logic. `cmd/flare` only boots `cli`.

Flow: experiment JSON → `experiment.Load` → `task.Run` (copy workdir, run `harness.Command`, `harness.Parse` the stdout) → `trace.Trace` → `Case.Evaluate` → `CaseResult` rendered by `cli`. `evaluate` skips the run and loads a saved trace.

## Capture proxy
`task.Run` with `Spec.Upstream` starts one `proxy.Proxy` per run (127.0.0.1, random port) and sets `harness.Config.BaseURL` to it. Harnesses route traffic through `Cmd.Env` (`ANTHROPIC_BASE_URL` for claude-code and omp) or `Cmd.Files` (pi: a `proxy.ts` extension calling `registerProvider(<provider>, {baseUrl})`, loaded with `-e $FLARE_HOME/proxy.ts`). `task` materializes `Cmd.Files` in a private dir and expands `$FLARE_HOME`.
- The proxy buffers the request body, strips `Accept-Encoding` (the transport negotiates gzip and hands over decoded bytes), streams the response with flushes, and records `ttfb_ms` (first response body byte) and `duration_ms`. Bodies are capped at `proxy.MaxBody`; byte counts are exact.
- `Authorization`, `X-Api-Key`, cookies are redacted in records. `trace.Trace.Requests` holds summaries only; raw bodies go to `<case>.requests.jsonl`.

## Metrics
`metrics.Compute(trace.Trace) Metrics` is pure and derives everything from the trace; sections without data are `nil` (unknown), never zero.
- Tokens: `Trace.Usage` (harness-reported total) wins; else the sum of `Request.Usage` (parsed by the proxy from Anthropic Messages responses: the last `message_delta` of a stream, else `message_start`); else unknown. claude-code's per-message `assistant` usage is a snapshot taken when the message starts and is NOT used: only the `result` event has final counts. omp/pi sum the per-message `usage` of `message_end`.
- `Usage.InputTokens` excludes cache reads/writes; `Total` sums all four counters.
- Latency stats (mean, p50, p95 nearest-rank, max) use `Request.DurationMs` / `TTFBMs`; failed requests are transport errors and status >= 400.

## Run manifest and report
`flare run` writes `run.json` (`flare.run/v1`, package `runlog`) into its output directory: configuration (`label`, harness, model, effort, args), `samples` (highest sample number), and per sample the status (`pass`/`fail`/`error`), evaluator results and relative file names. With `-n > 1` files are named `<case>.<k>.*`.
Scores: `evaluator.Score(results)` is the weighted fraction of passing evaluators, 0 if a required one failed (`Result.Weight` 0 counts as 1 for old manifests); `runlog.Case.Score()` is 0 for errored samples. `stats` gives bootstrap intervals (fixed seed, resampling inside each case, cases fixed) and `Judge` verdicts with `DefaultMargin` 0.03; it needs 2 samples per case. `sampling.Next` is the greedy Neyman allocation and `sampling.Stop` the early-stop rule used by `flare run -budget`. `flare run -more` continues a run (same configuration required, refuses otherwise); `Manifest.Samples` is the highest sample number of any case and cases may have different counts.
`report.Build([]report.Config)` is pure: it requires one experiment, compares only the cases every run has, ranks by (score, pass rate, fewer errors, fewer tokens, less time) with errored samples scoring 0, compares each configuration with the leader (`Comparisons`), and derives `Finding`s with fixed thresholds (constants in `internal/report/findings.go`, each message quotes its evidence). `cli` loads the directories (manifest + traces -> metrics) and picks the format. Add a finding by adding a function in `findings.go` and calling it from `findings()`.

## Harness adapters
`harness.Harness` = `Name`, `Command(cfg, prompt)`, `Parse(io.Reader)`. Registry in `internal/harness/harness.go`.
- `claude-code`: `claude -p --output-format stream-json --verbose`; reads `assistant`/`user`/`result` events, skips sub-agent events (`parent_tool_use_id`), skill = `Skill` tool `input.skill`.
- `omp`, `pi`: `-p --mode json --no-session`; one shared parser (`piwire.go`) over `message_end` events; skill = `read` of `skill://<name>` or `<dir>/SKILL.md`. pi rejects `--` before the prompt; the others need it.
- Adapters ignore unknown events and fail on a missing terminal event (`result` / `agent_end`) or an error stop reason.
- Fixtures in `testdata/raw/`: claude-code and omp are real, sanitized captures; `pi/skill.jsonl` is hand-written from pi's documented types (no pi credentials were available).

## Schemas
- `flare.experiment/v1`: `{schema, name, description?, workdir?, evaluators?[], cases[]{id, prompt, tags?, workdir?, evaluators?[]}}`. `workdir` is a template directory (relative to the experiment file); a case value overrides the experiment value. Experiment-level evaluators apply to every case and run first. Unknown fields are rejected. Validation reports every violation at once (`errors.Join`); a JSON error stops early.
- `flare.trace/v1`: `{schema, case_id?, harness?, output, steps[]{kind: text|thinking|tool_call, text?, tool?{id?, name, input?, output?, is_error?, skill?}}}`. `ToolCall.Skill` is set by harness adapters so evaluators do not depend on the harness. Tool names are native to each harness (`Read` in Claude Code, `read` in omp/pi), not normalized. Future usage/latency data are new fields inside v1.

## Evaluator types
Common fields: `type`, `name` (optional; defaults to the type), `weight` (> 0, default 1) and `required` (a failure sets the sample score to 0). Unknown fields are errors.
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

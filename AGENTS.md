# Repository Guidelines

## Project Overview
Flare is a Go CLI/TUI that imports benchmark results from other tools (first: `go test -bench`), stores history locally in `.flare/`, and compares runs to detect regressions. It does not run benchmarks, has no cloud dependency, and works from the terminal. It is also a learning project: work is tracked as GitHub Projects cards (milestones M0–M8 in `ROADMAP.md`). README/ROADMAP are in Spanish.

**Status: early bootstrap.** Implemented: `internal/model`, `internal/importer/gobench`. Stubs (only `doc.go`): `cmd/flare` (`func main() {}`), `internal/cli`, `internal/compare`, `internal/store`, `internal/tui`. Do not assume stubbed APIs exist; roadmap names (`compare.Compare(base, head, opts) Report`, store `Save/List/Get`) are plans only.

## Architecture & Data Flow
Strict dependency direction, never reversed:

```
cli / tui  ->  compare, store, importer  ->  model
```

- **Flare JSON** (`model.Run`, schema `flare/v1`) is the only schema store/compare/cli/tui know. Each importer translates its source format into it.
- `compare` is the product core: pure functions, **no I/O**, must not import `cli` or `tui`. `cli`/`tui` contain no comparison logic.
- `store` must not depend on `compare`, `cli`, `tui`.
- `importer/<format>` sub-packages each depend only on `model`.
- `cmd/flare` only boots `cli`.

Planned flow: stdin bench text -> `flare import --format gobench` -> `gobench.Parse` -> `model.Run` -> `store` (JSON in `.flare/`) -> `compare` -> report rendered by `cli` or `tui`. Only `Parse` exists today.

## Key Directories
- `cmd/flare` — binary entry point.
- `internal/model` — `Run{Schema, Benchmarks}` > `Benchmark{Name, Samples}` > `Sample{Iterations, Metrics}` > `Metric{Name, Unit, Value}`; consts `SchemaV1="flare/v1"`, `MetricNsPerOp="ns/op"`, `MetricBytesPerOp="B/op"`, `MetricAllocsPerOp="allocs/op"`.
- `internal/importer`, `internal/importer/gobench` — format adapters.
- `internal/store`, `internal/compare`, `internal/cli`, `internal/tui` — stubs, see boundaries above.
- `testdata/gobench/sample.txt` — real `go test -bench -benchmem` output fixture (repo root, shared).
- `assets/` — README logo.

## Development Commands
```sh
make check   # vet + test + build (full gate; run before finishing)
make vet     # go vet ./...
make test    # go test -race ./...
make build   # go fmt ./... then go build -o bin/flare ./cmd/flare
make run     # go run ./cmd/flare
go test -race ./internal/importer/gobench   # single package
```
No linter or CI config exists. `make build` reformats sources as a side effect; `vet`/`test` do not, so run `go fmt ./...` yourself otherwise.

## Code Conventions & Common Patterns
- Standard Go naming and `go fmt`. Metric constants use the `Metric*` prefix.
- Every package has a `doc.go` with `// Package x ...`; exported symbols have godoc starting with the symbol name. New packages need a `doc.go` stating their dependency rules.
- **Language:** error messages are Spanish; code/doc comments are English.
- **Errors:** plain `error` returns, wrapped with `%w`, prefixed by package name: `fmt.Errorf("gobench: línea %d: %w", n, err)`, `errors.New("gobench: no hay líneas de benchmark")`. On error return the zero value (`model.Run{}`).
- **Parsers** take `io.Reader` and are pure/synchronous (`gobench.Parse(r io.Reader) (model.Run, error)`; `bufio.Scanner`, benchmarks grouped by name in first-appearance order, `-N` GOMAXPROCS suffix trimmed).
- JSON field names are lowercase (`schema`, `benchmarks`, `name`, `samples`, `iterations`, `metrics`, `unit` (omitempty), `value`). Renaming them breaks `ExampleRun` and the schema; schema changes need a new version const.
- Async/concurrency, DI, global state: none yet. Planned: store behind an interface for testability, `Importer` interface + format registry (M7), stdlib `flag` before considering cobra (M4). State lives only in `.flare/` (gitignored).
- Prefer stdlib; adding any third-party dependency (e.g. Bubble Tea/lipgloss for the TUI) is a notable change.

## Important Files
- `go.mod` — `module flare`, `go 1.27.4`, no `require`.
- `Makefile` — canonical commands.
- `internal/model/model.go` — schema everything depends on.
- `internal/importer/gobench/gobench.go` — reference for parser, error, and doc style.
- `README.md` (architecture table, workflow), `ROADMAP.md` (milestones, exit criteria, ordering: M3 after M1+M2, M5 after M4).
- `example.txt` — stray pasted `go test -v` output, not an input; ignore it.

## Runtime/Tooling Preferences
Go toolchain only (`go 1.27.4` per `go.mod`; unverified that it is installed), Make for tasks, no package manager beyond Go modules. `-race` may require cgo/C toolchain. Build output in `bin/` (gitignored with `dist/`, `*.test`, `*.out`, `.flare/`).

## Testing & QA
- Stdlib `testing` only, no testify. Use `t.Fatalf` for setup failures, `t.Errorf` for mismatches, messages like `"got X, want Y"`; `t.Cleanup` for resources.
- Existing tests are straight-line; roadmap calls for table-driven tests, golden files in `testdata/`, `t.TempDir()` for store tests, property/edge-case tests for compare, tested `Update` for the TUI, and an end-to-end binary test (exit code 1 on regression).
- Fixtures live in root `testdata/`, reached by relative path (e.g. `../../../testdata/gobench/sample.txt` from `internal/importer/gobench`).
- `Example` functions with `// Output:` (e.g. `internal/model/example_test.go`, package `model_test`) run as tests and act as inline goldens.
- No coverage threshold or CI; the gate is `make check` (includes `-race`).
- Learning-project workflow (inferred from README): the user implements cards; assistants should review and guide rather than implement unrequested.

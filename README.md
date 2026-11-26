<p align="center"><img src="assets/flare-logo.svg" alt="Flare" width="100%"></p>

<p align="center">
  Import benchmark results, keep their history on your machine, and catch regressions from the terminal.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#tui">TUI</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="ROADMAP.md">Roadmap</a> ·
  <a href="https://github.com/RafaSG13/flare/issues">Issues</a> ·
  <a href="https://github.com/users/RafaSG13/projects/7">Board</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/TUI-Bubble%20Tea%20v2-0891b2?style=for-the-badge" alt="TUI: Bubble Tea v2">
  <img src="https://img.shields.io/badge/storage-local%20.flare%2F-0ea5e9?style=for-the-badge" alt="Storage: local .flare/ directory">
  <img src="https://img.shields.io/badge/cloud-none-075985?style=for-the-badge" alt="Cloud: none">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-2ea44f?style=for-the-badge" alt="License: MIT"></a>
</p>

**Flare does not run benchmarks. It imports what your tools already measure, stores every run locally, and tells you what got worse.**

Importers translate each source format into Flare JSON (`flare/v1`); the store, the compare engine, the CLI and the TUI only know that schema. The compare engine is pure and is the core of the product; the CLI and the TUI are two views of it.

<p align="center"><img src="docs/tui/snapshots/03-compare-delta.png" alt="flare tui comparing two runs: benchmark table with change and verdict on the left, delta chart on the right" width="100%"></p>

<table>
  <tr><td><b>Imports, never runs</b></td><td><code>go test -bench -benchmem</code> (default) and Lighthouse JSON via <code>--format</code>.</td></tr>
  <tr><td><b>Local history</b></td><td>One JSON file per run in <code>.flare/runs/</code>, with git commit, date, label and host.</td></tr>
  <tr><td><b>Comparison engine</b></td><td>Median of N samples, Δ% per metric (<code>ns/op</code>, <code>B/op</code>, <code>allocs/op</code>), configurable noise threshold (default 5 %).</td></tr>
  <tr><td><b>CI-ready</b></td><td>Exit code <code>1</code> on regression, <code>2</code> on error; <code>--format json</code>.</td></tr>
  <tr><td><b>Interactive TUI</b></td><td>Mark two runs, compare them with <code>delta</code>, <code>distribution</code> and <code>trend</code> charts, sort worst first, filter by name.</td></tr>
  <tr><td><b>Trends and history</b></td><td>Every benchmark across every run; per-benchmark history with its biggest step.</td></tr>
  <tr><td><b>Extensible</b></td><td><code>importer.Importer</code> interface plus a format registry; a new format touches nothing else.</td></tr>
  <tr><td><b>Configurable</b></td><td>Theme, default chart, metric and threshold in <code>.flare/config.json</code>.</td></tr>
</table>

<p align="center"><img src="assets/workflow.svg" alt="Flare workflow: benchmark output from go test -bench or Lighthouse is piped into flare import, stored as Flare JSON runs in .flare/runs, compared by the compare engine, and shown as a text or JSON table with a CI exit code, or explored in the TUI." width="100%"></p>

---

## Installation

```sh
go install github.com/RafaSG13/flare/cmd/flare@latest
flare --version
```

`flare --version` prints `(devel)` until a tag exists; tagging is on the roadmap.

### Requirements

| | |
|---|---|
| Go | `1.27.4` (from `go.mod`) |
| Terminal | 80x24 minimum for the TUI, truecolor recommended |
| Dependencies | Bubble Tea v2, Bubbles v2, Lip Gloss v2, ntcharts v2 (TUI only) |
| Platforms | Any OS supported by Go |

## Quick start

Flare does not run benchmarks: it imports their output.

```sh
# 1. Measure before the change and import it
go test -bench . -benchmem -count=5 ./... | flare import --label before

# 2. Change the code, measure again and import
go test -bench . -benchmem -count=5 ./... | flare import --label after

# 3. List stored runs (IDs, oldest first)
flare list

# 4. Compare base and head
flare compare <before> <after>
```

Example output (default threshold 5 %, change it with `--threshold`); the verdict is the worst across the benchmark's metrics:

```
BENCHMARK            METRIC     BASE    HEAD    DELTA   VERDICT
BenchmarkCompact     ns/op      815900  820300  +0.5%   noise
BenchmarkCompact     B/op       262144  262144  +0.0%   
BenchmarkCompact     allocs/op  40      40      +0.0%   
BenchmarkDecodeJSON  ns/op      3281    3270    -0.3%   noise
BenchmarkDecodeJSON  B/op       1104    1104    +0.0%   
BenchmarkDecodeJSON  allocs/op  21      21      +0.0%   
BenchmarkDelete      ns/op      206.3   207.1   +0.4%   noise
BenchmarkDelete      B/op       32      32      +0.0%   
BenchmarkDelete      allocs/op  1       1       +0.0%   
BenchmarkEncodeJSON  ns/op      1852    1846    -0.3%   noise
BenchmarkEncodeJSON  B/op       512     512     +0.0%   
BenchmarkEncodeJSON  allocs/op  6       6       +0.0%   
BenchmarkGet         ns/op      49.1    56.9    +15.9%  regression
BenchmarkGet         B/op       0       0       +0.0%   
BenchmarkGet         allocs/op  0       0       +0.0%   
BenchmarkPut         ns/op      320.5   315.2   -1.7%   noise
BenchmarkPut         B/op       112     112     +0.0%   
BenchmarkPut         allocs/op  3       3       +0.0%   
BenchmarkScan/100    ns/op      4155    4614    +11.0%  regression
BenchmarkScan/100    B/op       2688    2688    +0.0%   
BenchmarkScan/100    allocs/op  3       3       +0.0%   
BenchmarkScan/1000   ns/op      40120   45830   +14.2%  regression
BenchmarkScan/1000   B/op       24704   24704   +0.0%   
BenchmarkScan/1000   allocs/op  3       3       +0.0%   
```

## Usage

| Command | Description |
|---|---|
| `flare import [--format gobench\|lighthouse] [--label TEXT]` | Read results from stdin and store a run. |
| `flare list` | Stored run IDs, oldest first. |
| `flare compare [--threshold PCT] [--format text\|json] BASE HEAD` | Compare two runs. |
| `flare tui [--theme flare\|light] [--chart delta\|distribution\|trend]` | Interactive explorer. |
| `flare --version` | Print the version. |

| Exit code | Meaning |
|---|---|
| `0` | No regression. |
| `1` | Regression found (`compare`). |
| `2` | Error. |

Use it in CI:

```sh
flare compare --format json <before> <after>
flare compare <before> <after> || echo "regression detected"
```

### Input formats

```sh
flare import --format lighthouse < report.json
```

Available formats: `gobench` (default) and `lighthouse`.

## TUI

```sh
flare tui
```

<table>
  <tr>
    <td align="center"><img src="docs/tui/snapshots/01-list.png" alt="Runs screen: stored runs with commit, date and label" width="100%"></td>
    <td align="center"><img src="docs/tui/snapshots/04-compare-distribution.png" alt="Compare screen with the distribution chart: base and head boxes per benchmark" width="100%"></td>
  </tr>
  <tr>
    <td align="center">Runs</td>
    <td align="center">Distribution</td>
  </tr>
  <tr>
    <td align="center"><img src="docs/tui/snapshots/07-trends.png" alt="Trends screen: every benchmark across every run" width="100%"></td>
    <td align="center"><img src="docs/tui/snapshots/06-history-from-compare.png" alt="History screen: one benchmark across runs with its biggest step" width="100%"></td>
  </tr>
  <tr>
    <td align="center">Trends</td>
    <td align="center">History</td>
  </tr>
</table>

| Key | Action |
|---|---|
| `↑` `↓` | Move. |
| `space` | Mark a run (at most two; the base is always the older one). |
| `enter` | Compare the two marked runs; in Compare and Trends, open the benchmark's history. |
| `tab` | Trends: every benchmark across every run. |
| `[` `]` | Cycle charts (only those applicable to your data). |
| `m` | Cycle metric. |
| `s` `/` | Sort (worst first / name) / filter by name. |
| `h` | History of the selected benchmark (same as `enter`). |
| `t` `w` | Cycle theme / save preferences. |
| `?` | Help. |
| `esc` `q` | Back / quit. |

Charts: `delta` (change per benchmark against the threshold), `distribution` (base vs head boxes; needs `-count` > 1 in both runs) and `trend` (every run). Each one shows a line on how to read it. Design decisions and snapshots: [`docs/tui/summary.md`](docs/tui/summary.md) (Spanish).

## Configuration

Optional, in `.flare/config.json`:

```json
{
  "theme": "flare",
  "default_chart": "trend",
  "metric": "ns/op",
  "threshold": 5
}
```

`flare tui --theme light --chart trend` overrides it for one session; `w` in the TUI saves the current preferences. Themes: `flare`, `light`.

## Try it with demo data

```sh
make build
make demo-import   # imports the 8 files in assets/demo/gobench/ as runs
bin/flare tui
make demo-clean    # removes .flare/runs, keeps .flare/config.json
```

Each demo run gets its own throwaway git commit, so history looks like a real project.

## Architecture

<p align="center"><img src="assets/architecture.svg" alt="Package layers: cmd/flare boots cli; cli and tui depend on compare, store, importer and config; everything depends on model, the Flare JSON schema. Dependencies never point upward." width="100%"></p>

Dependency rule (never reversed):

```
cli / tui  ->  compare, store, importer, config  ->  model
```

| Package | Responsibility |
|---|---|
| `cmd/flare` | Entry point; only boots `cli`. |
| `internal/model` | Universal Flare JSON schema (Run, Benchmark, Metric). |
| `internal/importer` | `Importer` interface, format registry and adapters (`gobench`, `lighthouse`). |
| `internal/store` | Local history persistence (files in `.flare/`). |
| `internal/compare` | Comparison and regression engine. **No I/O; does not import `cli` or `tui`.** |
| `internal/cli` | Subcommands, flags, stdin/stdout, exit codes. |
| `internal/config` | Reads and writes `.flare/config.json`. |
| `internal/tui` | Interactive explorer; consumes `compare` and `store`. Subpackages `theme` (palette) and `charts`. |
| `testdata/` | Real inputs and golden files for tests. |

### Principles

- Does not run what other tools already run.
- Does not replace native profilers.
- No cloud dependency.
- Centralizes and compares.
- Terminal-first.
- The compare engine has no I/O, and no comparison logic lives in the CLI or the TUI.

## Development

```sh
make check   # vet + race tests + build (full gate)
make test    # go test -race ./...
make build   # go fmt ./... then go build -o bin/flare ./cmd/flare
make run     # go run ./cmd/flare
```

Tests use the stdlib `testing` package; fixtures live in `testdata/`.

## Roadmap

- `v0.1.0` tag (M8)
- Reliable statistics: Mann-Whitney U, uncertainty (M10)
- Metric direction and environment metadata (M11)
- Daily flow and CI: readable run refs, show/delete/prune, markdown output (M12)
- Regression investigation: `flare history`, export (M13)
- More formats: hyperfine, Criterion.rs (M14)

Details in [ROADMAP.md](ROADMAP.md) (Spanish); cards on the [board](https://github.com/users/RafaSG13/projects/7).

## Contributing

Flare is also a learning project, built in small milestones and concrete cards:

1. Take an issue from the **Todo** column of the [board](https://github.com/users/RafaSG13/projects/7) and move it to **In Progress** (WIP limit: at most 2 at a time; GitHub Projects does not enforce it, so it is kept by hand).
2. Read its *Aprende* and *Hecho cuando* sections.
3. Implement it yourself.
4. Ask for review; once *Hecho cuando* holds, close it (**Done** column).

## License

MIT © 2026 Rafael Serrano Gamarra. See [LICENSE](LICENSE).

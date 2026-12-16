<p align="center">
  <img src="assets/flare-logo.svg" alt="Flare" width="160">
</p>

# Flare

Flare evaluates and optimizes coding-agent harnesses: run an experiment of cases through a harness, capture its traces, measure them and report what to optimize.

## Pipeline

1. **Experiment**: cases plus evaluators (deterministic checks on the answer and assertions on the trace). *Implemented.*
2. **Task**: run a harness (Claude Code, omp, pi) with a given model and effort on each case, in an isolated working directory. *Implemented.*
3. **Traces**: tool calls, thinking, skills and per-request API latencies normalized across harnesses; raw requests captured by a reverse proxy. *Implemented.*
4. **Metrics**: tool-call counts and failures, tokens, input/output sizes, latencies. *Implemented.*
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

### Run an experiment through a harness

```sh
# run every case in an isolated copy of the case's workdir, save the traces, evaluate them
./bin/flare run -harness claude-code -model haiku -effort low testdata/experiment/smoke.json
./bin/flare run -harness omp         -model haiku -effort low testdata/experiment/smoke.json
./bin/flare run -harness pi          -model anthropic/claude-haiku-4-5 testdata/experiment/smoke.json
# run: harness omp, 1 cases, traces in .flare/runs/20261216-111900-omp
# case go-version: PASS (3/3 passed) in 3.5s
#   ...
# summary: 1/1 cases passed, 0 failed, 0 errors
```

Each case leaves `<case>.trace.json` (normalized) and `<case>.raw.jsonl` (the harness's own stream) in the output directory. The experiment's optional `workdir` is a template directory, relative to the experiment file, copied fresh for every run.

Unless `-proxy=false`, the harness talks to a local reverse proxy that forwards to the model API (`-upstream`, default `https://api.anthropic.com`) and records every request. Per case you also get `<case>.requests.jsonl` with the raw request and response bodies, status, sizes, time to first byte and total time (credentials are redacted), and the trace gets a `requests` summary. The proxy is wired through `ANTHROPIC_BASE_URL` (claude-code, omp) and a generated extension that overrides the provider's `baseUrl` (pi, from the `provider/model` prefix of `-model`). Other API providers need a matching `-upstream` and are only supported for pi.

Useful flags: `-case <id>` runs one case, `-auto-approve` lets the agent use Bash and Edit in headless mode, `-bin <path>` selects the executable, `-arg <flag>` (repeatable) passes extra arguments to the harness (for example `-arg --no-skills`), `-timeout` bounds each case (default 10m).

Harness specifics: `-effort` maps to `--effort` (claude-code) and `--thinking` (omp, pi); there is no temperature option because none of the three CLIs exposes one. Tool names stay native (`Read` in claude-code, `read` in omp and pi).

### Metrics

`flare run` prints a metrics line per case and saves `<case>.metrics.json`. Any saved trace can be measured on its own:

```sh
./bin/flare metrics testdata/trace/go-version-metrics.json            # text
./bin/flare metrics -json .flare/runs/*/go-version.trace.json         # JSON array, one entry per trace
```

```
go-version (claude-code) 4.5s
  tools    2 calls, 1 errors (50% failed): Bash 1 (1 failed), Read 1
  tokens   51.9k total: in 4, out 106, cache read 34.8k, cache write 17.0k (harness)
  api      2 requests, 0 failed; latency mean 800ms p95 1s max 1s; ttfb mean 600ms p95 800ms
           output per response: mean 53, max 71 tokens (2 responses)
  size     api requests 6.0 KB / responses 768 B, tools in 53 B / out 24 B, answer 6 chars
```

Tokens come from the harness (exact for the whole run). Without that, they are summed from the proxy-captured responses; with neither, they show as `unknown`. API latencies, request counts and byte sizes need the capture proxy. Percentiles use the nearest-rank method.

### Convert an existing stream

```sh
./bin/flare convert -harness omp -case go-version raw.jsonl > trace.json
```

Exit codes: `0` success, `1` an evaluator failed, `2` usage, I/O or validation error.

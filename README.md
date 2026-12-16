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
5. **Report**: compare configurations and show what to optimize. *Implemented.*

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

### Compare configurations

Run the same experiment under each configuration you want to compare, several samples per case (agents are not deterministic, so one draw says little), then hand the run directories to `flare report`:

```sh
./bin/flare run -harness claude-code -model haiku -effort low -n 5 -out runs/cc  testdata/experiment/smoke.json
./bin/flare run -harness omp         -model haiku -effort low -n 5 -out runs/omp testdata/experiment/smoke.json
./bin/flare run -harness omp -model haiku -label "omp no skills" -arg --no-skills -n 5 -out runs/noskills testdata/experiment/smoke.json
./bin/flare report runs/cc runs/omp runs/noskills                 # text
./bin/flare report -format markdown runs/* > report.md            # for an issue or PR comment
./bin/flare report -format json runs/*                            # for scripts
```

```
Ranking (best first: score, then pass rate, fewer errors, tokens, time)
  #  configuration          score  95% interval  passed  errors  tool calls  tool fail  tokens  ...
  1  omp haiku/low          1.00   1.00 to 1.00  3/3     0       1.0         0%         39.9k   ...
  2  claude-code haiku/low  1.00   1.00 to 1.00  3/3     0       1.0         0%         49.4k   ...

Is the ranking real? (score of the leader minus each other configuration; 95% bootstrap interval over samples, cases taken as fixed)
  omp haiku/low vs claude-code haiku/low: +0.00 (+0.00 to +0.00), equivalent (inside the 0.03 margin)

What to optimize
  [low] claude-code haiku/low: only 47% of the run time is spent waiting for the model API: ...
  [low] claude-code haiku/low: 24% more tokens than "omp haiku/low" for the same score (49.4k vs 39.9k per sample) and 221% more time
```

`testdata/experiment/repo-tour.json` is a ready-made experiment for this: seven small tasks (reading, counting, spotting a bug, following code across files, a question that needs no tools, and a skill) over the tiny Go module in `testdata/workdirs/mini-repo`, with evaluators that work on every harness. Three samples per case on each configuration take a few minutes.

Every `flare run` leaves a `run.json` manifest in its output directory (configuration, outcome of each sample, evaluator results, file names); the report is built from those. A configuration is named after its harness, model and effort unless you pass `-label`. Only cases present in every run are compared. Configurations are ranked by score (see below), then pass rate, fewer errors, fewer tokens, less time.

The findings are rules with fixed thresholds, and each one quotes its evidence: failing evaluators, runs that did not finish, flaky cases (pass in some samples only), tools that fail often, tools that return very large outputs, cases that cost far more than the rest, cases with many tool calls, little time spent on the API, the cost gap between configurations that tie on score, and gaps to the leader that the data cannot tell from noise.

### Scores and noise

Each evaluator may carry `"weight"` (default 1) and `"required": true`. A sample's **score** is the weighted fraction of evaluators that passed, from 0 to 1 (1 is a ten), or 0 when a required evaluator failed or the run did not finish. A case's score is the mean over its samples; a configuration's, the mean over cases. Mark the evaluators that decide whether the answer is right as `required`, and leave hygiene checks (`no_tool_errors`, `max_tool_calls`) as weighted: a correct answer reached clumsily scores below 1, a wrong one scores 0. A continuous score also needs fewer samples than pass/fail for the same precision.

Runs are noisy, so the report gives each score a 95% bootstrap interval and compares every configuration with the leader case by case (the difficulty of a case cancels out). A gap is *better*, *worse*, *equivalent* (inside a 0.03 margin) or *inconclusive*, and an inconclusive gap says how many more samples per case would settle it. Intervals need at least 2 samples per case, treat the cases as fixed (they say how a configuration does on these cases, not on tasks in general) and are not corrected for stopping early.

Samples cost money, so you do not have to guess `-n`:

```sh
# add samples to an existing run, same configuration
./bin/flare run -harness omp -model haiku -effort low -out runs/omp -more -n 3 testdata/experiment/repo-tour.json

# spend at most 40 samples, after 2 per case the rest go where scores are noisiest;
# stop early once the score is known to within ±0.05 ...
./bin/flare run -harness omp -model haiku -out runs/omp -budget 40 -target-ci 0.05 testdata/experiment/repo-tour.json
# ... or once the gap to other runs is settled
./bin/flare run -harness omp -model haiku -out runs/b -budget 40 -vs runs/a -vs runs/c testdata/experiment/repo-tour.json
```

With `-budget`, each extra sample goes to the case where it lowers the uncertainty of the score the most (allocation proportional to each case's standard deviation, with a smoothing term so a case that has passed twice is not frozen). Cases that always score the same stop consuming samples.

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

<p align="center">
  <img src="assets/flare-logo.svg" alt="Flare: a blue flame inside a circular progress gauge, and the name in ASCII art" width="100%">
</p>

<p align="center"><b>Measure a coding-agent harness, change one thing, keep it only if the data says so.</b></p>

<p align="center">
  <a href="#installation">Installation</a> · <a href="#two-ways-to-use-it">Two ways to use it</a> · <a href="#quick-start">Quick start</a> · <a href="#usage">Usage</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/harnesses-claude--code%20%C2%B7%20omp%20%C2%B7%20pi-0891b2?style=for-the-badge" alt="Harnesses: claude-code, omp, pi">
  <img src="https://img.shields.io/badge/traces-normalized-0ea5e9?style=for-the-badge" alt="Traces normalized">
  <img src="https://img.shields.io/badge/license-MIT-2ea44f?style=for-the-badge" alt="License MIT">
</p>

<p align="center">
  <img src="assets/report.png" alt="Terminal output of flare report runs/cc runs/omp: omp haiku/low and claude-code haiku/low both score 1.00 and the gap is +0.00, equivalent inside the 0.03 margin; findings under What to optimize say claude-code advertises 53 skills and uses 19% more tokens than omp for the same score" width="100%">
</p>

**Flare evaluates and optimizes coding-agent harnesses (Claude Code, omp, pi) with measured evidence, not a model and not a benchmark leaderboard.**

```sh
git clone https://github.com/RafaSG13/flare && cd flare
make build
```

## Highlights

- **Captured evidence.** Every sample keeps a normalized trace (tool calls, thinking, skills) and, through a reverse proxy, the raw API requests with latencies and token counts.
- **Scores with intervals.** Each sample scores from 0 to 1; reports give 95% bootstrap intervals and say whether a gap is better, worse, equivalent or inconclusive.
- **Adaptive sampling.** `-budget`, `-vs` and `-target-ci` spend samples where scores are noisiest and stop once the answer is settled.
- **Findings with evidence.** Overlapping or duplicated skills, redundant tool calls, heavy preambles and flaky cases, each quoting the numbers behind it.
- **A decision, not a chart.** `flare compare` answers adopt, reject or inconclusive with exit codes `0`, `1` and `3`.

## Two ways to use it

<p align="center">
  <img src="assets/usage-modes.svg" alt="Two lanes ending in the same Flare CLI. From your harness: you ask an agent to optimize, it loads the flare-optimize skill and runs flare run, report and compare, keeping a change only on adopt. By hand: you validate an experiment, run it with several samples, then read the report and compare. The CLI writes run directories and a journal.jsonl" width="100%">
</p>

### From your harness

`skills/flare-optimize/SKILL.md` teaches a coding agent the optimization loop. Install it where your agent looks for skills:

```sh
ln -s "$PWD/skills/flare-optimize" ~/.claude/skills/flare-optimize      # Claude Code
ln -s "$PWD/skills/flare-optimize" ~/.omp/agent/skills/flare-optimize   # omp
```

Then ask the agent to optimize your harness setup. It agrees on an experiment, the harness configuration and spending limits, runs `flare run`, `flare report` and `flare compare` itself, changes one thing at a time and keeps a change only when Flare says adopt. [The loop](#let-an-agent-optimize-the-harness) is described below.

### By hand

You run the same commands: write or pick an experiment, run it with several samples per case, read `flare report`, and decide a change with `flare compare` (see [Usage](#usage)).

## Pipeline

<p align="center">
  <img src="assets/pipeline.svg" alt="Flare pipeline in five steps: experiment, task, traces, metrics and report, each with the command or file it produces; every sample is saved in the run directory" width="100%">
</p>

1. **Experiment**: cases plus evaluators (deterministic checks on the answer and assertions on the trace).
2. **Task**: run a harness (Claude Code, omp, pi) with a given model and effort on each case, in an isolated working directory.
3. **Traces**: tool calls, thinking, skills and per-request API latencies normalized across harnesses; raw requests captured by a reverse proxy.
4. **Metrics**: tool-call counts and failures, tokens, input/output sizes, latencies.
5. **Report**: compare configurations and show what to optimize.

See [ROADMAP.md](ROADMAP.md) for the iteration plan.

---

## Installation

```sh
git clone https://github.com/RafaSG13/flare && cd flare
make build   # writes bin/flare
```

| Requirement | Version |
| --- | --- |
| Go | 1.27.4 (from `go.mod`) |
| A harness CLI on `PATH` | `claude`, `omp` or `pi` (at least one, to use `flare run`) |
| API access for that harness | needed by `flare run`; `validate`, `evaluate`, `metrics`, `report`, `compare`, `skills` and `convert` work offline on saved files |

## Quick start

```sh
# check an experiment file
./bin/flare validate testdata/experiment/repo-qa.json

# evaluate one saved trace against its case (exit 1 if any evaluator fails)
./bin/flare evaluate -trace testdata/trace/go-version-fail.json testdata/experiment/repo-qa.json
```

```text
ok: experiment "repo-qa": 2 cases, 8 evaluators

case go-version: FAIL (1/4 passed, score 0.25)
  PASS  max_tool_calls    1 tool calls (max 10)
  FAIL  no_tool_errors    1 tool errors (first: Bash)
  FAIL  contains          output does not contain "1.27.4"
  FAIL  read-go-mod       tool "Read" called 0 times (want >= 1)
```

Run the same experiment through a harness (this starts a real agent and uses API tokens):

```sh
./bin/flare run -harness omp -model haiku -effort low testdata/experiment/smoke.json
```

```text
run: harness omp, 1 cases x 1 samples, traces in .flare/runs/<timestamp>-omp
case go-version: PASS (3/3 passed, score 1.00) in 1.6s, 2 requests (1.3s in the API)
  PASS  max_tool_calls    1 tool calls (max 5)
  PASS  no_tool_errors    0 tool errors
  PASS  contains          output contains "1.27.4"
  metrics: 1 tool calls (0 failed) · 40.4k tokens (in 6, out 56) · API p95 790ms · context 20.2k (9 skills)
summary: 1/1 samples passed, 0 failed, 0 errors (omp haiku/low)
```

## Usage

| Command | What it does |
| --- | --- |
| `flare validate <experiment.json>` | check an experiment file |
| `flare evaluate -trace <trace.json> [-case <id>] <experiment.json>` | evaluate one trace against its case |
| `flare run -harness <name> [flags] <experiment.json>` | run every case through a harness (claude-code, omp, pi), then evaluate; `-n N`, `-more` or `-budget B` choose how many samples |
| `flare metrics [-json] <trace.json>...` | tool calls, tokens, sizes and latencies of traces |
| `flare report [-format text\|markdown\|json] <run-dir>...` | compare run directories of one experiment |
| `flare convert -harness <name> [-case <id>] <raw.jsonl>` | convert a raw harness stream to a trace |
| `flare compare [flags] <baseline-dir> <candidate-dir>` | decide whether a candidate beats a baseline |
| `flare skills [-json] <skills-dir\|trace.json>...` | find duplicated and overlapping skills |
| `flare leak [-json] <base-exp.json> <cand-exp.json>` | find case answers or prompts copied into the lines a candidate's workdir adds |
| `flare split [-seed N] [-validation F] [-test F] -out <new.json> <experiment.json>` | tag the cases train, validation and test, at random |

| Exit code | Meaning |
| --- | --- |
| `0` | success (`compare`: adopt) |
| `1` | an evaluator failed (`compare`: reject; `skills`: overlaps or duplicates found; `leak`: copied answers or prompts found) |
| `2` | usage, I/O or validation error |
| `3` | `compare` only: inconclusive, more samples needed |

### Run an experiment through a harness

```sh
# run every case in an isolated copy of the case's workdir, save the traces, evaluate them
./bin/flare run -harness claude-code -model haiku -effort low testdata/experiment/smoke.json
./bin/flare run -harness omp         -model haiku -effort low testdata/experiment/smoke.json
./bin/flare run -harness pi          -model anthropic/claude-haiku-4-5 testdata/experiment/smoke.json
```

Each case leaves `<case>.trace.json` (normalized) and `<case>.raw.jsonl` (the harness's own stream) in the output directory. The experiment's optional `workdir` is a template directory, relative to the experiment file, copied fresh for every run.

Useful flags: `-case <id>` runs one case, `-auto-approve` lets the agent use Bash and Edit in headless mode, `-bin <path>` selects the executable, `-arg <flag>` (repeatable) passes extra arguments to the harness (for example `-arg --no-skills`), `-timeout` bounds each case (default 10m).

Harness specifics: `-effort` maps to `--effort` (claude-code) and `--thinking` (omp, pi); there is no temperature option because none of the three CLIs exposes one. Tool names stay native (`Read` in claude-code, `read` in omp and pi).

### Capture proxy

Unless `-proxy=false`, the harness talks to a local reverse proxy that forwards to the model API (`-upstream`, default `https://api.anthropic.com`) and records every request. Per case you also get `<case>.requests.jsonl` with the raw request and response bodies, status, sizes, time to first byte and total time (credentials are redacted), and the trace gets a `requests` summary. The proxy is wired through `ANTHROPIC_BASE_URL` (claude-code, omp) and a generated extension that overrides the provider's `baseUrl` (pi, from the `provider/model` prefix of `-model`). Other API providers need a matching `-upstream` and are only supported for pi.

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

```text
Ranking (best first: score, then pass rate, fewer errors, tokens, time)
  #  configuration          score  95% interval  passed  errors  tool calls  tool fail  tokens  ...
  1  omp haiku/low          1.00   1.00 to 1.00  3/3     0       1.0         0%         39.9k   ...
  2  claude-code haiku/low  1.00   1.00 to 1.00  3/3     0       1.0         0%         49.4k   ...

Is the ranking real? (score of the leader minus each other configuration; 95% bootstrap interval over samples and cases)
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

Runs are noisy, so the report gives each score a 95% bootstrap interval and compares every configuration with the leader case by case (the difficulty of a case cancels out). A gap is *better*, *worse*, *equivalent* (inside a 0.03 margin) or *inconclusive*, and an inconclusive gap says how many more samples per case would settle it. Intervals need at least 3 samples per case. They are hierarchical: they resample the cases too, so they say how a configuration does on new cases like these. When the gap depends on which cases are drawn (a gain on one case out of six), more samples will not settle it, only more cases would, and the report says so. `flare run -fixed-cases` and `flare compare -fixed-cases` judge on the named cases only, for a change aimed at them. Intermediate stops of `-vs` use a 99% level, and `flare compare -journal` raises the level with every comparison of the same experiment it has recorded (Bonferroni: 95%, 97.5%, 98.3%, …).

Samples cost money, so you do not have to guess `-n`:

```sh
# add samples to an existing run, same configuration
./bin/flare run -harness omp -model haiku -effort low -out runs/omp -more -n 3 testdata/experiment/repo-tour.json

# spend at most 40 samples, after 3 per case the rest go where scores are noisiest;
# stop early once the score is known to within ±0.05 ...
./bin/flare run -harness omp -model haiku -out runs/omp -budget 40 -target-ci 0.05 testdata/experiment/repo-tour.json
# ... or once the gap to other runs is settled
./bin/flare run -harness omp -model haiku -out runs/b -budget 40 -vs runs/a -vs runs/c testdata/experiment/repo-tour.json
```

With `-budget`, each extra sample goes to the case where it lowers the uncertainty of the score the most (allocation proportional to each case's standard deviation, with a smoothing term so a case that has passed twice is not frozen). Cases that always score the same stop consuming samples.

Two more limits keep the bill down:
- `-max-tokens N` stops starting samples once the samples of that invocation have used N tokens. A sample that is already running finishes.
- `-tag t` / `-exclude-tag t` run a subset of the cases. `repo-tour` tags its cases `train` (to tune on), `validation` (to accept a change on) and `test` (for one final report). `flare split -out new.json <experiment>` tags the cases of any experiment that way, at random and reproducibly.

A case may list `variants`: other wordings of its prompt. Samples rotate through the prompt and its variants (sample 1 the prompt, sample 2 the first variant, …), the same way in every configuration, and `run.json` records which variant each sample got. Every run also records a fingerprint of each case's prompt, variants and evaluators and of its workdir template; `flare report`, `compare` and `run -vs` refuse runs whose cases were scored differently, and `run -more` refuses a case that changed since the run started.

### Too much context, competing skills, hesitation

A harness that advertises many skills, or skills that claim the same requests, makes the model guess. With the capture proxy on, every trace records the harness's preamble from the first API request:
- system prompt size;
- initial message size;
- tool definitions;
- the skills the harness advertises, read from Claude Code's skill list, omp's `<skills>` block or pi's `<available_skills>`;
- the prompt tokens before the task starts.

The report then looks for:

| finding | evidence |
|---|---|
| `skill-overlap` | advertised skills whose descriptions share most of their content words (Jaccard >= 0.5, at least 3 words), with the words that set each apart; medium when a loaded skill is involved |
| `skill-duplicate` | a skill name advertised twice: one copy shadows the other |
| `skill-mix` | a sample that loaded more than one skill for one case |
| `skill-choice` | samples of one case that loaded different skills: the model is unsure which applies |
| `redundant-calls` | identical tool calls repeated within a sample |
| `divergent-paths` | a different sequence of tools in every sample of a case |
| `skills-advertised`, `context-gap` | 30 or more skills advertised; a preamble 1.5× that of the lightest configuration |

`flare skills` runs the same overlap analysis on skill directories, or on the skills a trace's harness advertised. It exits 1 when it finds overlapping or duplicated skills:

```sh
./bin/flare skills ~/.claude/skills .claude/skills
./bin/flare skills runs/cc/use-skill.1.trace.json
```

The overlap is lexical, so it flags candidates to read, not proven conflicts. `testdata/workdirs/crowded-skills` and the `use-skill-crowded` case of `repo-tour` show a real one: a pirate greeter next to a generic welcomer.

### Decide on a change

`flare compare <baseline-dir> <candidate-dir>` measures a candidate against a baseline on the same cases. It exits 0 to **adopt**, 1 to **reject** and 3 when it is **inconclusive**:

| decision | when |
|---|---|
| adopt | the score is higher; or the score is the same within 0.03 and the candidate uses fewer tokens (a gap of 5% or more); and no case regressed |
| reject | the score is lower; or there is no gain; or some case regressed (every candidate sample scored below every baseline sample) |
| inconclusive | more samples are needed (the output says how many per case), or the difference depends on which cases are drawn and more samples will not help |

It also prints the evidence for the next idea:
- the per-sample means side by side;
- the cases ordered by score change, with the evaluators that broke or got fixed;
- the findings that appeared or disappeared.

`-guard` is the validation mode: it adopts when the score is not lower (better or equivalent) and no case regressed, and ignores tokens.

`-journal file.jsonl -note "hypothesis"` appends every decision to a log. Every entry of the journal for the same experiment counts as another look at the data, so the confidence level of the next comparisons rises accordingly.

```sh
./bin/flare run -harness omp -model haiku -tag train -budget 30 -max-tokens 1500000 -label base -out runs/base testdata/experiment/repo-tour.json
./bin/flare run -harness omp -model haiku -tag train -budget 30 -max-tokens 1500000 -vs runs/base -label no-skills -arg --no-skills -out runs/no-skills testdata/experiment/repo-tour.json
./bin/flare compare -journal runs/journal.jsonl -note "skills cost more than they help" runs/base runs/no-skills
```

### Let an agent optimize the harness

<p align="center">
  <img src="assets/optimization-loop.svg" alt="The optimization loop: baseline on the train cases, read the findings, one change from one hypothesis, run the candidate against the baseline, then flare compare. Exit 0 adopts: validate with -guard, then the candidate becomes the new baseline. Exit 1 rejects: back to the findings. Exit 3 is inconclusive: add samples once with -more and compare again" width="100%">
</p>

`skills/flare-optimize/SKILL.md` teaches a coding agent the loop:
1. Take a baseline on the `train` cases, and another on `validation`.
2. Read the findings.
3. Write one hypothesis that cites the evidence.
4. Change one thing, and check it with `flare leak` for case answers or prompts copied into the workdir.
5. Run the candidate with `-vs`.
6. Decide with `flare compare`.
7. Validate with `flare compare -guard` on the `validation` cases.
8. Re-measure the adopted configuration from scratch, and ablate changes that stopped mattering.
9. Report once on the `test` cases.
10. Keep a journal.

The skill also has rules against tuning on the test or re-running a comparison until it says "better". To install it, see [From your harness](#from-your-harness).

When an agent runs `flare run`, the harness process does not inherit the agent's session variables (`CLAUDECODE`, `PI_SESSION_ID` and similar), so the measured harness behaves as it would if you launched it yourself.

### Metrics

`flare run` prints a metrics line per case and saves `<case>.metrics.json`. Any saved trace can be measured on its own:

```sh
./bin/flare metrics testdata/trace/go-version-metrics.json            # text
./bin/flare metrics -json .flare/runs/*/go-version.trace.json         # JSON array, one entry per trace
```

```text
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

## Documentation

- [ROADMAP.md](ROADMAP.md): the iteration plan.
- [AGENTS.md](AGENTS.md): architecture, schemas, evaluator types and conventions.
- [skills/flare-optimize/SKILL.md](skills/flare-optimize/SKILL.md): the optimization loop an agent follows.
- [assets/brand.md](assets/brand.md): palette, files and how to regenerate the brand assets.

## Development

```sh
make check   # vet + test -race + build (full gate)
make vet     # go vet ./...
make test    # go test -race ./...
make build   # go fmt ./... then go build -o bin/flare ./cmd/flare
make run     # go run ./cmd/flare
```

## Built with

- Go standard library only: `go.mod` has no `require`, so there are no third-party dependencies.

## License

[MIT](LICENSE)

# Roadmap

Flare is built in iterations, each with an exit criterion.

1. **Experiment** (done). Experiment schema (`flare.experiment/v1`), normalized trace (`flare.trace/v1`), deterministic evaluators and `flare validate` / `flare evaluate`.
   Exit: `make check` is green and `flare evaluate` returns exit 1 on a failing trace.
2. **Task + harness adapters** (current). `flare run` copies the case's workdir, runs Claude Code (`claude -p --output-format stream-json --verbose`), omp or pi (`-p --mode json --no-session`) with the chosen model and effort, and converts the stream into a `trace.Trace`. `flare convert` does the conversion alone.
   Exit: one experiment runs end to end on Claude Code and omp, and its traces pass `trace.Load`. pi shares omp's event stream and is covered by tests built from its documented format; a live pi run needs credentials.
3. **Reverse HTTP proxy.** Capture raw requests and latencies: `ANTHROPIC_BASE_URL` in Claude Code; `providers.<id>.baseUrl` in `models.yml` (omp) and `models.json` (pi).
   Exit: traces carry per-request latency and raw sizes.
4. **Metrics.** Tool-call counts, tokens, failures per tool call, tokens per response, input/output size, latencies.
   Exit: metrics computed from any trace.
5. **Report.** Compare Task configurations and show what to optimize.
   Exit: a report that ranks configurations of the same experiment.

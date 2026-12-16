# Roadmap

Flare is built in iterations, each with an exit criterion.

1. **Experiment** (done). Experiment schema (`flare.experiment/v1`), normalized trace (`flare.trace/v1`), deterministic evaluators and `flare validate` / `flare evaluate`.
   Exit: `make check` is green and `flare evaluate` returns exit 1 on a failing trace.
2. **Task + harness adapters** (done). `flare run` copies the case's workdir, runs Claude Code (`claude -p --output-format stream-json --verbose`), omp or pi (`-p --mode json --no-session`) with the chosen model and effort, and converts the stream into a `trace.Trace`. `flare convert` does the conversion alone.
   Exit: one experiment runs end to end on Claude Code and omp, and its traces pass `trace.Load`. pi shares omp's event stream and is covered by tests built from its documented format; a live pi run needs credentials.
3. **Reverse HTTP proxy** (current). `flare run` points the harness at a local recording proxy: `ANTHROPIC_BASE_URL` for Claude Code and omp, a generated extension overriding the provider `baseUrl` for pi. Traces gain `requests` (status, time to first byte, duration, sizes) and each case keeps the raw bodies.
   Exit: a run on each harness leaves per-request latency and raw sizes in its trace and the raw bodies next to it. Verified live on Claude Code and omp; on pi up to the API (401 with a dummy key).
4. **Metrics.** Tool-call counts, tokens, failures per tool call, tokens per response, input/output size, latencies.
   Exit: metrics computed from any trace.
5. **Report.** Compare Task configurations and show what to optimize.
   Exit: a report that ranks configurations of the same experiment.

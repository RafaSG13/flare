# Roadmap

Flare is built in iterations, each with an exit criterion.

1. **Experiment** (done). Experiment schema (`flare.experiment/v1`), normalized trace (`flare.trace/v1`), deterministic evaluators and `flare validate` / `flare evaluate`.
   Exit: `make check` is green and `flare evaluate` returns exit 1 on a failing trace.
2. **Task + harness adapters** (done). `flare run` copies the case's workdir, runs Claude Code (`claude -p --output-format stream-json --verbose`), omp or pi (`-p --mode json --no-session`) with the chosen model and effort, and converts the stream into a `trace.Trace`. `flare convert` does the conversion alone.
   Exit: one experiment runs end to end on Claude Code and omp, and its traces pass `trace.Load`. pi shares omp's event stream and is covered by tests built from its documented format; a live pi run needs credentials.
3. **Reverse HTTP proxy** (done). `flare run` points the harness at a local recording proxy: `ANTHROPIC_BASE_URL` for Claude Code and omp, a generated extension overriding the provider `baseUrl` for pi. Traces gain `requests` (status, time to first byte, duration, sizes) and each case keeps the raw bodies.
   Exit: a run on each harness leaves per-request latency and raw sizes in its trace and the raw bodies next to it. Verified live on Claude Code and omp; on pi up to the API (401 with a dummy key).
4. **Metrics** (done). `internal/metrics` derives from a trace: tool calls and failure rate (overall and per tool), skills, tokens (harness total, proxy sum as fallback), output tokens per response, tool and API sizes, API latency and time to first byte (mean, p50, p95, max) and run duration. `flare metrics` prints them; `flare run` saves `<case>.metrics.json`.
   Exit: metrics computed from any trace, with unknown data reported as unknown. Harness-reported tokens matched the proxy sum exactly on live Claude Code and omp runs.
5. **Report** (done). `flare run -n N -label ...` leaves a `run.json` manifest; `flare report <run-dir>...` ranks the configurations of one experiment (pass rate, errors, tokens, time), lays out every case, and lists rule-based findings with their evidence, as text, Markdown or JSON.
   Exit: a report that ranks configurations of the same experiment. Verified live on claude-code and omp with 3 samples per configuration.
6. **Scores and sampling** (current). Evaluators take `weight` and `required`; every sample gets a score in [0, 1] and the report ranks by it. `internal/stats` adds 95% bootstrap intervals and paired comparisons against the leader (better, worse, equivalent, inconclusive, with the extra samples needed). `flare run -more` adds samples to a run; `-budget`, `-pilot`, `-target-ci` and `-vs` spend a fixed budget where scores are noisiest and stop when the question is answered.
   Exit: the report says whether a gap between configurations is real, and an adaptive run stops before its budget when it can.

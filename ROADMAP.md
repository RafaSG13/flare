# Roadmap

Flare is built in iterations, each with an exit criterion.

1. **Experiment** (current). Experiment schema (`flare.experiment/v1`), normalized trace (`flare.trace/v1`), deterministic evaluators and `flare validate` / `flare evaluate`.
   Exit: `make check` is green and `flare evaluate` returns exit 1 on a failing trace.
2. **Task + Claude Code adapter.** Run `claude -p --output-format stream-json --verbose` with `--model`, `--effort` and `--no-session-persistence`, in an isolated workdir per case, and convert the stream into a `trace.Trace`.
   Exit: one experiment runs end to end against Claude Code and its traces pass `trace.Load`.
3. **omp and pi adapters.** `--mode json -p --no-session`; map `tool_execution_*` and `message_end` events into the normalized trace.
   Exit: the same experiment runs on omp and pi.
4. **Reverse HTTP proxy.** Capture raw requests and latencies: `ANTHROPIC_BASE_URL` in Claude Code; `providers.<id>.baseUrl` in `models.yml` (omp) and `models.json` (pi).
   Exit: traces carry per-request latency and raw sizes.
5. **Metrics.** Tool-call counts, tokens, failures per tool call, tokens per response, input/output size, latencies.
   Exit: metrics computed from any trace.
6. **Report.** Compare Task configurations and show what to optimize.
   Exit: a report that ranks configurations of the same experiment.

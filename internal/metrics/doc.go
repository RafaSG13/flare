// Package metrics computes the numbers that describe one agent run from its
// normalized trace: tool calls and their failures, tokens, input and output
// sizes, and latencies. It is the measuring step between a trace and a report.
//
// Everything is derived from the trace alone; the package performs no I/O.
//
// Dependencies: trace only.
package metrics

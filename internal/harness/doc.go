// Package harness adapts coding-agent harnesses (Claude Code, omp, pi) to
// Flare. For each harness it knows how to build the headless command line and
// how to convert the harness's JSON event stream into a normalized
// trace.Trace.
//
// The package is pure: it builds argument lists and parses io.Reader streams;
// it never starts processes or touches files (internal/task does).
//
// Dependencies: trace only.
package harness

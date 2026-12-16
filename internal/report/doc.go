// Package report compares configurations of the same experiment. Given the
// samples of several runs (one run = one harness, model and effort applied to
// every case), it ranks the configurations, lays out the outcome of every
// case, and lists evidence-backed findings about what to optimize.
//
// It is pure: it consumes manifests and metrics already loaded by the caller
// and writes to an io.Writer.
//
// Dependencies: runlog, metrics, stats and skillset.
package report

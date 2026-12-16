// Package runlog defines the manifest (run.json, schema flare.run/v1) that
// `flare run` leaves next to the traces it produced: which configuration was
// run, and what happened to every sample. Reports are built from manifests, so
// they never have to guess a configuration from file names.
//
// Dependencies: evaluator (for Result). The package reads and writes through
// io.Reader and io.Writer only.
package runlog
